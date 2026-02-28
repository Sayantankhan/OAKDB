package page

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"oakdb/pkg/common"
	"time"
)

const (
	// Magic number to identify OakDB files ("OAKD" in ASCII)
	MetaMagicNumber = 0x4F414B44

	// Meta page version
	MetaPageVersion = 1

	// Meta page layout offsets
	MetaMagicOffset          = 0   // 4 bytes - Magic number
	MetaVersionOffset        = 4   // 4 bytes - Version
	MetaPageSizeOffset       = 8   // 4 bytes - Page size
	MetaFileIDOffset         = 12  // 4 bytes - File ID
	MetaNumPagesOffset       = 16  // 4 bytes - Total pages
	MetaNumAllocatedOffset   = 20  // 4 bytes - Allocated pages
	MetaCreatedAtOffset      = 24  // 8 bytes - Created timestamp
	MetaModifiedAtOffset     = 32  // 8 bytes - Modified timestamp
	MetaChecksumOffset       = 40  // 4 bytes - Checksum
	MetaFlagsOffset          = 44  // 4 bytes - Flags
	MetaLSNOffset            = 48  // 8 bytes - LSN
	MetaReservedOffset       = 56  // 200 bytes - Reserved
	MetaAllocatorStateOffset = 256 // ~7KB - Allocator state

	// Maximum size for allocator state (8192 - 256 = 7936 bytes)
	MaxAllocatorStateSize = 8192 - MetaAllocatorStateOffset
)

// MetaPageFlags defines flags for meta page.
type MetaPageFlags uint32

const (
	MetaFlagNone        MetaPageFlags = 0
	MetaFlagReadOnly    MetaPageFlags = 1 << 0
	MetaFlagCompressed  MetaPageFlags = 1 << 1
	MetaFlagEncrypted   MetaPageFlags = 1 << 2
	MetaFlagWALEnabled  MetaPageFlags = 1 << 3
	MetaFlagChecksummed MetaPageFlags = 1 << 4
)

// MetaPage represents the metadata page (page 0) of a database file.
type MetaPage struct {
	// Header
	magic    uint32
	version  uint32
	pageSize uint32
	fileID   common.FileID

	// Statistics
	numPages     uint32
	numAllocated uint32

	// Timestamps
	createdAt  int64
	modifiedAt int64

	// Integrity
	checksum uint32
	flags    common.PageFlags
	lsn      common.LSN

	// Allocator state (serialized)
	allocatorState []byte
}

// NewMetaPage creates a new meta page.
func NewMetaPage(fileID common.FileID, pageSize uint32) *MetaPage {
	now := time.Now().Unix()

	return &MetaPage{
		magic:          MetaMagicNumber,
		version:        MetaPageVersion,
		pageSize:       pageSize,
		fileID:         fileID,
		numPages:       0,
		numAllocated:   0,
		createdAt:      now,
		modifiedAt:     now,
		checksum:       0,
		flags:          common.PageFlags(0),
		lsn:            common.InvalidLSN,
		allocatorState: nil,
	}
}

// ========================================
// Page Interface Implementation
// ========================================

// GetPageID returns the page ID (always 0 for meta page).
func (mp *MetaPage) GetPageID() common.PageID {
	return common.MetaPageID
}

// GetPageType returns the page type.
func (mp *MetaPage) GetPageType() common.PageType {
	return common.PageTypeMeta
}

// GetLSN returns the LSN.
func (mp *MetaPage) GetLSN() common.LSN {
	return mp.lsn
}

// SetLSN sets the LSN.
func (mp *MetaPage) SetLSN(lsn common.LSN) {
	mp.lsn = lsn
	mp.modifiedAt = time.Now().Unix()
}

// IsDirty returns true if the page is dirty.
func (mp *MetaPage) IsDirty() bool {
	return mp.flags.HasFlag(common.PageFlagDirty)
}

// SetDirty marks the page as dirty or clean.
func (mp *MetaPage) SetDirty(dirty bool) {
	if dirty {
		mp.flags.SetFlag(common.PageFlagDirty)
	} else {
		mp.flags.ClearFlag(common.PageFlagDirty)
	}
}

// GetFlags returns the page flags.
func (mp *MetaPage) GetFlags() common.PageFlags {
	return mp.flags
}

// SetFlags updates the page flags.
func (mp *MetaPage) SetFlags(flags common.PageFlags) {
	mp.flags = flags
	mp.modifiedAt = time.Now().Unix()
}

// ComputeChecksum calculates the CRC32 checksum of the page.
func (mp *MetaPage) ComputeChecksum() uint32 {
	data, _ := mp.Marshal()
	// Zero out checksum field before computing
	binary.LittleEndian.PutUint32(data[MetaChecksumOffset:], 0)
	return crc32.ChecksumIEEE(data)
}

// VerifyChecksum checks if the page's stored checksum matches the computed checksum.
func (mp *MetaPage) VerifyChecksum() error {
	computed := mp.ComputeChecksum()
	if mp.checksum != computed {
		return common.ErrDiskChecksumMismatch.
			WithContext("stored", mp.checksum).
			WithContext("computed", computed)
	}
	return nil
}

// GetData returns the allocator state data.
func (mp *MetaPage) GetData() []byte {
	if mp.allocatorState == nil {
		return nil
	}
	result := make([]byte, len(mp.allocatorState))
	copy(result, mp.allocatorState)
	return result
}

// GetHeader returns the raw header bytes (0-256).
func (mp *MetaPage) GetHeader() []byte {
	data := make([]byte, MetaAllocatorStateOffset)

	binary.LittleEndian.PutUint32(data[MetaMagicOffset:], mp.magic)
	binary.LittleEndian.PutUint32(data[MetaVersionOffset:], mp.version)
	binary.LittleEndian.PutUint32(data[MetaPageSizeOffset:], mp.pageSize)
	binary.LittleEndian.PutUint32(data[MetaFileIDOffset:], uint32(mp.fileID))
	binary.LittleEndian.PutUint32(data[MetaNumPagesOffset:], mp.numPages)
	binary.LittleEndian.PutUint32(data[MetaNumAllocatedOffset:], mp.numAllocated)
	binary.LittleEndian.PutUint64(data[MetaCreatedAtOffset:], uint64(mp.createdAt))
	binary.LittleEndian.PutUint64(data[MetaModifiedAtOffset:], uint64(mp.modifiedAt))
	binary.LittleEndian.PutUint32(data[MetaChecksumOffset:], mp.checksum)
	binary.LittleEndian.PutUint32(data[MetaFlagsOffset:], uint32(mp.flags))
	binary.LittleEndian.PutUint64(data[MetaLSNOffset:], uint64(mp.lsn))

	return data
}

// GetSpecial returns empty for meta page (no special space).
func (mp *MetaPage) GetSpecial() []byte {
	return []byte{}
}

// Reset clears the page to an empty state.
func (mp *MetaPage) Reset() {
	now := time.Now().Unix()
	mp.numPages = 0
	mp.numAllocated = 0
	mp.modifiedAt = now
	mp.allocatorState = nil
	mp.flags = common.PageFlags(0)
	mp.lsn = common.InvalidLSN
	mp.checksum = 0
}

// Marshal serializes the meta page to bytes.
func (mp *MetaPage) Marshal() ([]byte, error) {
	data := make([]byte, mp.pageSize)

	// Write header
	binary.LittleEndian.PutUint32(data[MetaMagicOffset:], mp.magic)
	binary.LittleEndian.PutUint32(data[MetaVersionOffset:], mp.version)
	binary.LittleEndian.PutUint32(data[MetaPageSizeOffset:], mp.pageSize)
	binary.LittleEndian.PutUint32(data[MetaFileIDOffset:], uint32(mp.fileID))
	binary.LittleEndian.PutUint32(data[MetaNumPagesOffset:], mp.numPages)
	binary.LittleEndian.PutUint32(data[MetaNumAllocatedOffset:], mp.numAllocated)
	binary.LittleEndian.PutUint64(data[MetaCreatedAtOffset:], uint64(mp.createdAt))
	binary.LittleEndian.PutUint64(data[MetaModifiedAtOffset:], uint64(mp.modifiedAt))
	binary.LittleEndian.PutUint32(data[MetaFlagsOffset:], uint32(mp.flags))
	binary.LittleEndian.PutUint64(data[MetaLSNOffset:], uint64(mp.lsn))

	// Write allocator state
	if mp.allocatorState != nil {
		copy(data[MetaAllocatorStateOffset:], mp.allocatorState)
	}

	// Calculate and write checksum
	binary.LittleEndian.PutUint32(data[MetaChecksumOffset:], 0)
	mp.checksum = crc32.ChecksumIEEE(data)
	binary.LittleEndian.PutUint32(data[MetaChecksumOffset:], mp.checksum)

	return data, nil
}

// Unmarshal deserializes the meta page from bytes.
func (mp *MetaPage) Unmarshal(data []byte) error {
	if len(data) < 8192 {
		return fmt.Errorf("invalid meta page size: %d bytes", len(data))
	}

	// Read header
	mp.magic = binary.LittleEndian.Uint32(data[MetaMagicOffset:])
	mp.version = binary.LittleEndian.Uint32(data[MetaVersionOffset:])
	mp.pageSize = binary.LittleEndian.Uint32(data[MetaPageSizeOffset:])
	mp.fileID = common.FileID(binary.LittleEndian.Uint32(data[MetaFileIDOffset:]))

	// Verify magic number
	if mp.magic != MetaMagicNumber {
		return fmt.Errorf("invalid magic number: 0x%X (expected 0x%X)",
			mp.magic, MetaMagicNumber)
	}

	// Verify version
	if mp.version != MetaPageVersion {
		return fmt.Errorf("unsupported meta page version: %d (expected %d)",
			mp.version, MetaPageVersion)
	}

	// Read statistics
	mp.numPages = binary.LittleEndian.Uint32(data[MetaNumPagesOffset:])
	mp.numAllocated = binary.LittleEndian.Uint32(data[MetaNumAllocatedOffset:])

	// Read timestamps
	mp.createdAt = int64(binary.LittleEndian.Uint64(data[MetaCreatedAtOffset:]))
	mp.modifiedAt = int64(binary.LittleEndian.Uint64(data[MetaModifiedAtOffset:]))

	// Read checksum
	storedChecksum := binary.LittleEndian.Uint32(data[MetaChecksumOffset:])

	// Read flags and LSN
	mp.flags = common.PageFlags(binary.LittleEndian.Uint32(data[MetaFlagsOffset:]))
	mp.lsn = common.LSN(binary.LittleEndian.Uint64(data[MetaLSNOffset:]))

	// Read allocator state
	allocatorStateEnd := MetaAllocatorStateOffset + MaxAllocatorStateSize
	if allocatorStateEnd > len(data) {
		allocatorStateEnd = len(data)
	}

	allocatorData := data[MetaAllocatorStateOffset:allocatorStateEnd]
	actualSize := len(allocatorData)
	for actualSize > 0 && allocatorData[actualSize-1] == 0 {
		actualSize--
	}

	if actualSize > 0 {
		mp.allocatorState = make([]byte, actualSize)
		copy(mp.allocatorState, allocatorData[:actualSize])
	}

	// Verify checksum
	dataCopy := make([]byte, len(data))
	copy(dataCopy, data)
	binary.LittleEndian.PutUint32(dataCopy[MetaChecksumOffset:], 0)
	calculatedChecksum := crc32.ChecksumIEEE(dataCopy)

	if storedChecksum != calculatedChecksum {
		return common.ErrDiskChecksumMismatch.
			WithContext("stored", storedChecksum).
			WithContext("computed", calculatedChecksum)
	}

	mp.checksum = storedChecksum

	return nil
}

// ========================================
// Meta Page Specific Methods
// ========================================

// GetMagic returns the magic number.
func (mp *MetaPage) GetMagic() uint32 {
	return mp.magic
}

// GetVersion returns the meta page version.
func (mp *MetaPage) GetVersion() uint32 {
	return mp.version
}

// GetPageSize returns the page size.
func (mp *MetaPage) GetPageSize() uint32 {
	return mp.pageSize
}

// GetFileID returns the file ID.
func (mp *MetaPage) GetFileID() common.FileID {
	return mp.fileID
}

// GetNumPages returns the total number of pages.
func (mp *MetaPage) GetNumPages() uint32 {
	return mp.numPages
}

// SetNumPages sets the total number of pages.
func (mp *MetaPage) SetNumPages(numPages uint32) {
	mp.numPages = numPages
	mp.modifiedAt = time.Now().Unix()
	mp.SetDirty(true)
}

// GetNumAllocated returns the number of allocated pages.
func (mp *MetaPage) GetNumAllocated() uint32 {
	return mp.numAllocated
}

// SetNumAllocated sets the number of allocated pages.
func (mp *MetaPage) SetNumAllocated(numAllocated uint32) {
	mp.numAllocated = numAllocated
	mp.modifiedAt = time.Now().Unix()
	mp.SetDirty(true)
}

// GetCreatedAt returns the creation timestamp.
func (mp *MetaPage) GetCreatedAt() int64 {
	return mp.createdAt
}

// GetModifiedAt returns the last modification timestamp.
func (mp *MetaPage) GetModifiedAt() int64 {
	return mp.modifiedAt
}

// GetAllocatorState returns the allocator state.
func (mp *MetaPage) GetAllocatorState() []byte {
	if mp.allocatorState == nil {
		return nil
	}
	result := make([]byte, len(mp.allocatorState))
	copy(result, mp.allocatorState)
	return result
}

// SetAllocatorState sets the allocator state.
func (mp *MetaPage) SetAllocatorState(state []byte) error {
	if len(state) > MaxAllocatorStateSize {
		return fmt.Errorf("allocator state too large: %d bytes (max %d)",
			len(state), MaxAllocatorStateSize)
	}

	mp.allocatorState = make([]byte, len(state))
	copy(mp.allocatorState, state)
	mp.modifiedAt = time.Now().Unix()
	mp.SetDirty(true)
	return nil
}
