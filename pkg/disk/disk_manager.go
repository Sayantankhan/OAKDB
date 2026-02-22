package disk

import (
	"fmt"
	"oakdb/internal/config"
	"oakdb/pkg/common"
	"oakdb/pkg/disk/allocator"
	"oakdb/pkg/page"
	"os"
	"path/filepath"
	"sync"
)

type DiskManager struct {
	mu sync.RWMutex

	// Base directory for all database files
	dataDir string

	// Open file handles (fileID -> file handle)
	files map[common.FileID]*os.File

	// Page allocators per file (fileID -> allocator)
	allocators map[common.FileID]allocator.PageAllocator

	isOpen bool
}

// NewDiskManager creates a new disk manager instance.
func NewDiskManager() *DiskManager {
	return &DiskManager{
		files:      make(map[common.FileID]*os.File),
		allocators: make(map[common.FileID]allocator.PageAllocator),
		isOpen:     false,
	}
}

func (dm *DiskManager) getAllocatorFilePath(fileID common.FileID) string {
	fileName := fmt.Sprintf("%d.alloc", fileID)
	return filepath.Join(dm.dataDir, fileName)
}

// Create initializes a new database in the specified directory.
func (dm *DiskManager) Create(dataDir string) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	// Create directory if it doesn't exist
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return common.ErrDiskCreateFailed.WithError(err)
	}

	dm.dataDir = dataDir
	dm.isOpen = true

	return nil
}

// Open opens an existing database from the specified directory.
func (dm *DiskManager) Open(dataDir string) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	// Check if directory exists
	if _, err := os.Stat(dataDir); os.IsNotExist(err) {
		return common.ErrDiskFileNotFound.WithError(err)
	}

	dm.dataDir = dataDir
	dm.isOpen = true

	return nil
}

// Close closes all open files and cleans up resources.
func (dm *DiskManager) Close() error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	if !dm.isOpen {
		return nil
	}

	// Close all allocators first
	var lastErr error
	for fileID, alloc := range dm.allocators {
		if hybridAlloc, ok := alloc.(*allocator.HybridPageAllocator); ok {
			if err := hybridAlloc.Close(); err != nil {
				lastErr = common.ErrDiskCloseFailed.WithError(err).WithContext("file_id", fileID)
			}
		}
	}

	// close all open files
	for fileId, file := range dm.files {
		if err := file.Close(); err != nil {
			lastErr = common.ErrDiskCloseFailed.WithError(err).WithContext("file_id", fileId)
		}
	}

	// Clear maps
	dm.files = make(map[common.FileID]*os.File)
	dm.allocators = make(map[common.FileID]allocator.PageAllocator)

	dm.isOpen = false

	return lastErr
}

// CreateFile creates a new data file with the given file ID.
func (dm *DiskManager) CreateFile(fileId common.FileID) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	if !dm.isOpen {
		return common.ErrDiskNotOpen
	}

	// Check if file already exists
	if _, exists := dm.files[fileId]; exists {
		return common.ErrDiskFileExists.WithContext("file_id", fileId)
	}

	filePath := dm.getFilePath(fileId)

	// Create file
	file, err := os.OpenFile(filePath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return common.ErrDiskCreateFailed.WithError(err).WithContext("file_id", fileId)
	}

	// Store file handle
	dm.files[fileId] = file

	// Create allocator for this file
	allocatorFilePath := dm.getAllocatorFilePath(fileId)
	hybridAllocator, err := allocator.NewHybridPageAllocator(allocatorFilePath)
	if err != nil {
		file.Close()
		return common.ErrDiskCreateFailed.WithError(err).WithContext("file_id", fileId)
	}
	dm.allocators[fileId] = hybridAllocator

	return nil
}

// OpenFile opens an existing data file with the given file ID.
func (dm *DiskManager) OpenFile(fileId common.FileID) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	if !dm.isOpen {
		return common.ErrDiskNotOpen
	}

	// Check if file is already open
	if _, exists := dm.files[fileId]; exists {
		return nil // already open, no error
	}

	filePath := dm.getFilePath(fileId)

	// Open file
	file, err := os.OpenFile(filePath, os.O_RDWR, 0644)
	if err != nil {
		if os.IsNotExist(err) {
			return common.ErrDiskFileNotFound.WithError(err).WithContext("file_id", fileId)
		} else {
			return common.ErrDiskOpenFailed.WithError(err).WithContext("file_id", fileId)
		}
	}

	// Store file handle
	dm.files[fileId] = file

	allocatorFilePath := dm.getAllocatorFilePath(fileId)
	hybridAllocator, err := allocator.OpenHybridPageAllocator(allocatorFilePath)
	if err != nil {
		file.Close()
		return common.ErrDiskOpenFailed.WithError(err).WithContext("file_id", fileId)
	}
	dm.allocators[fileId] = hybridAllocator
	return nil
}

// CloseFile closes a specific data file.
func (dm *DiskManager) CloseFile(fileID common.FileID) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	if !dm.isOpen {
		return common.ErrDiskNotOpen
	}

	file, exists := dm.files[fileID]
	if !exists {
		return common.ErrDiskFileNotFound.WithContext("file_id", fileID)
	}

	// TODO: Save allocator state to file header before closing

	// Close file
	// Close allocator (saves state automatically)
	if alloc, exists := dm.allocators[fileID]; exists {
		if hybridAlloc, ok := alloc.(*allocator.HybridPageAllocator); ok {
			if err := hybridAlloc.Close(); err != nil {
				return common.ErrDiskCloseFailed.WithError(err).WithContext("file_id", fileID)
			}
		}
	}

	// Close file
	if err := file.Close(); err != nil {
		return common.ErrDiskCloseFailed.WithError(err).WithContext("file_id", fileID)
	}
	// Remove from maps
	delete(dm.files, fileID)
	delete(dm.allocators, fileID)

	return nil
}

// RemoveFile closes and deletes a specific data file.
func (dm *DiskManager) RemoveFile(fileID common.FileID) error {
	if err := dm.CloseFile(fileID); err != nil && !os.IsNotExist(err) {
		return err
	}

	dm.mu.Lock()
	defer dm.mu.Unlock()

	filePath := dm.getFilePath(fileID)

	// Delete file
	if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
		return common.ErrDiskWriteFailed.WithError(err).WithContext("file_id", fileID)
	}

	return nil
}

// ReadPage reads a page from the specified file.
func (dm *DiskManager) ReadPage(fileID common.FileID, pageID common.PageID) (page.Page, error) {
	dm.mu.RLock()
	file, exists := dm.files[fileID]
	dm.mu.RUnlock()

	if !exists {
		return nil, common.ErrDiskFileNotFound.WithContext("file_id", fileID)
	}

	// Calculate byte offset
	offset := int64(pageID) * int64(config.PageSize)

	// Read page data
	data := make([]byte, config.PageSize)
	dm.mu.RLock()
	n, err := file.ReadAt(data, offset)
	dm.mu.RUnlock()

	if err != nil {
		return nil, common.ErrDiskReadFailed.WithError(err).
			WithContext("file_id", fileID).
			WithContext("page_id", pageID)
	}

	if n != config.PageSize {
		return nil, common.ErrDiskPageSizeMismatch.
			WithContext("expected", config.PageSize).
			WithContext("got", n)
	}

	// Unmarshal based on page type
	// For now, 'll create a SlottedPage and unmarshal
	// TODO: Determine page type from data and create appropriate page type
	pg := &page.SlottedPage{}
	if err := pg.Unmarshal(data); err != nil {
		return nil, err
	}

	return pg, nil
}

// WritePage writes a page to the specified file.
func (dm *DiskManager) WritePage(fileID common.FileID, pageID common.PageID, pg page.Page) error {
	dm.mu.RLock()
	file, exists := dm.files[fileID]
	dm.mu.RUnlock()

	if !exists {
		return common.ErrDiskFileNotFound.WithContext("file_id", fileID)
	}

	// Marshal page
	data, err := pg.Marshal()
	if err != nil {
		return err
	}

	if len(data) != config.PageSize {
		return common.ErrDiskPageSizeMismatch.
			WithContext("expected", config.PageSize).
			WithContext("got", len(data))
	}

	// Calculate offset
	offset := int64(pageID) * int64(config.PageSize)

	// Write page data
	dm.mu.RLock()
	n, err := file.WriteAt(data, offset)
	dm.mu.RUnlock()

	if err != nil {
		return common.ErrDiskWriteFailed.WithError(err).
			WithContext("file_id", fileID).
			WithContext("page_id", pageID)
	}

	if n != config.PageSize {
		return common.ErrDiskPageSizeMismatch.
			WithContext("expected", config.PageSize).
			WithContext("got", n)
	}

	return nil
}

// AllocatePage allocates a new page in the specified file.
func (dm *DiskManager) AllocatePage(fileID common.FileID) (common.PageID, error) {
	dm.mu.RLock()
	alloc, exists := dm.allocators[fileID]
	dm.mu.RUnlock()

	if !exists {
		return common.InvalidPageID, common.ErrDiskFileNotFound.WithContext("file_id", fileID)
	}

	pageID, err := alloc.AllocatePage()
	if err != nil {
		return common.InvalidPageID, err
	}

	return pageID, nil
}

// FreePage frees a page in the specified file.
func (dm *DiskManager) FreePage(fileID common.FileID, pageID common.PageID) error {
	dm.mu.RLock()
	alloc, exists := dm.allocators[fileID]
	dm.mu.RUnlock()

	if !exists {
		return common.ErrDiskFileNotFound.WithContext("file_id", fileID)
	}

	return alloc.FreePage(pageID)
}

// Sync syncs all open files to disk.
func (dm *DiskManager) Sync() error {
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	var lastErr error
	for fileID, file := range dm.files {
		if err := file.Sync(); err != nil {
			lastErr = common.ErrDiskSyncFailed.WithError(err).WithContext("file_id", fileID)
		}
	}

	return lastErr
}

// SyncFile syncs a specific file to disk.
func (dm *DiskManager) SyncFile(fileID common.FileID) error {
	dm.mu.RLock()
	file, exists := dm.files[fileID]
	dm.mu.RUnlock()

	if !exists {
		return common.ErrDiskFileNotFound.WithContext("file_id", fileID)
	}

	if err := file.Sync(); err != nil {
		return common.ErrDiskSyncFailed.WithError(err).WithContext("file_id", fileID)
	}

	return nil
}

// GetNumPages returns the number of pages in the specified file.
func (dm *DiskManager) GetNumPages(fileID common.FileID) (uint32, error) {
	dm.mu.RLock()
	alloc, exists := dm.allocators[fileID]
	dm.mu.RUnlock()

	if !exists {
		return 0, common.ErrDiskFileNotFound.WithContext("file_id", fileID)
	}

	return alloc.GetNumPages(), nil
}

// getFilePath returns the file path for a given file ID.
func (dm *DiskManager) getFilePath(fileID common.FileID) string {
	fileName := fmt.Sprintf("%d%s", fileID, config.FileExtension)
	return filepath.Join(dm.dataDir, fileName)
}
