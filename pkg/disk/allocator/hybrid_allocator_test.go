package allocator

import (
	"oakdb/pkg/common"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ==============================================================================
// Basic Functionality Tests
// ==============================================================================
func TestNewHybridPageAllocator(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Allocate from bootsrtap allocator
	pageId, err := allocator.AllocateBootstrapPage()
	require.NoError(t, err)
	assert.LessOrEqual(t, pageId, BootstrapEndPage)
	// Verify allocation
	assert.True(t, allocator.IsAllocated(pageId))
}

// TestAllocateSinglePage tests allocating a single page.
func TestAllocateSinglePage(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Allocate first page
	pageID, err := allocator.AllocatePage()
	require.NoError(t, err)
	assert.Equal(t, common.PageID(1), pageID) // Should start from 1 - As Meta page is reserved

	// Verify page is allocated
	assert.True(t, allocator.IsAllocated(pageID))
}

// TestAllocateMultiplePages tests allocating multiple pages.
func TestAllocateMultiplePages(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	numPages := 2000
	allocatedPages := make(map[common.PageID]bool)

	// Allocate 100 pages
	for i := 0; i < numPages; i++ {
		pageID, err := allocator.AllocatePage()
		require.NoError(t, err)

		// Ensure no duplicate allocations
		assert.False(t, allocatedPages[pageID], "Page %d allocated twice", pageID)
		allocatedPages[pageID] = true

		// Verify allocation
		assert.True(t, allocator.IsAllocated(pageID))
	}

	// Verify we allocated exactly 100 unique pages
	assert.Equal(t, numPages, len(allocatedPages))
}

// ==============================================================================
// Bootstrap Region Tests
// ==============================================================================
func TestBootstrapAllocation(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Allocate from bootstrap region
	pageID, err := allocator.AllocateBootstrapPage()
	require.NoError(t, err)
	assert.LessOrEqual(t, pageID, BootstrapEndPage)

	// Verify allocation
	assert.True(t, allocator.IsAllocated(pageID))
}

// TestBootstrapToExtentTransition tests transition from bootstrap to extent allocator.
func TestBootstrapToExtentTransition(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Allocate all bootstrap pages (1-1023) 0 is reserved for meta page
	for i := 1; i < BootstrapPages; i++ {
		pageID, err := allocator.AllocatePage()
		require.NoError(t, err)
		assert.LessOrEqual(t, pageID, BootstrapEndPage)
	}

	// Next allocation should come from extent allocator
	pageID, err := allocator.AllocatePage()
	require.NoError(t, err)
	assert.GreaterOrEqual(t, pageID, ExtentStartPage, "Should allocate from extent region")

	// Verify allocation
	assert.True(t, allocator.IsAllocated(pageID))
}

//==============================================================================
// Extent Region Tests
//==============================================================================

// TestExtentAllocation tests allocating from extent region.
func TestExtentAllocation(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Explicitly allocate from extent region
	pageID, err := allocator.AllocateExtentPage()
	require.NoError(t, err)
	assert.GreaterOrEqual(t, pageID, ExtentStartPage)

	// Verify allocation
	assert.True(t, allocator.IsAllocated(pageID))
}

// TestMultipleExtents tests allocating across multiple extents.
func TestMultipleExtents(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Allocate multiple extents worth of pages
	numPages := 200 // More than one extent (64 pages)
	for i := 0; i < numPages; i++ {
		pageID, err := allocator.AllocateExtentPage()
		require.NoError(t, err)
		assert.GreaterOrEqual(t, pageID, ExtentStartPage)
	}
}

//==============================================================================
// Free Page Tests
//==============================================================================

// TestFreePage tests freeing a page.
func TestFreePage(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Allocate a page
	pageID, err := allocator.AllocatePage()
	require.NoError(t, err)
	assert.True(t, allocator.IsAllocated(pageID))

	// Free the page
	err = allocator.FreePage(pageID)
	require.NoError(t, err)
	assert.False(t, allocator.IsAllocated(pageID))
}

// TestFreeBootstrapPage tests freeing from bootstrap region.
func TestFreeBootstrapPage(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Allocate bootstrap page
	pageID, err := allocator.AllocateBootstrapPage()
	require.NoError(t, err)

	// Free it
	err = allocator.FreePage(pageID)
	require.NoError(t, err)
	assert.False(t, allocator.IsAllocated(pageID))

	// Should be able to reallocate it
	pageID2, err := allocator.AllocateBootstrapPage()
	require.NoError(t, err)
	assert.Equal(t, pageID, pageID2, "Should reuse freed page")
}

// TestFreeExtentPage tests freeing from extent region.
func TestFreeExtentPage(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Allocate extent page
	pageID, err := allocator.AllocateExtentPage()
	require.NoError(t, err)

	// Free it
	err = allocator.FreePage(pageID)
	require.NoError(t, err)
	assert.False(t, allocator.IsAllocated(pageID))
}

// TestFreeAndReallocate tests freeing and reallocating pages.
func TestFreeAndReallocate(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Allocate pages
	page1, err := allocator.AllocatePage()
	require.NoError(t, err)

	page2, err := allocator.AllocatePage()
	require.NoError(t, err)

	page3, err := allocator.AllocatePage()
	require.NoError(t, err)

	// Free middle page
	err = allocator.FreePage(page2)
	require.NoError(t, err)

	// Allocate again - should reuse freed page
	page4, err := allocator.AllocatePage()
	require.NoError(t, err)
	assert.Equal(t, page2, page4, "Should reuse freed page")

	// Verify state
	assert.True(t, allocator.IsAllocated(page1))
	assert.True(t, allocator.IsAllocated(page2))
	assert.True(t, allocator.IsAllocated(page3))
}

//==============================================================================
// Persistence Tests
//==============================================================================

// TestPersistence tests that allocator state persists across close/open.
func TestPersistence(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	var allocatedPages []common.PageID

	// Create allocator and allocate pages
	{
		allocator, err := NewHybridPageAllocator(filePath)
		require.NoError(t, err)

		for i := 0; i < 100; i++ {
			pageID, err := allocator.AllocatePage()
			require.NoError(t, err)
			allocatedPages = append(allocatedPages, pageID)
		}

		// Close to persist
		err = allocator.Close()
		require.NoError(t, err)
	}

	// Reopen and verify
	{
		allocator, err := OpenHybridPageAllocator(filePath)
		require.NoError(t, err)
		defer allocator.Close()

		// Verify all previously allocated pages are still allocated
		for _, pageID := range allocatedPages {
			assert.True(t, allocator.IsAllocated(pageID), "Page %d should still be allocated", pageID)
		}

		// Allocate a new page - should not conflict
		newPageID, err := allocator.AllocatePage()
		require.NoError(t, err)
		assert.NotContains(t, allocatedPages, newPageID, "New page should be different")
	}
}

// TestPersistenceWithExtents tests persistence when using extent allocator.
func TestPersistenceWithExtents(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	var allocatedPages []common.PageID

	// Create and allocate
	{
		allocator, err := NewHybridPageAllocator(filePath)
		require.NoError(t, err)

		// Allocate pages from extent region
		for i := 0; i < 200; i++ {
			pageID, err := allocator.AllocateExtentPage()
			require.NoError(t, err)
			allocatedPages = append(allocatedPages, pageID)
		}

		err = allocator.Close()
		require.NoError(t, err)
	}

	// Reopen and verify
	{
		allocator, err := OpenHybridPageAllocator(filePath)
		require.NoError(t, err)
		defer allocator.Close()

		// Verify all pages still allocated
		for _, pageID := range allocatedPages {
			assert.True(t, allocator.IsAllocated(pageID), "Page %d should still be allocated", pageID)
		}
	}
}

//==============================================================================
// Sync Tests
//==============================================================================

// TestSync tests explicit sync operation.
func TestSync(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Allocate pages
	for i := 0; i < 50; i++ {
		_, err := allocator.AllocatePage()
		require.NoError(t, err)
	}

	// Sync
	err = allocator.Sync()
	require.NoError(t, err)

	// Should still be able to allocate
	_, err = allocator.AllocatePage()
	require.NoError(t, err)
}

//==============================================================================
// Reset Tests
//==============================================================================

// TestReset tests resetting the allocator.
func TestReset(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Allocate some pages
	for i := 1; i < 10; i++ {
		_, err := allocator.AllocatePage()
		require.NoError(t, err)
	}

	// Reset
	allocator.Reset()

	// Should be able to allocate from page 0 again
	pageID, err := allocator.AllocatePage()
	require.NoError(t, err)
	assert.Equal(t, common.PageID(1), pageID)
}

//==============================================================================
// Concurrency Tests
//==============================================================================

// TestConcurrentAllocation tests concurrent page allocation.
func TestConcurrentAllocation(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	numGoroutines := 10
	pagesPerGoroutine := 20

	type result struct {
		pageID common.PageID
		err    error
	}

	results := make(chan result, numGoroutines*pagesPerGoroutine)

	// Spawn goroutines to allocate pages concurrently
	var wg sync.WaitGroup
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < pagesPerGoroutine; j++ {
				pageID, err := allocator.AllocatePage()
				results <- result{pageID: pageID, err: err}
			}
		}()
	}

	wg.Wait()
	close(results)

	// Collect results
	allocatedPages := make(map[common.PageID]bool)
	for res := range results {
		require.NoError(t, res.err)

		// Check for duplicate allocations
		assert.False(t, allocatedPages[res.pageID], "Page %d allocated multiple times", res.pageID)
		allocatedPages[res.pageID] = true
	}

	// Verify we got exactly the right number of unique pages
	assert.Equal(t, numGoroutines*pagesPerGoroutine, len(allocatedPages))
}

// TestConcurrentFree tests concurrent page freeing.
func TestConcurrentFree(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hybrid.dat")

	allocator, err := NewHybridPageAllocator(filePath)
	require.NoError(t, err)
	defer allocator.Close()

	// Allocate pages first
	var pages []common.PageID
	for i := 0; i < 100; i++ {
		pageID, err := allocator.AllocatePage()
		require.NoError(t, err)
		pages = append(pages, pageID)
	}

	// Free pages concurrently
	numGoroutines := 10
	pagesPerGoroutine := 10
	errors := make(chan error, numGoroutines*pagesPerGoroutine)

	var wg sync.WaitGroup
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(start int) {
			defer wg.Done()
			for j := 0; j < pagesPerGoroutine; j++ {
				err := allocator.FreePage(pages[start+j])
				errors <- err
			}
		}(i * pagesPerGoroutine)
	}

	wg.Wait()
	close(errors)

	// Check all frees succeeded
	for err := range errors {
		assert.NoError(t, err)
	}

	// Verify all are freed
	for i := 0; i < numGoroutines*pagesPerGoroutine; i++ {
		assert.False(t, allocator.IsAllocated(pages[i]))
	}
}

//==============================================================================
// Performance Benchmarks
//==============================================================================

// BenchmarkHybridPageAllocator benchmarks allocator operations.
func BenchmarkHybridPageAllocator(b *testing.B) {
	tmpDir := b.TempDir()
	filePath := filepath.Join(tmpDir, "bench_hybrid.dat")

	b.Run("AllocatePage", func(b *testing.B) {
		allocator, err := NewHybridPageAllocator(filePath)
		if err != nil {
			b.Fatal(err)
		}
		defer allocator.Close()

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := allocator.AllocatePage()
			if err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
	})

	b.Run("AllocateBootstrapPage", func(b *testing.B) {
		allocator, err := NewHybridPageAllocator(filePath)
		if err != nil {
			b.Fatal(err)
		}
		defer allocator.Close()

		b.ResetTimer()
		for i := 0; i < b.N; i++ {

			if i >= BootstrapPages-1 {
				b.StopTimer()
				allocator.Reset()
				b.StartTimer()
			}

			_, err := allocator.AllocateBootstrapPage()
			if err != nil {
				b.Fatal(err)
			}

		}
		b.StopTimer()
	})

	b.Run("AllocateExtentPage", func(b *testing.B) {
		allocator, err := NewHybridPageAllocator(filePath)
		if err != nil {
			b.Fatal(err)
		}
		defer allocator.Close()

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := allocator.AllocateExtentPage()
			if err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
	})

	b.Run("FreePage", func(b *testing.B) {
		allocator, err := NewHybridPageAllocator(filePath)
		if err != nil {
			b.Fatal(err)
		}
		defer allocator.Close()

		// Pre-allocate pages
		pages := make([]common.PageID, b.N)
		for i := 0; i < b.N; i++ {
			pages[i], err = allocator.AllocatePage()
			if err != nil {
				b.Fatal(err)
			}
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			err := allocator.FreePage(pages[i])
			if err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
	})

	b.Run("IsAllocated", func(b *testing.B) {
		allocator, err := NewHybridPageAllocator(filePath)
		if err != nil {
			b.Fatal(err)
		}
		defer allocator.Close()

		// Allocate a page
		pageID, err := allocator.AllocatePage()
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = allocator.IsAllocated(pageID)
		}
		b.StopTimer()
	})
}
