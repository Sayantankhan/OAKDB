package common

import "fmt"

// ========================================
// Core Type Aliases
// ========================================

// PageID is a unique identifier for a page in the database.
// Using uint32 allows for up to 4 billion pages.
// With 8KB pages, this supports databases up to 32TB.
type PageID uint32

// TransactionID is a unique identifier for a transaction.
// Using uint64 eliminates transaction ID wraparound issues.
type TransactionID uint64

// LSN (Log Sequence Number) represents a position in the WAL.
// Monotonically increasing, never wraps around.
type LSN uint64

// TableID is a unique identifier for a table.
type TableID uint32

// IndexID is a unique identifier for an index.
type IndexID uint32

// SlotID is the slot number within a page (for heap pages).
// Using uint16 allows up to 65,535 slots per page.
type SlotID uint16

// FrameID is an identifier for a frame in the buffer pool.
type FrameID uint32

// CommandID is used within a transaction to order operations.
// Allows up to 4 billion operations per transaction.
type CommandID uint32

// FileID is a unique identifier for a data file.
type FileID uint32

// ========================================
// Invalid/Special Values
// ========================================

const (
	// Page IDs
	InvalidPageID PageID = 0xFFFFFFFF // No page / null reference
	MetaPageID    PageID = 0          // Reserved for database metadata page
	FirstPageID   PageID = 1
	MaxPageID     PageID = 0xFFFFFFFF // 4,294,967,294 = Highest valid page

	// Transaction IDs
	InvalidTransactionID TransactionID = 0
	FirstTransactionID   TransactionID = 1
	FrozenTransactionID  TransactionID = 2 // For frozen tuples (if needed)

	// LSN
	InvalidLSN LSN = 0
	FirstLSN   LSN = 1

	// Slot IDs
	InvalidSlotID SlotID = 0xFFFF

	// Frame IDs
	InvalidFrameID FrameID = 0xFFFFFFFF

	// Table/Index IDs
	InvalidTableID TableID = 0
	InvalidIndexID IndexID = 0
)

// ========================================
// Page Types
// ========================================

// PageType identifies the type of a page.
type PageType uint8

const (
	PageTypeInvalid PageType = 0
	PageTypeHeap    PageType = 1 // Table data (slotted page)
	PageTypeIndex   PageType = 2 // B+ tree index page
	PageTypeMeta    PageType = 3 // Metadata page
	PageTypeFSM     PageType = 4 // Free Space Map
	PageTypeWAL     PageType = 5 // WAL page (if needed)
)

// String returns a human-readable representation of the page type.
func (pt PageType) String() string {
	switch pt {
	case PageTypeInvalid:
		return "INVALID"
	case PageTypeHeap:
		return "HEAP"
	case PageTypeIndex:
		return "INDEX"
	case PageTypeMeta:
		return "META"
	case PageTypeFSM:
		return "FSM"
	case PageTypeWAL:
		return "WAL"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", pt)
	}
}

// IsValid returns true if the page type is valid.
func (pt PageType) IsValid() bool {
	return pt >= PageTypeHeap && pt <= PageTypeWAL
}

// ========================================
// Page Flags
// ========================================

// PageFlags represents flags stored in a page header.
type PageFlags uint8

const (
	PageFlagDirty      PageFlags = 1 << 0 // Page has been modified
	PageFlagAllVisible PageFlags = 1 << 1 // All tuples visible to all txns (VACUUM hint)
	PageFlagHasFree    PageFlags = 1 << 2 // Page has free space
	PageFlagFull       PageFlags = 1 << 3 // Page is full (no free space)
	// Bits 4-7 reserved for future use
)

// HasFlag checks if a specific flag is set.
func (pf PageFlags) HasFlag(flag PageFlags) bool {
	return pf&flag != 0
}

// SetFlag sets a specific flag.
func (pf *PageFlags) SetFlag(flag PageFlags) {
	*pf |= flag
}

// ClearFlag clears a specific flag.
func (pf *PageFlags) ClearFlag(flag PageFlags) {
	*pf &^= flag
}

// ========================================
// Tuple ID
// ========================================

// TupleID uniquely identifies a tuple in the database.
// Combination of page ID and slot number.
type TupleID struct {
	PageID PageID
	SlotID SlotID
}

// String returns a human-readable representation of the tuple ID.
func (tid TupleID) String() string {
	return fmt.Sprintf("(%d,%d)", tid.PageID, tid.SlotID)
}

// IsValid returns true if the tuple ID is valid.
func (tid TupleID) IsValid() bool {
	return tid.PageID != InvalidPageID && tid.SlotID != InvalidSlotID
}

// NewTupleID creates a new TupleID.
func NewTupleID(pageID PageID, slotID SlotID) TupleID {
	return TupleID{
		PageID: pageID,
		SlotID: slotID,
	}
}

// ========================================
// File ID
// ========================================
const (
	// File IDs
	InvalidFileID FileID = 0
	MetaFileID    FileID = 1
	FirstFileID   FileID = 2
)
