package page

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"oakdb/pkg/common"
	"time"
)

const (
	// MagicNumber is a constant value used to identify valid meta pages.
	MetaMagicNumber uint32 = 0x4F414B44 // "OAKD" in hex

	// Meta Page version
	MetaPageVersion = 1

	// Meta Page layout offset
	MetaMagicOffset          = 0   // 4 bytes
	MetaVersionOffset        = 4   // 4 bytes
	MetaPageSizeOffset       = 8   // 4 bytes
	MetaFileIDOffset         = 12  // 4 bytes
	MetaNumPagesOffset       = 16  // 4 bytes
	MetaNumAllocatedOffset   = 20  // 4 bytes
	MetaCreatedAtOffset      = 24  // 8 bytes (Unix timestamp)
	MetaModifiedAtOffset     = 32  // 8 bytes (Unix timestamp)
	MetaChecksumOffset       = 40  // 4 bytes
	MetaFlagsOffset          = 44  // 4 bytes
	MetaReservedOffset       = 48  // Reserved for future use
	MetaAllocatorStateOffset = 256 // Allocator-specific state starts here

	// Maximum size for allocator state (8192 - 256 = 7936 bytes)
	MaxAllocatorStateSize = 8192 - MetaAllocatorStateOffset
)

// MetaPageFlags defines flags for meta page
type MetaPageFlags uint32

const (
	MetaFlagNone        MetaPageFlags = 0
	MetaFlagReadOnly    MetaPageFlags = 1 << 0
	MetaFlagCompressed  MetaPageFlags = 1 << 1
	MetaFlagEncrypted   MetaPageFlags = 1 << 2
	MetaFlagWALEnabled  MetaPageFlags = 1 << 3
	MetaFlagChecksummed MetaPageFlags = 1 << 4
)

type MetaPage struct {
	// header
	magic    uint32
	version  uint32
	pageSize uint32
	fileID   common.FileID

	// Statistics
	numPages     uint32 // Total number of pages
	numAllocated uint32 // Number of allocated pages

	// Timestamps
	createdAt  int64 // Unix timestamp
	modifiedAt int64 // Unix timestamp

	// Integrity
	checksum uint32        // Checksum of meta page
	flags    MetaPageFlags // Meta page flags

	// Allocator state (serialized)
	allocatorState []byte // Allocator-specific state (up to ~7KB)
}

func NewMetaPage(fileID common.FileID, pageSize uint32) *MetaPage {
	now := time.Now().Unix()
	return &MetaPage{
		magic:    MetaMagicNumber,
		version:  MetaPageVersion,
		pageSize: pageSize,
		fileID:   fileID,

		numPages:     0,
		numAllocated: 0,

		createdAt:  now,
		modifiedAt: now,

		checksum:       0,
		flags:          MetaFlagNone,
		allocatorState: nil,
	}
}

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
}

// GetNumAllocated returns the number of allocated pages.
func (mp *MetaPage) GetNumAllocated() uint32 {
	return mp.numAllocated
}

// SetNumAllocated sets the number of allocated pages.
func (mp *MetaPage) SetNumAllocated(numAllocated uint32) {
	mp.numAllocated = numAllocated
	mp.modifiedAt = time.Now().Unix()
}

// GetCreatedAt returns the creation timestamp.
func (mp *MetaPage) GetCreatedAt() int64 {
	return mp.createdAt
}

// GetModifiedAt returns the last modification timestamp.
func (mp *MetaPage) GetModifiedAt() int64 {
	return mp.modifiedAt
}

// GetFlags returns the meta page flags.
func (mp *MetaPage) GetFlags() MetaPageFlags {
	return mp.flags
}

// SetFlags sets the meta page flags.
func (mp *MetaPage) SetFlags(flags MetaPageFlags) {
	mp.flags = flags
	mp.modifiedAt = time.Now().Unix()
}

// HasFlag checks if a specific flag is set.
func (mp *MetaPage) HasFlag(flag MetaPageFlags) bool {
	return (mp.flags & flag) != 0
}

// SetFlag sets a specific flag.
func (mp *MetaPage) SetFlag(flag MetaPageFlags) {
	mp.flags |= flag
	mp.modifiedAt = time.Now().Unix()
}

// ClearFlag clears a specific flag.
func (mp *MetaPage) ClearFlag(flag MetaPageFlags) {
	mp.flags &^= flag
	mp.modifiedAt = time.Now().Unix()
}

// GetAllocatorState returns the allocator state.
func (mp *MetaPage) GetAllocatorState() []byte {
	if mp.allocatorState == nil {
		return nil
	}
	// Return a copy to prevent external modification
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
	return nil
}

func (mp *MetaPage) Marshal() ([]byte, error) {
	// Create byte array on demand
	data := make([]byte, mp.pageSize)

	// Write header
	binary.LittleEndian.PutUint32(data[MetaMagicOffset:], mp.magic)
	binary.LittleEndian.PutUint32(data[MetaVersionOffset:], mp.version)
	binary.LittleEndian.PutUint32(data[MetaPageSizeOffset:], mp.pageSize)
	binary.LittleEndian.PutUint32(data[MetaFileIDOffset:], uint32(mp.fileID))

	// Write statistics
	binary.LittleEndian.PutUint32(data[MetaNumPagesOffset:], mp.numPages)
	binary.LittleEndian.PutUint32(data[MetaNumAllocatedOffset:], mp.numAllocated)

	// Write timestamps
	binary.LittleEndian.PutUint64(data[MetaCreatedAtOffset:], uint64(mp.createdAt))
	binary.LittleEndian.PutUint64(data[MetaModifiedAtOffset:], uint64(mp.modifiedAt))

	// Write flags
	binary.LittleEndian.PutUint32(data[MetaFlagsOffset:], uint32(mp.flags))

	// Write allocator state
	if mp.allocatorState != nil {
		copy(data[MetaAllocatorStateOffset:], mp.allocatorState)
	}

	// Calculate and write checksum
	binary.LittleEndian.PutUint32(data[MetaChecksumOffset:], 0)
	checksum := calculateChecksum(data)
	binary.LittleEndian.PutUint32(data[MetaChecksumOffset:], checksum)

	return data, nil
}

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

	// Read flags
	mp.flags = MetaPageFlags(binary.LittleEndian.Uint32(data[MetaFlagsOffset:]))

	// Read allocator state
	allocatorStateEnd := MetaAllocatorStateOffset + MaxAllocatorStateSize
	if allocatorStateEnd > len(data) {
		allocatorStateEnd = len(data)
	}

	// Find actual allocator state size (trim trailing zeros)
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
	calculatedChecksum := calculateChecksum(dataCopy)

	if storedChecksum != calculatedChecksum {
		return fmt.Errorf("checksum mismatch: stored=0x%X, calculated=0x%X",
			storedChecksum, calculatedChecksum)
	}

	mp.checksum = storedChecksum

	return nil
}

// GetPageID returns the page ID (always 0 for meta page).
func (mp *MetaPage) GetPageID() common.PageID {
	return common.MetaPageID
}

// SetPageID is a no-op for meta page (always page 0).
func (mp *MetaPage) SetPageID(pageID common.PageID) {
	// Meta page is always page 0, ignore
}

// GetPageType returns the page type.
func (mp *MetaPage) GetPageType() common.PageType {
	return common.PageTypeMeta
}

// calculateChecksum calculates a simple checksum for the meta page - CRC32.
func calculateChecksum(data []byte) uint32 {
	return crc32.ChecksumIEEE(data)
}
