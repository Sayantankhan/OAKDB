package btree

import (
	"fmt"
	"oakdb/pkg/common"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//==============================================================================
// Mock File-Based Storage for Testing
//==============================================================================

// mockFileBasedTestStorageNode provides file-based storage for B-Tree nodes (for testing).
// This simulates real file I/O without depending on the actual file management layer.
type mockFileBasedTestStorageNode struct {
	file *os.File
	mu   sync.RWMutex
}

// newMockFileBasedTestStorageNode creates a new file-based test storage.
func newMockFileBasedTestStorageNode(filePath string) (*mockFileBasedTestStorageNode, error) {
	file, err := os.OpenFile(filePath, os.O_RDWR|os.O_CREATE, 0644)
	if err != nil {
		return nil, err
	}

	return &mockFileBasedTestStorageNode{
		file: file,
	}, nil
}

// close closes the storage file.
func (m *mockFileBasedTestStorageNode) close() error {
	return m.file.Close()
}

// reader implements NodeReader - reads bytes from file at offset.
func (m *mockFileBasedTestStorageNode) reader(nodeID TreeNodeID) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	offset := int64(nodeID-1) * NodeSize
	data := make([]byte, NodeSize)

	n, err := m.file.ReadAt(data, offset)
	if err != nil && err.Error() != "EOF" {
		return nil, fmt.Errorf("failed to read node %d: %w", nodeID, err)
	}
	if n != NodeSize && n != 0 {
		return nil, fmt.Errorf("incomplete read for node %d: read %d bytes", nodeID, n)
	}

	return data, nil
}

// writer implements NodeWriter - writes bytes to file at offset.
func (m *mockFileBasedTestStorageNode) writer(nodeID TreeNodeID, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(data) != NodeSize {
		return fmt.Errorf("invalid data size: expected %d, got %d", NodeSize, len(data))
	}

	offset := int64(nodeID-1) * NodeSize
	n, err := m.file.WriteAt(data, offset)
	if err != nil {
		return fmt.Errorf("failed to write node %d: %w", nodeID, err)
	}
	if n != NodeSize {
		return fmt.Errorf("incomplete write for node %d: wrote %d bytes", nodeID, n)
	}

	return nil
}

// idAllocator is a placeholder - BTreeExtentAllocator manages node IDs internally.
func (m *mockFileBasedTestStorageNode) idAllocator() (TreeNodeID, error) {
	// Not used - BTreeExtentAllocator manages nextNodeID internally
	return 0, nil
}

//==============================================================================
// Basic Functionality Tests
//==============================================================================

// TestNewBTreeExtentAllocator tests creating a new allocator.
func TestNewBTreeExtentAllocator(t *testing.T) {
	allocator, _ := NewBTreeExtentAllocator()
	require.NotNil(t, allocator)

	assert.NotNil(t, allocator.btree)
	assert.Equal(t, FirstExtentID, allocator.nextExtentID)
	assert.Equal(t, TreeNodeID(1), allocator.nextNodeID)
	assert.NotNil(t, allocator.nodeCache)
}

// TestAllocateSinglePage tests allocating a single page.
func TestAllocateSinglePage(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.dat")

	storage, err := newMockFileBasedTestStorageNode(filePath)
	require.NoError(t, err)
	defer storage.close()

	allocator, _ := NewBTreeExtentAllocator()

	// Allocate first page
	pageID, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)
	assert.Equal(t, FirstExtentStartPage, pageID) // Should be 1024

	// Verify page is allocated
	assert.True(t, allocator.IsAllocated(pageID, storage.reader))
}

// TestAllocateMultiplePages tests allocating multiple pages.
func TestAllocateMultiplePages(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.dat")

	storage, err := newMockFileBasedTestStorageNode(filePath)
	require.NoError(t, err)
	defer storage.close()

	allocator, _ := NewBTreeExtentAllocator()

	numPages := 100
	allocatedPages := make(map[common.PageID]bool)

	// Allocate 100 pages
	for i := 0; i < numPages; i++ {
		pageID, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, pageID, FirstExtentStartPage)

		// Ensure no duplicate allocations
		assert.False(t, allocatedPages[pageID], "Page %d allocated twice", pageID)
		allocatedPages[pageID] = true

		// Verify allocation
		assert.True(t, allocator.IsAllocated(pageID, storage.reader))
	}

	// Verify we allocated exactly 100 unique pages
	assert.Equal(t, numPages, len(allocatedPages))
}

//==============================================================================
// Extent Management Tests
//==============================================================================

// TestAllocateFullExtent tests filling an entire extent.
func TestAllocateFullExtent(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.dat")

	storage, err := newMockFileBasedTestStorageNode(filePath)
	require.NoError(t, err)
	defer storage.close()

	allocator, _ := NewBTreeExtentAllocator()

	// Allocate 64 pages (full extent)
	for i := 0; i < PagesPerExtent; i++ {
		pageID, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
		require.NoError(t, err)
		assert.True(t, allocator.IsAllocated(pageID, storage.reader))
	}

	// Next allocation should create a new extent
	pageID, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)
	assert.Equal(t, FirstExtentStartPage+PagesPerExtent, pageID) // Should be 1088
}

// TestAllocateMultipleExtents tests allocating across multiple extents.
func TestAllocateMultipleExtents(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.dat")

	storage, err := newMockFileBasedTestStorageNode(filePath)
	require.NoError(t, err)
	defer storage.close()

	allocator, _ := NewBTreeExtentAllocator()

	// Allocate 3 full extents + 10 pages
	numPages := 3*PagesPerExtent + 10 // 192 + 10 = 202 pages

	for i := 0; i < numPages; i++ {
		pageID, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
		require.NoError(t, err)
		assert.True(t, allocator.IsAllocated(pageID, storage.reader))
	}

	// Should have created 4 extents
	assert.Equal(t, FirstExtentID+4, allocator.nextExtentID)
}

//==============================================================================
// Free Page Tests
//==============================================================================

// TestFreePage tests freeing a page.
func TestFreePage(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.dat")

	storage, err := newMockFileBasedTestStorageNode(filePath)
	require.NoError(t, err)
	defer storage.close()

	allocator, _ := NewBTreeExtentAllocator()

	// Allocate a page
	pageID, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)
	assert.True(t, allocator.IsAllocated(pageID, storage.reader))

	// Free the page
	err = allocator.FreePage(pageID, storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)
	assert.False(t, allocator.IsAllocated(pageID, storage.reader))
}

// TestFreeAndReallocate tests freeing and reallocating the same page.
func TestFreeAndReallocate(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.dat")

	storage, err := newMockFileBasedTestStorageNode(filePath)
	require.NoError(t, err)
	defer storage.close()

	allocator, _ := NewBTreeExtentAllocator()

	// Allocate pages
	page1, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)

	page2, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)

	page3, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)

	// Free middle page
	err = allocator.FreePage(page2, storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)

	// Allocate again - should reuse freed page
	page4, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)
	assert.Equal(t, page2, page4, "Should reuse freed page")

	// Verify state
	assert.True(t, allocator.IsAllocated(page1, storage.reader))
	assert.True(t, allocator.IsAllocated(page2, storage.reader))
	assert.True(t, allocator.IsAllocated(page3, storage.reader))
}

// TestFreeInvalidPage tests error handling for freeing invalid pages.
func TestFreeInvalidPage(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.dat")

	storage, err := newMockFileBasedTestStorageNode(filePath)
	require.NoError(t, err)
	defer storage.close()

	allocator, _ := NewBTreeExtentAllocator()

	// Try to free page below extent range
	err = allocator.FreePage(common.PageID(100), storage.reader, storage.writer, storage.idAllocator)
	assert.Error(t, err)

	// Try to free unallocated page
	err = allocator.FreePage(FirstExtentStartPage+10, storage.reader, storage.writer, storage.idAllocator)
	assert.Error(t, err)
}

// TestFreePageTwice tests double-free error.
func TestFreePageTwice(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.dat")

	storage, err := newMockFileBasedTestStorageNode(filePath)
	require.NoError(t, err)
	defer storage.close()

	allocator, _ := NewBTreeExtentAllocator()

	// Allocate and free
	pageID, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)

	err = allocator.FreePage(pageID, storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)

	// Try to free again - should error
	err = allocator.FreePage(pageID, storage.reader, storage.writer, storage.idAllocator)
	assert.Error(t, err)
	assert.Equal(t, common.ErrAllocatorPageAlreadyFree, err)
}

//==============================================================================
// Query and State Management Tests
//==============================================================================

// TestIsAllocated tests checking allocation status.
func TestIsAllocated(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.dat")

	storage, err := newMockFileBasedTestStorageNode(filePath)
	require.NoError(t, err)
	defer storage.close()

	allocator, _ := NewBTreeExtentAllocator()

	// Unallocated page
	assert.False(t, allocator.IsAllocated(FirstExtentStartPage, storage.reader))

	// Allocate page
	pageID, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)
	assert.True(t, allocator.IsAllocated(pageID, storage.reader))

	// Free page
	err = allocator.FreePage(pageID, storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)
	assert.False(t, allocator.IsAllocated(pageID, storage.reader))

	// Page outside extent range
	assert.False(t, allocator.IsAllocated(common.PageID(100), storage.reader))
}

// TestGetNumPages tests page counting.
func TestGetNumPages(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.dat")

	storage, err := newMockFileBasedTestStorageNode(filePath)
	require.NoError(t, err)
	defer storage.close()

	allocator, _ := NewBTreeExtentAllocator()

	// Initially no extents created
	assert.Equal(t, uint32(0), allocator.GetNumPages())

	// Allocate one page - creates first extent
	_, err = allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)
	assert.Equal(t, uint32(PagesPerExtent), allocator.GetNumPages())

	// Allocate 64 more pages - creates second extent
	for i := 0; i < PagesPerExtent; i++ {
		_, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
		require.NoError(t, err)
	}
	assert.Equal(t, uint32(2*PagesPerExtent), allocator.GetNumPages())
}

// TestReset tests resetting the allocator.
func TestReset(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.dat")

	storage, err := newMockFileBasedTestStorageNode(filePath)
	require.NoError(t, err)
	defer storage.close()

	allocator, _ := NewBTreeExtentAllocator()

	// Allocate some pages
	for i := 0; i < 10; i++ {
		_, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
		require.NoError(t, err)
	}

	// Reset
	allocator.Reset()

	// Verify reset state
	assert.Equal(t, FirstExtentID, allocator.nextExtentID)
	assert.Equal(t, TreeNodeID(2), allocator.nextNodeID)

	// Should be able to allocate again
	pageID, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)
	assert.Equal(t, FirstExtentStartPage, pageID)
}

//==============================================================================
// Persistence and Recovery Tests
//==============================================================================

// TestOpenBTreeExtentAllocator tests opening an existing allocator.
func TestOpenBTreeExtentAllocator(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.dat")

	storage, err := newMockFileBasedTestStorageNode(filePath)
	require.NoError(t, err)
	defer storage.close()

	// Create and use allocator
	allocator1, _ := NewBTreeExtentAllocator()

	var allocatedPages []common.PageID
	for i := 0; i < 100; i++ {
		pageID, err := allocator1.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
		require.NoError(t, err)
		allocatedPages = append(allocatedPages, pageID)
	}

	// Get metadata
	rootNodeID, nextExtentID, nextNodeID := allocator1.GetMetadata()

	// Open new allocator with saved metadata
	allocator2, _ := OpenBTreeExtentAllocator(rootNodeID, nextExtentID, nextNodeID)

	// Verify all previously allocated pages are still allocated
	for _, pageID := range allocatedPages {
		assert.True(t, allocator2.IsAllocated(pageID, storage.reader), "Page %d should still be allocated", pageID)
	}

	// Allocate a new page - should continue from where we left off
	newPageID, err := allocator2.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
	require.NoError(t, err)
	assert.NotContains(t, allocatedPages, newPageID, "New page should be different")
}

//==============================================================================
// Performance Benchmarks
//==============================================================================

// BenchmarkBTreeExtentAllocator benchmarks allocator operations.
func BenchmarkBTreeExtentAllocator(b *testing.B) {
	tmpDir := b.TempDir()
	filePath := filepath.Join(tmpDir, "bench_btree.dat")

	b.Run("AllocatePage", func(b *testing.B) {
		storage, err := newMockFileBasedTestStorageNode(filePath)
		if err != nil {
			b.Fatal(err)
		}
		defer storage.close()

		allocator, _ := NewBTreeExtentAllocator()

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
			if err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
	})

	b.Run("FreePage", func(b *testing.B) {
		storage, err := newMockFileBasedTestStorageNode(filePath)
		if err != nil {
			b.Fatal(err)
		}
		defer storage.close()

		allocator, _ := NewBTreeExtentAllocator()

		// Pre-allocate pages
		pages := make([]common.PageID, b.N)
		for i := 0; i < b.N; i++ {
			pages[i], err = allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
			if err != nil {
				b.Fatal(err)
			}
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			err := allocator.FreePage(pages[i], storage.reader, storage.writer, storage.idAllocator)
			if err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
	})

	b.Run("IsAllocated", func(b *testing.B) {
		storage, err := newMockFileBasedTestStorageNode(filePath)
		if err != nil {
			b.Fatal(err)
		}
		defer storage.close()

		allocator, _ := NewBTreeExtentAllocator()

		// Allocate a page
		pageID, err := allocator.AllocatePage(storage.reader, storage.writer, storage.idAllocator)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = allocator.IsAllocated(pageID, storage.reader)
		}
		b.StopTimer()
	})
}
