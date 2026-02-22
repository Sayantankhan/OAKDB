package common

import "fmt"

// ErrorCategory represents a category of errors for better organization and handling.
type ErrorCategory string

const (
	ErrCategoryDisk        ErrorCategory = "DISK"
	ErrCategoryBuffer      ErrorCategory = "BUFFER"
	ErrCategoryWAL         ErrorCategory = "WAL"
	ErrCategoryTransaction ErrorCategory = "TRANSACTION"
	ErrCategoryLock        ErrorCategory = "LOCK"
	ErrCategoryIndex       ErrorCategory = "INDEX"
	ErrCategoryHeap        ErrorCategory = "HEAP"
	ErrCategoryRecovery    ErrorCategory = "RECOVERY"
	ErrCategoryVacuum      ErrorCategory = "VACUUM"
	ErrCategoryConfig      ErrorCategory = "CONFIG"
	ErrCategoryInternal    ErrorCategory = "INTERNAL"
)

// DBError is the base error type for OakDB.
// It provides structured error information with categories, codes, and context.
type DBError struct {
	Category ErrorCategory
	Code     string
	Message  string
	Err      error                  // Underlying error (for wrapping)
	Context  map[string]interface{} // Additional context
}

// Error implements the error interface.
func (e *DBError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("[%s:%s] %s: %v", e.Category, e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("[%s:%s] %s", e.Category, e.Code, e.Message)
}

// Unwrap returns the underlying error for error chain support.
func (e *DBError) Unwrap() error {
	return e.Err
}

// WithContext adds context to the error and returns the error for chaining.
func (e *DBError) WithContext(key string, value interface{}) *DBError {
	if e.Context == nil {
		e.Context = make(map[string]interface{})
	}
	e.Context[key] = value
	return e
}

// WithError wraps an underlying error.
func (e *DBError) WithError(err error) *DBError {
	newErr := *e // Copy the error
	newErr.Err = err
	return &newErr
}

// ========================================
// Disk Layer Errors
// ========================================

var (
	ErrHeapTupleNotFound = &DBError{
		Category: ErrCategoryHeap,
		Code:     "HEAP001",
		Message:  "tuple not found",
	}

	ErrHeapTupleTooLarge = &DBError{
		Category: ErrCategoryHeap,
		Code:     "HEAP002",
		Message:  "tuple too large for page",
	}

	ErrHeapPageFull = &DBError{
		Category: ErrCategoryHeap,
		Code:     "HEAP003",
		Message:  "heap page is full",
	}

	ErrHeapInvalidSlot = &DBError{
		Category: ErrCategoryHeap,
		Code:     "HEAP004",
		Message:  "invalid slot ID",
	}

	ErrHeapCorruptedPage = &DBError{
		Category: ErrCategoryHeap,
		Code:     "HEAP005",
		Message:  "corrupted heap page",
	}

	// Allocator errors
	ErrAllocatorNoFreePages = &DBError{
		Category: ErrCategoryDisk,
		Code:     "ALLOC001",
		Message:  "no free pages available",
	}

	ErrAllocatorInvalidPageID = &DBError{
		Category: ErrCategoryDisk,
		Code:     "ALLOC002",
		Message:  "invalid page ID for allocator operation",
	}

	ErrAllocatorPageAlreadyAllocated = &DBError{
		Category: ErrCategoryDisk,
		Code:     "ALLOC003",
		Message:  "page already allocated",
	}

	ErrAllocatorPageAlreadyFree = &DBError{
		Category: ErrCategoryDisk,
		Code:     "ALLOC004",
		Message:  "page already free",
	}

	// File operations
	ErrDiskFileNotFound = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK001",
		Message:  "file not found",
	}

	ErrDiskFileExists = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK002",
		Message:  "file already exists",
	}

	ErrDiskCreateFailed = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK003",
		Message:  "failed to create file",
	}

	ErrDiskOpenFailed = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK004",
		Message:  "failed to open file",
	}

	ErrDiskCloseFailed = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK005",
		Message:  "failed to close file",
	}

	ErrDiskNotOpen = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK006",
		Message:  "disk manager is not open",
	}

	// I/O operations
	ErrDiskReadFailed = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK010",
		Message:  "failed to read from disk",
	}

	ErrDiskWriteFailed = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK011",
		Message:  "failed to write to disk",
	}

	ErrDiskSyncFailed = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK012",
		Message:  "failed to sync data to disk",
	}

	ErrDiskSeekFailed = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK013",
		Message:  "failed to seek in file",
	}

	// Page operations
	ErrDiskInvalidPageID = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK020",
		Message:  "invalid page ID",
	}

	ErrDiskPageOutOfBounds = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK021",
		Message:  "page ID out of bounds",
	}

	ErrDiskPageSizeMismatch = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK022",
		Message:  "page size mismatch",
	}

	// Data integrity
	ErrDiskChecksumMismatch = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK030",
		Message:  "page checksum mismatch - data corruption detected",
	}

	ErrDiskCorruptedData = &DBError{
		Category: ErrCategoryDisk,
		Code:     "DISK031",
		Message:  "corrupted data detected",
	}
)

// ========================================
// Buffer Pool Errors
// ========================================

var (
	ErrBufferPoolFull = &DBError{
		Category: ErrCategoryBuffer,
		Code:     "BUF001",
		Message:  "buffer pool is full, no free frames available",
	}

	ErrBufferPagePinned = &DBError{
		Category: ErrCategoryBuffer,
		Code:     "BUF002",
		Message:  "cannot evict page, still pinned",
	}

	ErrBufferPageNotFound = &DBError{
		Category: ErrCategoryBuffer,
		Code:     "BUF003",
		Message:  "page not found in buffer pool",
	}

	ErrBufferInvalidFrame = &DBError{
		Category: ErrCategoryBuffer,
		Code:     "BUF004",
		Message:  "invalid frame ID",
	}

	ErrBufferPinCountOverflow = &DBError{
		Category: ErrCategoryBuffer,
		Code:     "BUF005",
		Message:  "pin count overflow",
	}

	ErrBufferInvalidPageID = &DBError{
		Category: ErrCategoryBuffer,
		Code:     "BUF006",
		Message:  "invalid page ID for buffer operation",
	}
)

// ========================================
// WAL Errors
// ========================================

var (
	ErrWALWriteFailed = &DBError{
		Category: ErrCategoryWAL,
		Code:     "WAL001",
		Message:  "failed to write WAL record",
	}

	ErrWALReadFailed = &DBError{
		Category: ErrCategoryWAL,
		Code:     "WAL002",
		Message:  "failed to read WAL record",
	}

	ErrWALCorrupted = &DBError{
		Category: ErrCategoryWAL,
		Code:     "WAL003",
		Message:  "WAL file corrupted",
	}

	ErrWALSegmentFull = &DBError{
		Category: ErrCategoryWAL,
		Code:     "WAL004",
		Message:  "WAL segment is full",
	}

	ErrWALInvalidLSN = &DBError{
		Category: ErrCategoryWAL,
		Code:     "WAL005",
		Message:  "invalid LSN",
	}

	ErrWALFlushFailed = &DBError{
		Category: ErrCategoryWAL,
		Code:     "WAL006",
		Message:  "failed to flush WAL",
	}

	ErrWALArchiveFailed = &DBError{
		Category: ErrCategoryWAL,
		Code:     "WAL007",
		Message:  "failed to archive WAL segment",
	}
)

// ========================================
// Helper Functions
// ========================================

// NewDiskError creates a disk error with context.
func NewDiskError(base *DBError, err error, pageID PageID) *DBError {
	return &DBError{
		Category: base.Category,
		Code:     base.Code,
		Message:  base.Message,
		Err:      err,
		Context: map[string]interface{}{
			"page_id": pageID,
		},
	}
}

// NewBufferError creates a buffer pool error with context.
func NewBufferError(base *DBError, pageID PageID, frameID FrameID) *DBError {
	return &DBError{
		Category: base.Category,
		Code:     base.Code,
		Message:  base.Message,
		Context: map[string]interface{}{
			"page_id":  pageID,
			"frame_id": frameID,
		},
	}
}

// IsFatal returns true if the error is fatal and requires shutdown.
func IsFatal(err error) bool {
	if dbErr, ok := err.(*DBError); ok {
		switch dbErr.Code {
		case "DISK030", "DISK031": // Data corruption
			return true
		case "WAL003": // WAL corrupted
			return true
		case "REC001", "REC004": // Recovery failed or corrupted WAL
			return true
		}
	}
	return false
}
