package config

import (
	"oakdb/pkg/common"
)

const (
	// ========================================
	// Page Configuration
	// ========================================

	// PageSize is the fixed size of a page in bytes (8KB).
	// This is the fundamental unit of I/O in OakDB.
	// NEVER CHANGE: Affects on-disk format.
	PageSize = 8192

	// PageHeaderCommonSize is the size of the common header present in all page types.
	// Contains: LSN(8) + PageID(4) + PageType(1) + Flags(1) + Reserved(2)
	PageHeaderCommonSize = 16

	// PageHeaderTypeSpecificSize is the size of the type-specific header extension.
	// Different page types use this space differently.
	PageHeaderTypeSpecificSize = 8

	// PageHeaderSize is the total header size (common + type-specific).
	PageHeaderSize = PageHeaderCommonSize + PageHeaderTypeSpecificSize // 24 bytes

	// PageSpecialSize is the size of the special space at the end of a page.
	// Used by index pages for sibling pointers, etc.
	PageSpecialSize = 24

	// PageChecksumSize is the size of the CRC32 checksum at the end of the page.
	PageChecksumSize = 4

	// PageDataSize is the usable data area size in a page.
	// Calculation: PageSize - PageHeaderSize - PageSpecialSize - PageChecksumSize
	PageDataSize = PageSize - PageHeaderSize - PageSpecialSize - PageChecksumSize // 8140 bytes

	// PageDataOffset is the byte offset where page data begins.
	PageDataOffset = PageHeaderSize // 24

	// PageSpecialOffset is the byte offset where special space begins.
	PageSpecialOffset = PageHeaderSize + PageDataSize // 8164

	// PageChecksumOffset is the byte offset where the checksum is stored.
	PageChecksumOffset = PageSpecialOffset + PageSpecialSize // 8188

	// ========================================
	// Heap Page (Slotted Page) Configuration
	// ========================================

	// LinePointerSize is the size of each line pointer in a slotted page.
	// Each line pointer contains: offset(2 bytes) + length(2 bytes) + flags(2 bytes)
	LinePointerSize = 6

	// TupleHeaderSize is the fixed size of a tuple header.
	// Contains: XMin(8) + XMax(8) + CommandID(4) + PrevVersionOffset(4) + Flags(2) + Reserved(6)
	TupleHeaderSize = 32

	// MaxTupleSize is the maximum size of a single tuple including header.
	// A tuple cannot be larger than the available page data space.
	MaxTupleSize = PageDataSize - LinePointerSize - TupleHeaderSize

	// MinTupleSize is the minimum tuple size (just the header).
	MinTupleSize = TupleHeaderSize

	// MaxTuplesPerPage is a theoretical maximum (if all tuples were minimum size).
	// Actual limit is much lower due to line pointer overhead and tuple data.
	MaxTuplesPerPage = (PageDataSize - PageSpecialSize) / (LinePointerSize + MinTupleSize)

	// ========================================
	// Page Allocator Configuration
	// ========================================

	// InitialPageAllocatorSize is the initial number of pages the allocator can track.
	// Each page requires 1 bit in the bitmap.
	// 1024 pages = 128 bytes of bitmap = supports 8MB database initially (with 8KB pages)
	InitialPageAllocatorSize = 1024

	// PageAllocatorGrowthFactor is how much the allocator grows when it runs out of space.
	// When bitmap is full, new size = current size * GrowthFactor
	PageAllocatorGrowthFactor = 2

	// MetaPageID is the reserved page ID for the metadata page.
	// Page 0 is always reserved for database metadata.
	MetaPageID = common.MetaPageID

	// FirstDataPageID is the first page ID available for actual data.
	// Data pages start from page 1 onwards (page 0 is meta page).
	FirstDataPageID = common.FirstPageID

	// MaxInternalKeys is the maximum number of keys in an internal node
	// Calculation: (PageSize - headers) / (keySize + pointerSize) / 2
	// (8192 - 64) / (4 + 4) / 2 ≈ 512
	MaxInternalKeys = 512 // Internal nodes can hold 512 keys
	// MaxLeafKeys is the maximum number of keys in a leaf node
	// Calculation: (PageSize - headers) / (keySize + ExtentInfoSize) / 2
	// (8192 - 64) / (4 + 20) / 2 ≈ 169
	MaxLeafKeys = 169 // Leaf nodes can hold 169 keys
	// MinKeys is the minimum number of keys before we should consider rebalancing
	// Not enforced in this implementation (no merge), but useful for future
	MinKeys = 64 // Minimum keys (for future merge support)
	// Node header size in bytes
	nodeHeaderSize = 16

	// ========================================
	// Disk Manager Configuration
	// ========================================

	// MagicNumber identifies an OakDB database file (0x4F414B44 = "OAKD")
	MagicNumber = 0x4F414B44

	// DatabaseVersion is the current database format version
	DatabaseVersion = 1

	// FileExtension for data files
	FileExtension = ".dat"

	// DirectIOAlignment is the alignment requirement for Direct I/O (4KB)
	DirectIOAlignment = 4096

	// DefaultDataDirectory is the default directory for database files
	DefaultDataDirectory = "data"

	// ========================================
	// B+ Tree Configuration
	// ========================================

	// BTreeInternalNodeHeaderSize is the header size for internal B+ tree nodes.
	// Contains: Level(2) + ItemCount(2) + RightSibling(4)
	BTreeInternalNodeHeaderSize = 8

	// BTreeLeafNodeHeaderSize is the header size for leaf B+ tree nodes.
	// Contains: Level(2) + ItemCount(2) + RightSibling(4)
	BTreeLeafNodeHeaderSize = 8

	// BTreeMinKeysPerNode is the minimum number of keys per B+ tree node.
	// This ensures the tree remains balanced.
	BTreeMinKeysPerNode = 4

	// BTreeMaxKeysPerNode is calculated based on page size and key/pointer sizes.
	// For now, this is a placeholder. Actual value depends on key size.
	BTreeMaxKeysPerNode = 340 // Approximate for 24-byte keys

	// ========================================
	// WAL (Write-Ahead Log) Configuration
	// ========================================

	// WALSegmentSize is the size of each WAL segment file (16MB).
	// When a segment fills up, a new one is created.
	WALSegmentSize = 16 * 1024 * 1024

	// WALRecordHeaderSize is the size of the WAL record header.
	// Contains: LSN(8) + PrevLSN(8) + TxnID(8) + Type(1) + Length(4) + Checksum(4)
	WALRecordHeaderSize = 33

	// WALRecordMaxSize is the maximum size of a single WAL record.
	// Cannot be larger than a page to ensure atomicity.
	WALRecordMaxSize = PageSize

	// WALBufferSize is the size of the in-memory WAL buffer.
	// WAL records are buffered before being flushed to disk.
	WALBufferSize = 64 * 1024 // 64KB

	// ========================================
	// Transaction Configuration
	// ========================================

	// MaxConcurrentTransactions is the maximum number of concurrent transactions.
	// This affects the size of transaction tables and snapshot structures.
	MaxConcurrentTransactions = 10000

	// TransactionIDSize is the size of a transaction ID in bytes.
	TransactionIDSize = 8 // 64-bit transaction IDs

	// ========================================
	// Buffer Pool Configuration
	// ========================================

	// MinBufferPoolFrames is the minimum number of buffer pool frames.
	// Database will not start with fewer frames than this.
	MinBufferPoolFrames = 16

	// MaxBufferPoolFrames is the maximum number of buffer pool frames.
	// With 8KB pages, this represents ~8GB of buffer pool.
	MaxBufferPoolFrames = 1024 * 1024

	// FrameSize is the size of each frame in the buffer pool (equals PageSize).
	FrameSize = PageSize

	// ========================================
	// Lock Manager Configuration
	// ========================================

	// LockHashTableSize is the number of buckets in the lock hash table.
	// Should be a prime number for better distribution.
	LockHashTableSize = 10007

	// MaxLocksPerTransaction is the maximum number of locks a single transaction can hold.
	MaxLocksPerTransaction = 1000

	// ========================================
	// VACUUM Configuration
	// ========================================

	// DeadTupleIndexBitmapSize is the size of the bitmap for tracking dead tuples.
	// This is the maximum number of tuples that can be tracked per table.
	DeadTupleIndexBitmapSize = 1024 * 1024 // 1M tuples

	// VacuumBatchSize is the number of tuples processed in one VACUUM batch.
	VacuumBatchSize = 1000

	// ========================================
	// Free Space Map Configuration
	// ========================================

	// FSMBitmapSize is the number of pages tracked in a single FSM page.
	// Each entry uses 1 byte to represent free space percentage (0-255).
	FSMBitmapSize = PageDataSize // 8140 pages per FSM page

	// ========================================
	// Alignment and Padding
	// ========================================

	// AlignmentSize is the alignment boundary for memory allocations.
	// Aligning to 8 bytes improves performance on most architectures.
	AlignmentSize = 8

	// ========================================
	// Checksum Configuration
	// ========================================

	// ChecksumAlgorithm documents which algorithm is used.
	// Currently: CRC32 (IEEE polynomial)
	ChecksumAlgorithm = "CRC32-IEEE"

	// ========================================
	// Misc Constants
	// ========================================

	// MaxFileNameLength is the maximum length of a database file name.
	MaxFileNameLength = 255

	// MaxTableNameLength is the maximum length of a table name.
	MaxTableNameLength = 64

	// MaxColumnNameLength is the maximum length of a column name.
	MaxColumnNameLength = 64

	// MaxIndexNameLength is the maximum length of an index name.
	MaxIndexNameLength = 64
)

// ValidateConstants ensures all constants are correctly configured.
// This should be called during initialization.
func ValidateConstants() error {
	// Verify page size calculations
	calculatedDataSize := PageSize - PageHeaderSize - PageSpecialSize - PageChecksumSize
	if calculatedDataSize != PageDataSize {
		return ErrInvalidPageConfiguration
	}

	// Verify offsets
	if PageDataOffset != PageHeaderSize {
		return ErrInvalidPageConfiguration
	}

	if PageSpecialOffset != PageHeaderSize+PageDataSize {
		return ErrInvalidPageConfiguration
	}

	if PageChecksumOffset != PageSpecialOffset+PageSpecialSize {
		return ErrInvalidPageConfiguration
	}

	// Verify total size
	totalSize := PageHeaderSize + PageDataSize + PageSpecialSize + PageChecksumSize
	if totalSize != PageSize {
		return ErrInvalidPageConfiguration
	}

	// Verify buffer pool constraints
	if MinBufferPoolFrames < 1 {
		return ErrInvalidBufferConfiguration
	}

	if MaxBufferPoolFrames < MinBufferPoolFrames {
		return ErrInvalidBufferConfiguration
	}

	return nil
}

var (
	ErrInvalidPageConfiguration   = &ConstantError{msg: "invalid page size configuration"}
	ErrInvalidBufferConfiguration = &ConstantError{msg: "invalid buffer pool configuration"}
)

// ConstantError represents an error in constant configuration.
type ConstantError struct {
	msg string
}

func (e *ConstantError) Error() string {
	return "constant configuration error: " + e.msg
}
