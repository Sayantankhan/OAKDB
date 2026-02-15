package allocator

import (
	"oakdb/pkg/common"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNwBitmapAllocator(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	assert.NotNil(t, allocator)
	assert.Equal(t, uint32(1024), allocator.GetNumPages())
	assert.Equal(t, uint32(1), allocator.GetNumAllocatedPages())
	assert.Equal(t, uint32(1023), allocator.GetNumFreePages())
	assert.True(t, allocator.IsAllocated(common.MetaPageID))
}

func TestNewBitmapAllocatorCustomSize(t *testing.T) {
	// Test with custom size
	allocator := NewBitmapAllocator(2048)
	assert.NotNil(t, allocator)
	assert.Equal(t, uint32(2048), allocator.GetNumPages())
	assert.Equal(t, uint32(1), allocator.GetNumAllocatedPages())
	assert.Equal(t, uint32(2047), allocator.GetNumFreePages())
	assert.True(t, allocator.IsAllocated(common.MetaPageID))
}

// TestAllocateSinglePage tests allocating a single page.
func TestAllocateSinglePage(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	pageID, err := allocator.AllocatePage()
	assert.NoError(t, err)
	assert.Equal(t, common.PageID(1), pageID) // First allocated page should be 1 (0 is meta)
	assert.True(t, allocator.IsAllocated(pageID))
	assert.Equal(t, uint32(2), allocator.GetNumAllocatedPages())
	assert.Equal(t, uint32(1022), allocator.GetNumFreePages())
}

// TestAllocateMultiplePages tests allocating multiple pages.
func TestAllocateMultiplePages(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	allocatedPages := make(map[common.PageID]bool)
	for i := 0; i < 100; i++ {
		pageID, err := allocator.AllocatePage()
		require.NoError(t, err)
		assert.False(t, allocatedPages[pageID], "Page %d allocated twice", pageID)
		allocatedPages[pageID] = true
		assert.True(t, allocator.IsAllocated(pageID))
	}

	assert.Equal(t, uint32(101), allocator.GetNumAllocatedPages()) // 100 + meta page
	assert.Equal(t, 100, len(allocatedPages))
}

// TestAllocateAllPages tests allocating all available pages.
func TestAllocateAllPages(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	totalPages := allocator.GetNumPages()
	expectedAllocations := totalPages - 1 // Exclude meta page

	// Allocate all free pages
	for i := uint32(0); i < expectedAllocations; i++ {
		_, err := allocator.AllocatePage()
		require.NoError(t, err)
	}

	assert.Equal(t, totalPages, allocator.GetNumAllocatedPages())
	assert.Equal(t, uint32(0), allocator.GetNumFreePages())

	// Try to allocate one more - should fail
	_, err := allocator.AllocatePage()
	assert.ErrorIs(t, err, common.ErrAllocatorNoFreePages)
}

// TestFreePage tests freeing a page.
func TestFreePage(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	// Allocate a page
	pageID, err := allocator.AllocatePage()
	require.NoError(t, err)
	assert.True(t, allocator.IsAllocated(pageID))

	// Free the page
	err = allocator.FreePage(pageID)
	require.NoError(t, err)
	assert.False(t, allocator.IsAllocated(pageID))
	assert.Equal(t, uint32(1), allocator.GetNumAllocatedPages()) // Only meta page
	assert.Equal(t, uint32(1023), allocator.GetNumFreePages())
}

func TestFreeAndReallocatePage(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	// Allocate a page
	pageID, err := allocator.AllocatePage()
	require.NoError(t, err)
	assert.True(t, allocator.IsAllocated(pageID))

	// Free the page
	err = allocator.FreePage(pageID)
	require.NoError(t, err)
	assert.False(t, allocator.IsAllocated(pageID))

	// Reallocate - should get the same page ID back
	newPageID, err := allocator.AllocatePage()
	require.NoError(t, err)
	assert.Equal(t, pageID, newPageID)
	assert.True(t, allocator.IsAllocated(newPageID))
}

func TestFreeAndReallocatePages(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	// Allocate multiple pages
	pageIDs := make([]common.PageID, 0)
	for i := 0; i < 10; i++ {
		pageID, err := allocator.AllocatePage()
		require.NoError(t, err)
		pageIDs = append(pageIDs, pageID)
	}
	// Free pages 2, 5, 8
	err := allocator.FreePage(pageIDs[2])
	require.NoError(t, err)
	err = allocator.FreePage(pageIDs[5])
	require.NoError(t, err)
	err = allocator.FreePage(pageIDs[8])
	require.NoError(t, err)

	assert.Equal(t, uint32(8), allocator.GetNumAllocatedPages()) // 10 allocated - 3 freed + meta page
	assert.Equal(t, uint32(1016), allocator.GetNumFreePages())

	// Allocate 3 more pages - should reuse freed pages
	newPage1, err := allocator.AllocatePage()
	require.NoError(t, err)
	newPage2, err := allocator.AllocatePage()
	require.NoError(t, err)
	newPage3, err := allocator.AllocatePage()
	require.NoError(t, err)

	// Should have reused the freed pages
	reusedPages := map[common.PageID]bool{
		pageIDs[2]: false,
		pageIDs[5]: false,
		pageIDs[8]: false,
	}
	reusedPages[newPage1] = true
	reusedPages[newPage2] = true
	reusedPages[newPage3] = true

	// All 3 freed pages should have been reused
	for _, wasReused := range reusedPages {
		assert.True(t, wasReused, "Expected freed page to be reused")
	}
}

// TestFreeInvalidPage tests error handling for invalid page IDs.
func TestFreeInvalidPage(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	// Try to free page beyond range
	err := allocator.FreePage(common.PageID(10000))
	assert.ErrorIs(t, err, common.ErrAllocatorInvalidPageID)

	// Try to free meta page
	err = allocator.FreePage(common.MetaPageID)
	assert.ErrorIs(t, err, common.ErrAllocatorInvalidPageID)
}

// TestIsAllocated tests the IsAllocated method.
func TestIsAllocated(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	// Meta page should be allocated
	assert.True(t, allocator.IsAllocated(common.MetaPageID))

	// Page 1 should be free
	assert.False(t, allocator.IsAllocated(common.FirstPageID))

	// Allocate page 1
	pageID, err := allocator.AllocatePage()
	require.NoError(t, err)
	assert.Equal(t, common.FirstPageID, pageID)
	assert.True(t, allocator.IsAllocated(pageID))

	// Invalid page IDs should return false
	assert.False(t, allocator.IsAllocated(common.PageID(10000)))
	assert.False(t, allocator.IsAllocated(common.InvalidPageID))
}

// TestGrow tests growing the allocator.
func TestGrow(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	initialPages := allocator.GetNumPages()
	assert.Equal(t, uint32(1024), initialPages)

	// Grow to 2048 pages
	err := allocator.Grow(2048)
	require.NoError(t, err)
	assert.Equal(t, uint32(2048), allocator.GetNumPages())

	// Allocate page 2000 (should be in new range)
	allocator.allocateSystemPage(common.PageID(2000))
	assert.True(t, allocator.IsAllocated(common.PageID(2000)))

	// Try to grow to smaller size - should be no-op
	err = allocator.Grow(1024)
	require.NoError(t, err)
	assert.Equal(t, uint32(2048), allocator.GetNumPages()) // Unchanged
}

// TestReset tests resetting the allocator.
func TestReset(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	// Allocate some pages
	for i := 0; i < 50; i++ {
		_, err := allocator.AllocatePage()
		require.NoError(t, err)
	}

	assert.Equal(t, uint32(51), allocator.GetNumAllocatedPages()) // 50 + meta

	// Reset
	allocator.Reset()

	assert.Equal(t, uint32(1), allocator.GetNumAllocatedPages()) // Only meta page
	assert.Equal(t, uint32(1023), allocator.GetNumFreePages())
	assert.True(t, allocator.IsAllocated(common.MetaPageID))
	assert.False(t, allocator.IsAllocated(common.FirstPageID))
}

// TestMultiLevelBitmap tests the multi-level bitmap functionality.
func TestMultiLevelBitmap(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	// Allocate enough pages to fill the first summary block
	for i := 1; i < BitsPerWord; i++ {
		pageID, err := allocator.AllocatePage()
		require.NoError(t, err)
		assert.Equal(t, common.PageID(i), pageID)
	}

	// Block 0 should be full now
	assert.True(t, allocator.isBlockFull(0))

	// Next allocation should come from block 1 (page 64)
	pageID, err := allocator.AllocatePage()
	require.NoError(t, err)
	assert.Equal(t, common.PageID(64), pageID)

	// Block 1 should not be full
	assert.False(t, allocator.isBlockFull(1))

}

// TestConcurrentAllocation tests concurrent page allocation.
func TestConcurrentAllocation(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	numGoroutines := 10
	pagesPerGoroutine := 10
	results := make(chan common.PageID, numGoroutines*pagesPerGoroutine)

	// Launch concurrent allocations
	for i := 0; i < numGoroutines; i++ {
		go func() {
			for j := 0; j < pagesPerGoroutine; j++ {
				pageID, err := allocator.AllocatePage()
				if err == nil {
					results <- pageID
				}
			}
		}()
	}

	// Collect results
	allocatedPages := make(map[common.PageID]bool)
	for i := 0; i < numGoroutines*pagesPerGoroutine; i++ {
		pageID := <-results
		assert.False(t, allocatedPages[pageID], "Page %d allocated twice", pageID)
		allocatedPages[pageID] = true
	}

	assert.Equal(t, numGoroutines*pagesPerGoroutine, len(allocatedPages))
}

// TestConcurrentFree tests concurrent page freeing.
func TestConcurrentFree(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	// Allocate 100 pages
	pages := make([]common.PageID, 100)
	for i := 0; i < 100; i++ {
		pageID, err := allocator.AllocatePage()
		require.NoError(t, err)
		pages[i] = pageID
	}

	// Free them concurrently
	done := make(chan bool, 100)
	for i := 0; i < 100; i++ {
		go func(pageID common.PageID) {
			err := allocator.FreePage(pageID)
			assert.NoError(t, err)
			done <- true
		}(pages[i])
	}

	// Wait for all to complete
	for i := 0; i < 100; i++ {
		<-done
	}

	assert.Equal(t, uint32(1), allocator.GetNumAllocatedPages()) // Only meta page
}

// TestAllocationPattern tests realistic allocation patterns.
func TestAllocationPattern(t *testing.T) {
	allocator := NewBitmapAllocator(0)

	// Simulate a realistic pattern:
	// 1. Allocate 200 pages
	// 2. Free every 3rd page
	// 3. Allocate 100 more pages
	// 4. Verify no duplicate allocations

	allocated := make(map[common.PageID]bool)

	// Step 1: Allocate 200 pages
	for i := 0; i < 200; i++ {
		pageID, err := allocator.AllocatePage()
		require.NoError(t, err)
		allocated[pageID] = true
	}

	// Step 2: Free every 3rd page
	freedCount := 0
	for pageID := range allocated {
		if freedCount%3 == 0 {
			err := allocator.FreePage(pageID)
			require.NoError(t, err)
			delete(allocated, pageID)
		}
		freedCount++
	}

	// Step 3: Allocate 100 more pages
	for i := 0; i < 100; i++ {
		pageID, err := allocator.AllocatePage()
		require.NoError(t, err)
		assert.False(t, allocated[pageID], "Page %d was already allocated", pageID)
		allocated[pageID] = true
	}

	// Step 4: Verify all allocated pages are marked as allocated
	for pageID := range allocated {
		assert.True(t, allocator.IsAllocated(pageID))
	}
}

// ================ Benchmarks ================
// BenchmarkAllocatePage benchmarks page allocation.
func BenchmarkAllocatePage(b *testing.B) {
	allocator := NewBitmapAllocator(0)
	allocator.Grow(uint32(b.N + 1024))

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := allocator.AllocatePage()
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkFreePage benchmarks page freeing.
func BenchmarkFreePage(b *testing.B) {
	allocator := NewBitmapAllocator(0)
	allocator.Grow(uint32(b.N + 1024))

	// Pre-allocate pages
	pages := make([]common.PageID, b.N)
	for i := 0; i < b.N; i++ {
		pageID, _ := allocator.AllocatePage()
		pages[i] = pageID
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		allocator.FreePage(pages[i])
	}
}

// BenchmarkIsAllocated benchmarks checking allocation status.
func BenchmarkIsAllocated(b *testing.B) {
	allocator := NewBitmapAllocator(0)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		allocator.IsAllocated(common.PageID(i % 1024))
	}
}
