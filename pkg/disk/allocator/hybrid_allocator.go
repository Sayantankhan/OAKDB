package allocator

import (
	"encoding/binary"
	"fmt"
	"oakdb/pkg/common"
	"oakdb/pkg/disk/allocator/bitmap"
	"oakdb/pkg/disk/allocator/btree"
	"os"
	"sync"
)

const (
	// Logical page boundaries (which allocator manages which pages)
	// BootstrapPages is the number of pages managed by bitmap allocator before switching to B-tree allocator.
	BootstrapPages = 1024
	// BootstrapStartPage is the first page in bootstrap region
	BootstrapStartPage = common.PageID(0)
	// BootstrapEndPage is the last page in bootstrap region (inclusive)
	BootstrapEndPage = common.PageID(1023)
	// ExtentStartPage is the first page managed by B-Tree extent allocator
	ExtentStartPage = common.PageID(1024)

	// Physical file layout for allocator's internal file
	MetaPageOffset   = 0
	MetaPageSize     = 8192
	BTreeNodesOffset = MetaPageSize

	// Meta page layout
	MetaVersionOffset      = 0 // uint32
	MetaBitmapStateOffset  = 4 // Variable length (starts at offset 4)
	MetaBitmapStateMaxSize = 2048
	MetaBTreeRootOffset    = MetaBitmapStateOffset + MetaBitmapStateMaxSize // uint32
	MetaNextExtentIDOffset = MetaBTreeRootOffset + 4                        // uint32
	MetaNextNodeIDOffset   = MetaNextExtentIDOffset + 4                     // uint32
)

// HybridPageAllocator combines bitmap and B-Tree extent allocators.
// Pages 0-1023: Managed by simple BitmapAllocator (for system/metadata)
// Pages 1024+:  Managed by BTreeExtentAllocator (for user data)
type HybridPageAllocator struct {
	mu sync.RWMutex

	// Bootstrap allocator for pages 0-1023
	bootstrapAllocator *bitmap.BitmapAllocator

	// B-Tree extent allocator for pages 1024+
	extentAllocator *btree.BTreeExtentAllocator

	// Single file for everything
	file     *os.File
	filePath string
}

// GetNumAllocatedPages returns the total number of allocated pages.
func (ha *HybridPageAllocator) GetNumAllocatedPages() uint32 {
	ha.mu.RLock()
	defer ha.mu.RUnlock()

	// Get allocated pages from bootstrap allocator
	bootstrapAllocated := ha.bootstrapAllocator.GetNumAllocatedPages()

	// For extent allocator, we can't efficiently count without scanning
	// For now, return approximate based on total pages managed
	// TODO: Implement proper counting by scanning extents
	extentTotal := ha.extentAllocator.GetNumPages()

	return bootstrapAllocated + extentTotal
}

// GetNumFreePages returns the total number of free pages.
func (ha *HybridPageAllocator) GetNumFreePages() uint32 {
	ha.mu.RLock()
	defer ha.mu.RUnlock()

	// Get free pages from bootstrap allocator
	bootstrapFree := ha.bootstrapAllocator.GetNumFreePages()

	// For extent allocator, we can't efficiently count without scanning
	// For now, return 0 as we don't track this
	// TODO: Implement proper counting by scanning extents
	// extentFree := 0

	return bootstrapFree
}

// NewHybridPageAllocator creates a new hybrid page allocator.
func NewHybridPageAllocator(filePath string) (*HybridPageAllocator, error) {
	// Create bootstrap bitmap allocator (pages 0-1023)
	bootstrapAllocator := bitmap.NewBitmapAllocator(BootstrapPages)

	// Create B-Tree extent allocator (pages 1024+)
	extentAllocator, _ := btree.NewBTreeExtentAllocator()

	// Open/create allocator file
	file, err := os.OpenFile(filePath, os.O_RDWR|os.O_CREATE, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open allocator file: %w", err)
	}

	ha := &HybridPageAllocator{
		bootstrapAllocator: bootstrapAllocator,
		extentAllocator:    extentAllocator,
		file:               file,
		filePath:           filePath,
	}

	// Write initial meta page
	if err := ha.writeMeta(); err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to write initial meta page: %w", err)
	}

	// Write initial root node
	// rootNode := btree.NewInternalNode(1, false)
	// if err := ha.writeNode(1, rootNode.Serialize()); err != nil {
	// 	file.Close()
	// 	return nil, fmt.Errorf("failed to write root node: %w", err)
	// }

	// Sync to ensure meta page is on disk
	if err := file.Sync(); err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to sync allocator file: %w", err)
	}

	return ha, nil
}

// OpenHybridPageAllocator opens an existing hybrid allocator.
func OpenHybridPageAllocator(filePath string) (*HybridPageAllocator, error) {

	file, err := os.OpenFile(filePath, os.O_RDWR, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open allocator file: %w", err)
	}

	ha := &HybridPageAllocator{
		file:     file,
		filePath: filePath,
	}

	// Read meta page to restore state
	if err := ha.readMeta(); err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to read meta page: %w", err)
	}

	return ha, nil
}

// Close closes the hybrid allocator.
func (ha *HybridPageAllocator) Close() error {
	ha.mu.Lock()
	defer ha.mu.Unlock()

	// Write final meta page
	if err := ha.writeMeta(); err != nil {
		return fmt.Errorf("failed to write meta page: %w", err)
	}

	// Sync and close file
	if ha.file != nil {
		if err := ha.file.Sync(); err != nil {
			return fmt.Errorf("failed to sync allocator file: %w", err)
		}
		if err := ha.file.Close(); err != nil {
			return fmt.Errorf("failed to close allocator file: %w", err)
		}
		ha.file = nil
	}

	return nil
}

// AllocatePage allocates a new page.
// Tries bootstrap allocator first (for system pages), then extent allocator.
func (ha *HybridPageAllocator) AllocatePage() (common.PageID, error) {
	ha.mu.Lock()
	defer ha.mu.Unlock()

	// Try bootstrap allocator first (pages 0-1023)
	pageID, err := ha.bootstrapAllocator.AllocatePage()
	if err == nil {
		return pageID, nil
	}

	// If bootstrap exhausted, use extent allocator
	if err == common.ErrAllocatorNoFreePages {
		return ha.extentAllocator.AllocatePage(ha.readNode, ha.writeNode)
	}

	return common.InvalidPageID, err
}

// AllocateBootstrapPage explicitly allocates from bootstrap region.
// Used for system pages that must be in pages 0-1023.
func (ha *HybridPageAllocator) AllocateBootstrapPage() (common.PageID, error) {
	ha.mu.Lock()
	defer ha.mu.Unlock()

	return ha.bootstrapAllocator.AllocatePage()
}

// AllocateExtentPage explicitly allocates from extent region.
// Used for user data that should be in pages 1024+.
func (ha *HybridPageAllocator) AllocateExtentPage() (common.PageID, error) {
	ha.mu.Lock()
	defer ha.mu.Unlock()

	return ha.extentAllocator.AllocatePage(ha.readNode, ha.writeNode)
}

// FreePage frees a page in the appropriate allocator.
func (ha *HybridPageAllocator) FreePage(pageID common.PageID) error {
	ha.mu.Lock()
	defer ha.mu.Unlock()

	// Determine which allocator manages this page
	if pageID <= BootstrapEndPage {
		// Bootstrap region
		return ha.bootstrapAllocator.FreePage(pageID)
	}

	// Extent region
	return ha.extentAllocator.FreePage(pageID, ha.readNode, ha.writeNode)
}

// IsAllocated checks if a page is allocated.
func (ha *HybridPageAllocator) IsAllocated(pageID common.PageID) bool {
	ha.mu.RLock()
	defer ha.mu.RUnlock()

	// Determine which allocator manages this page
	if pageID <= BootstrapEndPage {
		return ha.bootstrapAllocator.IsAllocated(pageID)
	}

	return ha.extentAllocator.IsAllocated(pageID, ha.readNode)
}

// GetNumPages returns the total number of pages managed.
func (ha *HybridPageAllocator) GetNumPages() uint32 {
	ha.mu.RLock()
	defer ha.mu.RUnlock()

	bootstrapPages := ha.bootstrapAllocator.GetNumPages()
	extentPages := ha.extentAllocator.GetNumPages()

	return bootstrapPages + extentPages
}

// Grow expands the allocator to manage more pages.
func (ha *HybridPageAllocator) Grow(newSize uint32) error {
	ha.mu.Lock()
	defer ha.mu.Unlock()

	// Bootstrap allocator has fixed size (1024 pages)
	// Extent allocator grows automatically
	return nil
}

// Reset resets the allocator to empty state.
func (ha *HybridPageAllocator) Reset() {
	ha.mu.Lock()
	defer ha.mu.Unlock()

	ha.bootstrapAllocator.Reset()
	ha.extentAllocator.Reset()

	// Write reset state to meta page
	ha.writeMeta()
}

// Sync forces a sync of the allocator file to disk.
func (ha *HybridPageAllocator) Sync() error {
	ha.mu.Lock()
	defer ha.mu.Unlock()

	// Write current state to meta page
	if err := ha.writeMeta(); err != nil {
		return err
	}

	if ha.file != nil {
		return ha.file.Sync()
	}

	return nil
}

// readNode implements NodeReader callback for B-Tree extent allocator.
// Reads raw bytes from the allocator file at the calculated offset.
func (ha *HybridPageAllocator) readNode(nodeID btree.TreeNodeID) ([]byte, error) {
	offset := ha.nodeOffset(nodeID)
	data := make([]byte, btree.NodeSize)

	n, err := ha.file.ReadAt(data, offset)
	if err != nil && err.Error() != "EOF" {
		return nil, fmt.Errorf("failed to read node %d: %w", nodeID, err)
	}
	if n != btree.NodeSize && n != 0 {
		return nil, fmt.Errorf("incomplete read for node %d: read %d bytes", nodeID, n)
	}

	return data, nil
}

// writeNode implements NodeWriter callback for B-Tree extent allocator.
// Writes raw bytes to the allocator file at the calculated offset.
func (ha *HybridPageAllocator) writeNode(nodeID btree.TreeNodeID, data []byte) error {
	if len(data) != btree.NodeSize {
		return fmt.Errorf("invalid data size: expected %d, got %d", btree.NodeSize, len(data))
	}

	offset := ha.nodeOffset(nodeID)
	n, err := ha.file.WriteAt(data, offset)
	if err != nil {
		return fmt.Errorf("failed to write node %d: %w", nodeID, err)
	}
	if n != btree.NodeSize {
		return fmt.Errorf("incomplete write for node %d: wrote %d bytes", nodeID, n)
	}

	return nil
}

// nodeOffset calculates the file offset for a B-Tree node.
func (ha *HybridPageAllocator) nodeOffset(nodeID btree.TreeNodeID) int64 {
	return BTreeNodesOffset + int64(nodeID-1)*btree.NodeSize
}

// writeMeta writes the meta page to disk.
func (ha *HybridPageAllocator) writeMeta() error {
	metaPage := make([]byte, MetaPageSize)

	// Write version
	binary.LittleEndian.PutUint32(metaPage[MetaVersionOffset:], 1)

	// Write bitmap state
	bitmapState := ha.bootstrapAllocator.Serialize()
	if len(bitmapState) > MetaBitmapStateMaxSize {
		return fmt.Errorf("bitmap state too large: %d bytes", len(bitmapState))
	}
	copy(metaPage[MetaBitmapStateOffset:], bitmapState)

	// Write B-Tree metadata
	rootNodeID, nextExtentID, nextNodeID := ha.extentAllocator.GetMetadata()
	binary.LittleEndian.PutUint32(metaPage[MetaBTreeRootOffset:], uint32(rootNodeID))
	binary.LittleEndian.PutUint32(metaPage[MetaNextExtentIDOffset:], nextExtentID)
	binary.LittleEndian.PutUint32(metaPage[MetaNextNodeIDOffset:], uint32(nextNodeID))

	// Write to file
	n, err := ha.file.WriteAt(metaPage, MetaPageOffset)
	if err != nil {
		return fmt.Errorf("failed to write meta page: %w", err)
	}
	if n != MetaPageSize {
		return fmt.Errorf("incomplete meta page write: wrote %d bytes", n)
	}

	return nil
}

// readMeta reads the meta page from disk and restores allocator state.
func (ha *HybridPageAllocator) readMeta() error {
	metaPage := make([]byte, MetaPageSize)

	n, err := ha.file.ReadAt(metaPage, MetaPageOffset)
	if err != nil {
		return fmt.Errorf("failed to read meta page: %w", err)
	}
	if n != MetaPageSize {
		return fmt.Errorf("incomplete meta page read: read %d bytes", n)
	}

	// Read version (for future compatibility)
	version := binary.LittleEndian.Uint32(metaPage[MetaVersionOffset:])
	if version != 1 {
		return fmt.Errorf("unsupported meta page version: %d", version)
	}

	// Restore bitmap state
	bitmapState := metaPage[MetaBitmapStateOffset : MetaBitmapStateOffset+MetaBitmapStateMaxSize]
	ha.bootstrapAllocator = bitmap.NewBitmapAllocator(BootstrapPages)
	if err := ha.bootstrapAllocator.Restore(bitmapState); err != nil {
		return fmt.Errorf("failed to restore bitmap state: %w", err)
	}

	// Restore B-Tree metadata
	rootNodeID := btree.TreeNodeID(binary.LittleEndian.Uint32(metaPage[MetaBTreeRootOffset:]))
	nextExtentID := binary.LittleEndian.Uint32(metaPage[MetaNextExtentIDOffset:])
	nextNodeID := btree.TreeNodeID(binary.LittleEndian.Uint32(metaPage[MetaNextNodeIDOffset:]))

	ha.extentAllocator, _ = btree.OpenBTreeExtentAllocator(rootNodeID, nextExtentID, nextNodeID)

	return nil
}
