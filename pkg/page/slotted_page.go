package page

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"oakdb/internal/config"
	"oakdb/pkg/common"
)

/*
	SlottedPage - Heap Page Implementation with Slotted Page Format

	===============================================================================
								PAGE LAYOUT (8192 bytes)
	===============================================================================

	data[0]                                                        data[8191]
	┌──────────────┬───────────────┬────────────┬──────────┬──────────┬─────┐
	│ Page Header  │ Line Pointers │   Free     │  Tuples  │ Special  │ CRC │
	│   (24 bytes) │  (grows →)    │   Space    │ (← grows)│(24 bytes)│ (4) │
	└──────────────┴───────────────┴────────────┴──────────┴──────────┴─────┘
	0            24              lower         upper    8164       8188  8192
			      ↑                              ↑
			  itemCount * 6                  tuple data


	Line pointers grow downward (from offset 24)
	Tuple data grows upward (from offset 8164)
	Free space is in the middle (between lower and upper)


	===============================================================================
							PAGE HEADER LAYOUT (24 bytes)
	===============================================================================

	Offset | Size | Field           | Description
	-------|------|-----------------|------------------------------------------
	0      |  8   | LSN             | Log Sequence Number (last modification)
	8      |  4   | PageID          | Unique page identifier
	12     |  1   | PageType        | Page type (1=Heap, 2=Index, etc.)
	13     |  1   | Flags           | Page flags (dirty, all-visible, etc.)
	14     |  2   | Reserved        | Reserved for future use
	-------|------|-----------------|------------------------------------------
	16     |  2   | FreeSpaceOffset | Offset to start of free space
	18     |  2   | ItemCount       | Number of line pointers
	20     |  2   | Lower           | End of line pointer array
	22     |  2   | Upper           | Start of tuple data area
	-------|------|-----------------|------------------------------------------
	Total: 24 bytes

	Common Header (0-15):    Shared by all page types
	Type-Specific (16-23):   Slotted page specific fields


	===============================================================================
						LINE POINTER LAYOUT (6 bytes each)
	===============================================================================

	Located at: data[24 + (slotID * 6)]

	Offset | Size | Field  | Description
	-------|------|--------|------------------------------------------------
	   0   |  2   | Offset | Byte offset to tuple data within page
	   2   |  2   | Length | Length of tuple data in bytes
	   4   |  2   | Flags  | LP_UNUSED(0), LP_NORMAL(1), LP_REDIRECT(2), LP_DEAD(3)
	-------|------|--------|------------------------------------------------
	Total: 6 bytes per line pointer

	Line Pointer Flags:
	- LP_UNUSED   (0): Slot is available for reuse
	- LP_NORMAL   (1): Slot points to a valid tuple
	- LP_REDIRECT (2): Slot redirects to another slot (used in updates)
	- LP_DEAD     (3): Slot points to a dead tuple (pending VACUUM)


	===============================================================================
								TUPLE LAYOUT
	===============================================================================

	Located at: data[linePointer.Offset : linePointer.Offset + linePointer.Length]

	Each tuple stored in the page contains:
	┌─────────────────┬──────────────────┐
	│  Tuple Header   │   Tuple Data     │
	│  (20 bytes)     │   (variable)     │
	└─────────────────┴──────────────────┘

	Tuple Header (20 bytes):
	XMin       (8 bytes) - Transaction ID that created this tuple
	XMax       (8 bytes) - Transaction ID that deleted/updated (0 if active)
	InfoMask   (2 bytes) - Tuple flags
	Reserved   (2 bytes) - Reserved for future use


	===============================================================================
							SPECIAL SPACE (24 bytes)
	===============================================================================

	Located at: data[8164:8188]

	Reserved for future use. Not used by heap pages.
	May be used by index pages for sibling pointers, parent pointers, etc.


	===============================================================================
								CHECKSUM (4 bytes)
	===============================================================================

	Located at: data[8188:8192]

	CRC32 checksum of data[0:8188]
	Used to detect data corruption on disk


	===============================================================================
								MEMORY LAYOUT
	===============================================================================

	Insert Operation:
	1. Find unused slot or create new slot (itemCount++)
	2. Allocate space from upper (upper -= tupleLen)
	3. Copy tuple data to data[upper:upper+tupleLen]
	4. Update line pointer at data[24 + slotID*6]
	5. Update lower (lower += 6 if new slot)

	Example after 3 inserts:

	data[0]                                                        data[8191]
	┌────────┬──┬──┬──┬─────────────────────────────┬───┬───┬───┬────────┬───┐
	│ Header │LP│LP│LP│       Free Space            │ T3│ T2│ T1│Special │CRC│
	└────────┴──┴──┴──┴─────────────────────────────┴───┴───┴───┴────────┴───┘
	0      24 30 36 42                           8100 8120 8140 8164   8188 8192
			↑                                         ↑
		lower                                     upper

	LP = Line Pointer (6 bytes each)
	T1, T2, T3 = Tuples (variable size)

	Free Space = upper - lower = 8100 - 42 = 8058 bytes


	===============================================================================
							COMPACTION PROCESS
	===============================================================================

	When page becomes fragmented (deleted tuples leave holes):

	Before Compaction:
	┌──────┬──┬──┬──┬──┬─────────┬───┬─────┬───┬───┬────────┬───┐
	│Header│LP│LP│LP│LP│  Free   │ T4│HOLE │ T2│ T1│Special │CRC│
	└──────┴──┴──┴──┴──┴─────────┴───┴─────┴───┴───┴────────┴───┘
				↑                                  ↑
				lower                              upper

	After Compaction:
	┌──────┬──┬──┬──┬──┬──────────────────┬───┬───┬───┬────────┬───┐
	│Header│LP│LP│LP│LP│    Free Space    │ T4│ T2│ T1│Special │CRC│
	└──────┴──┴──┴──┴──┴──────────────────┴───┴───┴───┴────────┴───┘
				↑                               ↑
				lower                           upper

	Compaction moves all live tuples together, eliminating holes.
	Line pointers are updated with new offsets.


	===============================================================================
*/

// SlottedPage implements the Page interface for heap pages using slotted page format.
// Layout:
// [Page Header (24 bytes)]
// [Line Pointer Array - grows downward]
// [Free Space]
// [Tuple Data - grows upward]
// [Special Space (24 bytes)]
// [Checksum (4 bytes)]
type SlottedPage struct {
	pageId   common.PageID
	pageType common.PageType

	lsn   common.LSN
	flags common.PageFlags

	// header
	freeSpaceOffset uint16 // Offset to the start of free space
	itemCount       uint16 // Number of line pointers (tuples)
	lower           uint16 // Offset to the end of line pointer array (grows downward)
	upper           uint16 // Offset to the start of free space (grows upward)

	// Raw page data (entire 8KB page)
	data [config.PageSize]byte
}

// LinePointer represents a pointer to a tuple in the page.
type LinePointer struct {
	Offset uint16 // Offset to tuple data
	Length uint16 // Length of tuple data
	Flags  uint16 // LP_NORMAL, LP_UNUSED, LP_DEAD, LP_REDIRECT
}

// Line pointer flags
const (
	LP_UNUSED   uint16 = 0 // Slot is unused
	LP_NORMAL   uint16 = 1 // Slot contains a normal tuple
	LP_REDIRECT uint16 = 2 // Slot redirects to another slot
	LP_DEAD     uint16 = 3 // Slot contains a dead tuple
)

func NewSlottedPage(pageId common.PageID) *SlottedPage {
	sp := &SlottedPage{
		pageId:          pageId,
		pageType:        common.PageTypeHeap,
		lsn:             common.InvalidLSN,
		flags:           0,
		freeSpaceOffset: config.PageHeaderSize, // Free space starts after header
		itemCount:       0,
		lower:           config.PageHeaderSize,    // Line pointers start at data offset
		upper:           config.PageSpecialOffset, // Free space starts at the end of the page
	}

	sp.writeHeader() // Initialize header in the raw data
	return sp
}

func (sp *SlottedPage) writeHeader() {
	// Common header (16 bytes)
	binary.LittleEndian.PutUint64(sp.data[0:8], uint64(sp.lsn))
	binary.LittleEndian.PutUint32(sp.data[8:12], uint32(sp.pageId))
	sp.data[12] = uint8(sp.pageType)
	sp.data[13] = uint8(sp.flags)
	binary.LittleEndian.PutUint16(sp.data[14:16], 0) // Reserved

	// Type-specific header (8 bytes) - slotted page
	binary.LittleEndian.PutUint16(sp.data[16:18], sp.freeSpaceOffset)
	binary.LittleEndian.PutUint16(sp.data[18:20], sp.itemCount)
	binary.LittleEndian.PutUint16(sp.data[20:22], sp.lower)
	binary.LittleEndian.PutUint16(sp.data[22:24], sp.upper)
}

// readHeader reads the header fields from the data array.
func (sp *SlottedPage) readHeader() {
	// Common header
	sp.lsn = common.LSN(binary.LittleEndian.Uint64(sp.data[0:8]))
	sp.pageId = common.PageID(binary.LittleEndian.Uint32(sp.data[8:12]))
	sp.pageType = common.PageType(sp.data[12])
	sp.flags = common.PageFlags(sp.data[13])

	// Type-specific header
	sp.freeSpaceOffset = binary.LittleEndian.Uint16(sp.data[16:18])
	sp.itemCount = binary.LittleEndian.Uint16(sp.data[18:20])
	sp.lower = binary.LittleEndian.Uint16(sp.data[20:22])
	sp.upper = binary.LittleEndian.Uint16(sp.data[22:24])
}

// GetPageID returns the page ID.
func (sp *SlottedPage) GetPageID() common.PageID {
	return sp.pageId
}

// GetPageType returns the page type.
func (sp *SlottedPage) GetPageType() common.PageType {
	return sp.pageType
}

// GetLSN returns the LSN.
func (sp *SlottedPage) GetLSN() common.LSN {
	return sp.lsn
}

// SetLSN sets the LSN.
func (sp *SlottedPage) SetLSN(lsn common.LSN) {
	sp.lsn = lsn
	sp.writeHeader()
}

// IsDirty checks if the dirty flag is set.
func (sp *SlottedPage) IsDirty() bool {
	return sp.flags.HasFlag(common.PageFlagDirty)
}

// SetDirty sets or clears the dirty flag.
func (sp *SlottedPage) SetDirty(dirty bool) {
	if dirty {
		sp.flags.SetFlag(common.PageFlagDirty)
	} else {
		sp.flags.ClearFlag(common.PageFlagDirty)
	}
	sp.writeHeader()
}

// GetFlags returns the page flags.
func (sp *SlottedPage) GetFlags() common.PageFlags {
	return sp.flags
}

// SetFlags sets the page flags.
func (sp *SlottedPage) SetFlags(flags common.PageFlags) {
	sp.flags = flags
	sp.writeHeader()
}

func (sp *SlottedPage) GetFreeSpace() uint16 {
	if sp.upper <= sp.lower {
		return 0
	}
	return sp.upper - sp.lower
}

func (sp *SlottedPage) InsertTuple(tupleData []byte) (common.SlotID, error) {
	tupleLen := uint16(len(tupleData))

	requiredSpace := tupleLen + config.LinePointerSize
	if sp.GetFreeSpace() < requiredSpace {
		return common.InvalidSlotID, common.ErrHeapPageFull
	}

	// Find an unused slot or create a new one
	slotId := sp.findUnusedSlot()
	if slotId == common.InvalidSlotID {
		slotId = common.SlotID(sp.itemCount)
		sp.itemCount++
		sp.lower += config.LinePointerSize
	}

	// Allocate space for the tuple
	sp.upper -= tupleLen
	tupleOffset := sp.upper
	copy(sp.data[tupleOffset:tupleOffset+tupleLen], tupleData)

	// Update line pointer
	sp.setLinePointer(slotId, LinePointer{
		Offset: tupleOffset,
		Length: tupleLen,
		Flags:  LP_NORMAL,
	})

	// update Header
	sp.writeHeader()
	sp.SetDirty(true)
	return slotId, nil
}

func (sp *SlottedPage) GetTuple(slotId common.SlotID) ([]byte, error) {
	if slotId >= common.SlotID(sp.itemCount) {
		return nil, common.ErrHeapInvalidSlot
	}

	lp := sp.getLinePointer(slotId)

	if lp.Flags == LP_UNUSED || lp.Flags == LP_DEAD {
		return nil, common.ErrHeapTupleNotFound
	}

	if lp.Flags == LP_REDIRECT {
		redirectSlot := common.SlotID(lp.Offset)
		return sp.GetTuple(redirectSlot)
	}

	tupleData := make([]byte, lp.Length)
	copy(tupleData, sp.data[lp.Offset:lp.Offset+lp.Length])

	return tupleData, nil
}

func (sp *SlottedPage) DeleteTuple(slotId common.SlotID) error {
	if slotId >= common.SlotID(sp.itemCount) {
		return common.ErrHeapInvalidSlot
	}

	lp := sp.getLinePointer(slotId)

	if lp.Flags == LP_UNUSED || lp.Flags == LP_DEAD {
		return common.ErrHeapTupleNotFound
	}

	if lp.Flags == LP_REDIRECT {
		redirectSlot := common.SlotID(lp.Offset)
		return sp.DeleteTuple(redirectSlot)
	}

	// Mark the slot as dead
	lp.Flags = LP_DEAD
	sp.setLinePointer(slotId, lp)

	sp.writeHeader()
	sp.SetDirty(true)

	return nil
}

// Compact defragments the page by moving all tuples together.
func (sp *SlottedPage) Compact() {
	if sp.itemCount == 0 {
		return
	}

	// create temp buffer to hold compacted data
	tempData := make([]byte, config.PageDataSize)
	newUpper := uint16(config.PageDataSize)
	newItemCount := uint16(0)

	for i := uint16(0); i < sp.itemCount; i++ {
		lp := sp.getLinePointer(common.SlotID(i))

		if lp.Flags == LP_NORMAL {
			fmt.Printf(" [Compaction] PageId %d Slot %d: NORMAL - moving from offset %d to %d (length %d)\n",
				sp.GetPageID(), i, lp.Offset, uint16(config.PageDataOffset)+newUpper-lp.Length, lp.Length)

			// copy tuple to new location
			newUpper -= lp.Length
			copy(tempData[newUpper:newUpper+lp.Length], sp.data[lp.Offset:lp.Offset+lp.Length])

			lp.Offset = uint16(config.PageDataOffset) + newUpper
			sp.setLinePointer(common.SlotID(i), lp)
			newItemCount = i + 1 // Update highest used slot
		} else if lp.Flags == LP_DEAD {
			// Clear dead tuple's line pointer (set offset and length to 0)
			fmt.Printf(" [Compaction] PageId %d Slot %d: DEAD - clearing line pointer\n",
				sp.GetPageID(), i)
			lp.Offset = 0
			lp.Length = 0
			lp.Flags = LP_UNUSED
			sp.setLinePointer(common.SlotID(i), lp)
		}
	}

	// Copy back to page
	tupleAreaStart := sp.lower
	copy(sp.data[tupleAreaStart:config.PageSpecialOffset], tempData[sp.lower-uint16(config.PageDataOffset):])
	sp.upper = uint16(config.PageDataOffset) + newUpper
	sp.itemCount = newItemCount // Update item count

	fmt.Printf(" Compaction] Final: PageId %d , lower=%d, upper=%d, freeSpace=%d\n", sp.GetPageID(), sp.lower, sp.upper, sp.GetFreeSpace())

	sp.writeHeader()
	sp.SetDirty(true)
}

// ComputeChecksum computes CRC32 checksum of the page.
func (sp *SlottedPage) ComputeChecksum() uint32 {
	// Checksum everything except the checksum field itself
	return crc32.ChecksumIEEE(sp.data[:config.PageChecksumOffset])
}

// VerifyChecksum verifies the page checksum.
func (sp *SlottedPage) VerifyChecksum() error {
	stored := binary.LittleEndian.Uint32(sp.data[config.PageChecksumOffset:])
	computed := sp.ComputeChecksum()

	if stored != computed {
		return common.ErrDiskChecksumMismatch.WithContext("expected", computed).WithContext("got", stored)
	}

	return nil
}

// Marshal serializes the page to bytes.
func (sp *SlottedPage) Marshal() ([]byte, error) {
	// Write checksum
	checksum := sp.ComputeChecksum()
	binary.LittleEndian.PutUint32(sp.data[config.PageChecksumOffset:], checksum)

	result := make([]byte, config.PageSize)
	copy(result, sp.data[:])

	return result, nil
}

// Unmarshal deserializes bytes into the page.
func (sp *SlottedPage) Unmarshal(data []byte) error {
	if len(data) != config.PageSize {
		return common.ErrDiskPageSizeMismatch
	}

	// Copy data
	copy(sp.data[:], data)

	// Read header
	sp.readHeader()

	// Verify checksum
	if err := sp.VerifyChecksum(); err != nil {
		return err
	}

	return nil
}

// GetData returns the data section.
func (sp *SlottedPage) GetData() []byte {
	return sp.data[config.PageDataOffset:config.PageSpecialOffset]
}

// GetHeader returns the header bytes.
func (sp *SlottedPage) GetHeader() []byte {
	return sp.data[:config.PageHeaderSize]
}

// GetSpecial returns the special space bytes.
func (sp *SlottedPage) GetSpecial() []byte {
	return sp.data[config.PageSpecialOffset:config.PageChecksumOffset]
}

// Reset clears the page.
func (sp *SlottedPage) Reset() {
	sp.lsn = common.InvalidLSN
	sp.flags = 0
	sp.freeSpaceOffset = config.PageHeaderSize
	sp.itemCount = 0
	sp.lower = config.PageHeaderSize
	sp.upper = config.PageSpecialOffset

	// Clear data
	for i := range sp.data {
		sp.data[i] = 0
	}

	sp.writeHeader()
}

// getLinePointer gets a line pointer by slot ID.
func (sp *SlottedPage) getLinePointer(slotID common.SlotID) LinePointer {
	offset := config.PageHeaderSize + uint16(slotID)*config.LinePointerSize

	return LinePointer{
		Offset: binary.LittleEndian.Uint16(sp.data[offset : offset+2]),
		Length: binary.LittleEndian.Uint16(sp.data[offset+2 : offset+4]),
		Flags:  binary.LittleEndian.Uint16(sp.data[offset+4 : offset+6]),
	}
}

func (sp *SlottedPage) setLinePointer(slotId common.SlotID, pointer LinePointer) {
	offset := config.PageHeaderSize + uint16(slotId)*config.LinePointerSize

	binary.LittleEndian.PutUint16(sp.data[offset:offset+2], pointer.Offset)
	binary.LittleEndian.PutUint16(sp.data[offset+2:offset+4], pointer.Length)
	binary.LittleEndian.PutUint16(sp.data[offset+4:offset+6], pointer.Flags)
}

func (sp *SlottedPage) findUnusedSlot() common.SlotID {
	for i := uint16(0); i < sp.itemCount; i++ {
		lp := sp.getLinePointer(common.SlotID(i))
		if lp.Flags == LP_UNUSED {
			return common.SlotID(i)
		}
	}
	return common.InvalidSlotID
}
