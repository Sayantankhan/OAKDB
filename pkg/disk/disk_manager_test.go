package disk

import (
	"oakdb/pkg/common"
	"oakdb/pkg/page"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Helper function to create a temporary test directory
func createTestDir(t *testing.T) string {
	dir, err := os.MkdirTemp("", "oakdb_test_*")
	require.NoError(t, err)
	return dir
}

// Helper function to clean up test directory
func cleanupTestDir(t *testing.T, dir string) {
	err := os.RemoveAll(dir)
	require.NoError(t, err)
}

// TestNewDiskManager tests creating a new disk manager.
func TestNewDiskManager(t *testing.T) {
	dm := NewDiskManager()
	assert.NotNil(t, dm)
	assert.NotNil(t, dm.files)
	assert.NotNil(t, dm.allocators)
	assert.False(t, dm.isOpen)
}

// TestCreateDatabase tests creating a new database.
func TestCreateDatabase(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	assert.True(t, dm.isOpen)
	assert.Equal(t, dir, dm.dataDir)

	// Verify directory exists
	_, err = os.Stat(dir)
	assert.NoError(t, err)

	// Close database
	err = dm.Close()
	require.NoError(t, err)
	assert.False(t, dm.isOpen)
}

// TestOpenDatabase tests opening an existing database.
func TestOpenDatabase(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()

	// Create database first
	err := dm.Create(dir)
	require.NoError(t, err)
	err = dm.Close()
	require.NoError(t, err)

	// Open existing database
	dm2 := NewDiskManager()
	err = dm2.Open(dir)
	require.NoError(t, err)
	assert.True(t, dm2.isOpen)
	assert.Equal(t, dir, dm2.dataDir)

	err = dm2.Close()
	require.NoError(t, err)
}

// TestOpenNonExistentDatabase tests opening a non-existent database.
func TestOpenNonExistentDatabase(t *testing.T) {
	dm := NewDiskManager()
	err := dm.Open("/non/existent/path")
	assert.Error(t, err)
	assert.False(t, dm.isOpen)
}

// TestCreateFile tests creating a new data file.
func TestCreateFile(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	// Create a file
	fileID := common.FileID(100)
	err = dm.CreateFile(fileID)
	require.NoError(t, err)

	// Verify file exists
	filePath := filepath.Join(dir, "100.dat")
	_, err = os.Stat(filePath)
	assert.NoError(t, err)

	// Verify file handle is stored
	dm.mu.RLock()
	_, exists := dm.files[fileID]
	dm.mu.RUnlock()
	assert.True(t, exists)

	// Verify allocator is created
	dm.mu.RLock()
	_, exists = dm.allocators[fileID]
	dm.mu.RUnlock()
	assert.True(t, exists)
}

// TestCreateFileAlreadyExists tests creating a file that already exists.
func TestCreateFileAlreadyExists(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	fileID := common.FileID(100)

	// Create file first time
	err = dm.CreateFile(fileID)
	require.NoError(t, err)

	// Try to create again - should fail
	err = dm.CreateFile(fileID)
	assert.Error(t, err)
}

// TestOpenFile tests opening an existing file.
func TestOpenFile(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)

	fileID := common.FileID(100)

	// Create and close file
	err = dm.CreateFile(fileID)
	require.NoError(t, err)
	err = dm.CloseFile(fileID)
	require.NoError(t, err)

	// Open the file
	err = dm.OpenFile(fileID)
	require.NoError(t, err)

	// Verify file handle exists
	dm.mu.RLock()
	_, exists := dm.files[fileID]
	dm.mu.RUnlock()
	assert.True(t, exists)

	dm.Close()
}

// TestOpenNonExistentFile tests opening a non-existent file.
func TestOpenNonExistentFile(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	err = dm.OpenFile(common.FileID(999))
	assert.Error(t, err)
}

// TestCloseFile tests closing a file.
func TestCloseFile(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	fileID := common.FileID(100)

	// Create file
	err = dm.CreateFile(fileID)
	require.NoError(t, err)

	// Close file
	err = dm.CloseFile(fileID)
	require.NoError(t, err)

	// Verify file handle is removed
	dm.mu.RLock()
	_, exists := dm.files[fileID]
	dm.mu.RUnlock()
	assert.False(t, exists)

	// Verify allocator is removed
	dm.mu.RLock()
	_, exists = dm.allocators[fileID]
	dm.mu.RUnlock()
	assert.False(t, exists)
}

// TestRemoveFile tests removing a file.
func TestRemoveFile(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	fileID := common.FileID(100)

	// Create file
	err = dm.CreateFile(fileID)
	require.NoError(t, err)

	filePath := filepath.Join(dir, "100.dat")

	// Verify file exists
	_, err = os.Stat(filePath)
	assert.NoError(t, err)

	// Remove file
	err = dm.RemoveFile(fileID)
	require.NoError(t, err)

	// Verify file is deleted
	_, err = os.Stat(filePath)
	assert.True(t, os.IsNotExist(err))

	// Verify file handle is removed
	dm.mu.RLock()
	_, exists := dm.files[fileID]
	dm.mu.RUnlock()
	assert.False(t, exists)
}

// TestWriteAndReadPage tests writing and reading a page.
func TestWriteAndReadPage(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	fileID := common.FileID(100)
	err = dm.CreateFile(fileID)
	require.NoError(t, err)

	// Create a slotted page
	pageID := common.PageID(5)
	slottedPage := page.NewSlottedPage(pageID)

	// Insert some data
	tupleData := []byte("Test tuple data for disk manager")
	slotID, err := slottedPage.InsertTuple(tupleData)
	require.NoError(t, err)

	// Write page to disk
	err = dm.WritePage(fileID, pageID, slottedPage)
	require.NoError(t, err)

	// Read page back from disk
	readPage, err := dm.ReadPage(fileID, pageID)
	require.NoError(t, err)
	assert.NotNil(t, readPage)

	// Verify page ID
	assert.Equal(t, pageID, readPage.GetPageID())

	// Verify tuple data
	slottedReadPage := readPage.(*page.SlottedPage)
	retrievedTuple, err := slottedReadPage.GetTuple(slotID)
	require.NoError(t, err)
	assert.Equal(t, tupleData, retrievedTuple)
}

// TestWriteMultiplePages tests writing multiple pages.
func TestWriteMultiplePages(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	fileID := common.FileID(100)
	err = dm.CreateFile(fileID)
	require.NoError(t, err)

	// Write 10 pages
	numPages := 1000
	pages := make(map[common.PageID][]byte)

	for i := 0; i < numPages; i++ {
		pageID := common.PageID(i)
		slottedPage := page.NewSlottedPage(pageID)

		tupleData := []byte("Tuple data for page " + string(rune('0'+i)))
		_, err := slottedPage.InsertTuple(tupleData)
		require.NoError(t, err)

		pages[pageID] = tupleData

		err = dm.WritePage(fileID, pageID, slottedPage)
		require.NoError(t, err)
	}

	// Read all pages back and verify
	for i := 0; i < numPages; i++ {
		pageID := common.PageID(i)
		readPage, err := dm.ReadPage(fileID, pageID)
		require.NoError(t, err)

		assert.Equal(t, pageID, readPage.GetPageID())
	}
}

// TestAllocatePage tests page allocation.
func TestAllocatePage(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	fileID := common.FileID(100)
	err = dm.CreateFile(fileID)
	require.NoError(t, err)

	// Allocate pages
	allocatedPages := make(map[common.PageID]bool)
	for i := 0; i < 10; i++ {
		pageID, err := dm.AllocatePage(fileID)
		require.NoError(t, err)
		assert.False(t, allocatedPages[pageID], "Page %d allocated twice", pageID)
		allocatedPages[pageID] = true
	}

	assert.Equal(t, 10, len(allocatedPages))
}

// TestFreePage tests freeing a page.
func TestFreePage(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	fileID := common.FileID(100)
	err = dm.CreateFile(fileID)
	require.NoError(t, err)

	// Allocate a page
	pageID, err := dm.AllocatePage(fileID)
	require.NoError(t, err)

	// Get num pages before freeing
	numPagesBefore, err := dm.GetNumPages(fileID)
	require.NoError(t, err)

	// Free the page
	err = dm.FreePage(fileID, pageID)
	require.NoError(t, err)

	// Allocate again - should reuse freed page
	newPageID, err := dm.AllocatePage(fileID)
	require.NoError(t, err)
	assert.Equal(t, pageID, newPageID, "Should reuse freed page")

	// Num pages should be same
	numPagesAfter, err := dm.GetNumPages(fileID)
	require.NoError(t, err)
	assert.Equal(t, numPagesBefore, numPagesAfter)
}

// TestSync tests syncing all files.
func TestSync(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	fileID := common.FileID(100)
	err = dm.CreateFile(fileID)
	require.NoError(t, err)

	// Write a page
	pageID := common.PageID(1)
	slottedPage := page.NewSlottedPage(pageID)
	err = dm.WritePage(fileID, pageID, slottedPage)
	require.NoError(t, err)

	// Sync - should not error
	err = dm.Sync()
	assert.NoError(t, err)
}

// TestSyncFile tests syncing a specific file.
func TestSyncFile(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	fileID := common.FileID(100)
	err = dm.CreateFile(fileID)
	require.NoError(t, err)

	// Write a page
	pageID := common.PageID(1)
	slottedPage := page.NewSlottedPage(pageID)
	err = dm.WritePage(fileID, pageID, slottedPage)
	require.NoError(t, err)

	// Sync specific file - should not error
	err = dm.SyncFile(fileID)
	assert.NoError(t, err)
}

// TestGetNumPages tests getting number of pages.
func TestGetNumPages(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	fileID := common.FileID(100)
	err = dm.CreateFile(fileID)
	require.NoError(t, err)

	numPages, err := dm.GetNumPages(fileID)
	require.NoError(t, err)
	assert.Greater(t, numPages, uint32(0))
}

// TestMultipleFiles tests working with multiple files.
func TestMultipleFiles(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	// Create 3 files
	file1 := common.FileID(100)
	file2 := common.FileID(101)
	file3 := common.FileID(102)

	err = dm.CreateFile(file1)
	require.NoError(t, err)
	err = dm.CreateFile(file2)
	require.NoError(t, err)
	err = dm.CreateFile(file3)
	require.NoError(t, err)

	// Write pages to different files
	pageID := common.PageID(1)

	page1 := page.NewSlottedPage(pageID)
	page1.InsertTuple([]byte("Data in file 1"))
	err = dm.WritePage(file1, pageID, page1)
	require.NoError(t, err)

	page2 := page.NewSlottedPage(pageID)
	page2.InsertTuple([]byte("Data in file 2"))
	err = dm.WritePage(file2, pageID, page2)
	require.NoError(t, err)

	page3 := page.NewSlottedPage(pageID)
	page3.InsertTuple([]byte("Data in file 3"))
	err = dm.WritePage(file3, pageID, page3)
	require.NoError(t, err)

	// Read back and verify each file has different data
	readPage1, err := dm.ReadPage(file1, pageID)
	require.NoError(t, err)
	tuple1, _ := readPage1.(*page.SlottedPage).GetTuple(common.SlotID(0))

	readPage2, err := dm.ReadPage(file2, pageID)
	require.NoError(t, err)
	tuple2, _ := readPage2.(*page.SlottedPage).GetTuple(common.SlotID(0))

	readPage3, err := dm.ReadPage(file3, pageID)
	require.NoError(t, err)
	tuple3, _ := readPage3.(*page.SlottedPage).GetTuple(common.SlotID(0))

	assert.NotEqual(t, tuple1, tuple2)
	assert.NotEqual(t, tuple2, tuple3)
	assert.NotEqual(t, tuple1, tuple3)
}

// TestConcurrentFileAccess tests concurrent access to files.
func TestConcurrentFileAccess(t *testing.T) {
	dir := createTestDir(t)
	defer cleanupTestDir(t, dir)

	dm := NewDiskManager()
	err := dm.Create(dir)
	require.NoError(t, err)
	defer dm.Close()

	fileID := common.FileID(100)
	err = dm.CreateFile(fileID)
	require.NoError(t, err)

	// Write pages concurrently
	numGoroutines := 10
	done := make(chan bool, numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func(pageNum int) {
			pageID := common.PageID(pageNum)
			pg := page.NewSlottedPage(pageID)
			err := dm.WritePage(fileID, pageID, pg)
			assert.NoError(t, err)
			done <- true
		}(i)
	}

	// Wait for all goroutines
	for i := 0; i < numGoroutines; i++ {
		<-done
	}

	// Verify all pages written
	for i := 0; i < numGoroutines; i++ {
		pageID := common.PageID(i)
		pg, err := dm.ReadPage(fileID, pageID)
		assert.NoError(t, err)
		assert.Equal(t, pageID, pg.GetPageID())
	}
}

// BenchmarkWritePage benchmarks page writing.
func BenchmarkWritePage(b *testing.B) {
	dir, _ := os.MkdirTemp("", "oakdb_bench_*")
	defer os.RemoveAll(dir)

	dm := NewDiskManager()
	dm.Create(dir)
	defer dm.Close()

	fileID := common.FileID(100)
	dm.CreateFile(fileID)

	pg := page.NewSlottedPage(common.PageID(1))

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dm.WritePage(fileID, common.PageID(i%1000), pg)
	}
}

// BenchmarkReadPage benchmarks page reading.
func BenchmarkReadPage(b *testing.B) {
	dir, _ := os.MkdirTemp("", "oakdb_bench_*")
	defer os.RemoveAll(dir)

	dm := NewDiskManager()
	dm.Create(dir)
	defer dm.Close()

	fileID := common.FileID(100)
	dm.CreateFile(fileID)

	// Pre-write pages
	for i := 0; i < 1000; i++ {
		pg := page.NewSlottedPage(common.PageID(i))
		dm.WritePage(fileID, common.PageID(i), pg)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dm.ReadPage(fileID, common.PageID(i%1000))
	}
}
