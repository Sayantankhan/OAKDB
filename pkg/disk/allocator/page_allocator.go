package allocator

import "oakdb/pkg/common"

// PageAllocator manages the allocation and deallocation of pages.
// It tracks which pages are free and which are allocated using a bitmap.
type PageAllocator interface {

	// AllocatePage allocates a free page and returns its page ID.
	// Returns ErrAllocatorNoFreePages if no free pages are available
	AllocatePage() (common.PageID, error)

	// FreePage marks a page as free and available for reuse.
	// Returns ErrAllocatorInvalidPageID if the page ID is invalid.
	// Returns ErrAllocatorPageAlreadyFree if the page is already free.
	FreePage(pageID common.PageID) error

	// IsAllocated checks if a page is currently allocated.
	// Returns true if allocated, false if free.
	// Returns false for invalid page IDs.
	IsAllocated(pageID common.PageID) bool

	// GetNumPages returns the total number of pages currently tracked by the allocator.
	// This includes both allocated and free pages.
	GetNumPages() uint32

	// GetNumAllocatedPages returns the count of allocated pages.
	GetNumAllocatedPages() uint32

	// GetNumFreePages returns the count of free pages.
	GetNumFreePages() uint32

	// Grow expands the allocator to track more pages.
	// Used when the database file grows beyond the current tracking capacity.
	Grow(newSize uint32) error

	// Reset clears all allocations and resets the allocator to initial state.
	// Used for testing or database initialization.
	Reset()
}
