package btree

import (
	"fmt"
	"math/bits"
	"sync"

	"oakdb/pkg/common"
)

const (
	// PagesPerExtent is the number of pages in each extent
	PagesPerExtent = 64

	// FirstExtentID is the first extent ID
	FirstExtentID = uint32(1)

	// FirstExtentStartPage is the first page of the first extent
	// Page 0:     Meta page (database metadata)
	// Page 1-10:  System catalog pages
	// Page 11-50: B-Tree index pages for system tables
	// Page 51+:   Other metadata
	FirstExtentStartPage = common.PageID(1024)

	// NodeSize is the size of each B-Tree node in bytes
	NodeSize = 8192
)

// BTreeExtentAllocator implements PageAllocator using a B-Tree to track extents.
// Each extent manages 64 pages using a bitmap.
// This allocator does NOT handle file I/O - the caller provides callbacks for persistence.
type BTreeExtentAllocator struct {
	mu sync.RWMutex

	// B-Tree structure
	btree *BTree

	// Counters
	nextExtentID uint32     // Next extent ID to allocate
	nextNodeID   TreeNodeID // Next B-Tree node ID to allocate

	// Node cache for performance
	nodeCache map[TreeNodeID]*BTreeNode
}

// nodeReaderAdapter wraps a NodeReader with caching logic.
// This ensures only properly wrapped readers are used internally.
type nodeReaderAdapter struct {
	fetchNodeFn func(TreeNodeID) (*BTreeNode, error)
}

// nodeWriterAdapter wraps a NodeWriter with caching logic.
// This ensures only properly wrapped writers are used internally.
type nodeWriterAdapter struct {
	writeNodeFn func(*BTreeNode) error
}

// NewBTreeExtentAllocator creates a new B-Tree extent allocator.
func NewBTreeExtentAllocator() (*BTreeExtentAllocator, error) {
	allocator := &BTreeExtentAllocator{
		nextExtentID: FirstExtentID,
		nextNodeID:   1,
		nodeCache:    make(map[TreeNodeID]*BTreeNode),
	}

	// Create initial root node (leaf) and cache it
	rootNode := NewInternalNode(1, true)
	allocator.nodeCache[1] = rootNode

	allocator.btree = NewBTree(1)
	return allocator, nil
}

// OpenBTreeExtentAllocator opens an existing B-Tree extent allocator from saved metadata.
// The actual B-Tree data is loaded lazily via the reader callback during operations.
func OpenBTreeExtentAllocator(rootNodeID TreeNodeID, nextExtentID uint32, nextNodeID TreeNodeID) (*BTreeExtentAllocator, error) {
	bta := &BTreeExtentAllocator{
		nextExtentID: nextExtentID,
		nextNodeID:   nextNodeID,
		nodeCache:    make(map[TreeNodeID]*BTreeNode),
	}

	// Create B-Tree with existing root
	bta.btree = NewBTree(rootNodeID)

	return bta, nil
}

// AllocatePage allocates a new page from an extent.
// Requires callbacks for reading/writing nodes and allocating node IDs.
func (allocator *BTreeExtentAllocator) AllocatePage(
	reader NodeReader, writer NodeWriter,
) (common.PageID, error) {
	allocator.mu.Lock()
	defer allocator.mu.Unlock()

	// Create adapters once
	readerAdapter := allocator.makeReaderAdapter(reader)
	writerAdapter := allocator.makeWriterAdapter(writer)

	// Find extent with free pages
	extent, err := allocator.btree.FindFirstFreeExtent(readerAdapter.fetchNodeFn)
	if err != nil {
		// No free extents - create new one
		return allocator.allocateNewExtent(readerAdapter, writerAdapter)
	}

	// Verify extent is actually free (data consistency check)
	if extent.Bitmap == 0xFFFFFFFFFFFFFFFF {
		return common.InvalidPageID, fmt.Errorf(
			"data corruption detected: extent %d reports FreeCount=%d but bitmap is full",
			extent.ExtentID, extent.FreeCount)
	}

	// Find first free bit using CLZ
	invertedBitmap := ^extent.Bitmap
	bitIndex := bits.TrailingZeros64(invertedBitmap)

	if bitIndex >= PagesPerExtent {
		return common.InvalidPageID, fmt.Errorf(
			"data corruption: extent %d has invalid bitmap state", extent.ExtentID)
	}

	// Mark page as allocated
	extent.Bitmap |= (1 << bitIndex)
	extent.FreeCount--

	// Update extent in B-Tree
	if err := allocator.btree.Insert(extent.ExtentID, *extent, readerAdapter.fetchNodeFn, writerAdapter.writeNodeFn, allocator.allocateNodeID); err != nil {
		return common.InvalidPageID, fmt.Errorf("failed to update extent: %w", err)
	}

	// Calculate actual page ID
	pageID := extent.StartPage + common.PageID(bitIndex)

	return pageID, nil
}

// FreePage frees a page in an extent.
func (bta *BTreeExtentAllocator) FreePage(
	pageID common.PageID,
	reader NodeReader,
	writer NodeWriter,
) error {
	bta.mu.Lock()
	defer bta.mu.Unlock()

	// Calculate which extent this page belongs to
	if pageID < FirstExtentStartPage {
		return fmt.Errorf("page %d is not in extent range", pageID)
	}

	extentIndex := uint32((pageID - FirstExtentStartPage) / PagesPerExtent)
	extentID := FirstExtentID + extentIndex

	// Create adapters
	readerAdapter := bta.makeReaderAdapter(reader)
	writerAdapter := bta.makeWriterAdapter(writer)

	// Find extent in B-Tree
	extent, err := bta.btree.Search(extentID, readerAdapter.fetchNodeFn)
	if err != nil {
		return fmt.Errorf("extent %d not found: %w", extentID, err)
	}

	// Calculate bit index within extent
	bitIndex := uint32(pageID - extent.StartPage)
	if bitIndex >= PagesPerExtent {
		return fmt.Errorf("invalid page offset in extent")
	}

	// Check if already free
	if (extent.Bitmap & (1 << bitIndex)) == 0 {
		return common.ErrAllocatorPageAlreadyFree
	}

	// Mark page as free
	extent.Bitmap &^= (1 << bitIndex)
	extent.FreeCount++

	// Update extent in B-Tree
	if err := bta.btree.Insert(extent.ExtentID, *extent, readerAdapter.fetchNodeFn, writerAdapter.writeNodeFn, bta.allocateNodeID); err != nil {
		return fmt.Errorf("failed to update extent: %w", err)
	}

	return nil
}

// IsAllocated checks if a page is allocated.
func (bta *BTreeExtentAllocator) IsAllocated(
	pageID common.PageID,
	reader NodeReader,
) bool {
	bta.mu.RLock()
	defer bta.mu.RUnlock()

	if pageID < FirstExtentStartPage {
		return false
	}

	extentIndex := uint32((pageID - FirstExtentStartPage) / PagesPerExtent)
	extentID := FirstExtentID + extentIndex

	// Create reader adapter
	readerAdapter := bta.makeReaderAdapter(reader)

	extent, err := bta.btree.Search(extentID, readerAdapter.fetchNodeFn)
	if err != nil {
		return false
	}

	bitIndex := uint32(pageID - extent.StartPage)
	if bitIndex >= PagesPerExtent {
		return false
	}

	return (extent.Bitmap & (1 << bitIndex)) != 0
}

// GetNumPages returns the total number of pages managed.
func (bta *BTreeExtentAllocator) GetNumPages() uint32 {
	bta.mu.RLock()
	defer bta.mu.RUnlock()

	return (bta.nextExtentID - FirstExtentID) * PagesPerExtent
}

// GetNumAllocatedPages returns the number of allocated pages.
func (bta *BTreeExtentAllocator) GetNumAllocatedPages() uint32 {
	bta.mu.RLock()
	defer bta.mu.RUnlock()

	// This would require scanning all extents
	// For now, return approximate value
	// TODO: Implement proper counting
	return bta.GetNumPages()
}

// GetNumFreePages returns the number of free pages.
func (bta *BTreeExtentAllocator) GetNumFreePages() uint32 {
	bta.mu.RLock()
	defer bta.mu.RUnlock()

	// This would require scanning all extents
	// TODO: Implement proper counting
	return 0
}

// GetMetadata returns allocator metadata for persistence.
func (bta *BTreeExtentAllocator) GetMetadata() (rootNodeID TreeNodeID, nextExtentID uint32, nextNodeID TreeNodeID) {
	bta.mu.RLock()
	defer bta.mu.RUnlock()

	return bta.btree.GetRootNodeID(), bta.nextExtentID, bta.nextNodeID
}

// Grow expands the allocator to manage more pages.
func (bta *BTreeExtentAllocator) Grow(newSize uint32) error {
	// B-Tree allocator grows automatically when new extents are created
	return nil
}

// Reset resets the allocator to empty state.
func (bta *BTreeExtentAllocator) Reset() {
	bta.mu.Lock()
	defer bta.mu.Unlock()

	bta.nextExtentID = FirstExtentID
	bta.nextNodeID = 2 // Keep root as 1
	bta.nodeCache = make(map[TreeNodeID]*BTreeNode)

	// Create new root and cache it
	rootNode := NewInternalNode(1, true)
	bta.nodeCache[1] = rootNode
	bta.btree.SetRootNodeID(1)
}

// allocateNodeID allocates a new TreeNodeID.
// Internal method for B-Tree node management.
func (allocator *BTreeExtentAllocator) allocateNodeID() (TreeNodeID, error) {
	nodeID := allocator.nextNodeID
	allocator.nextNodeID++
	return nodeID, nil
}

// allocateNewExtent creates a new extent and allocates its first page.
func (allocator *BTreeExtentAllocator) allocateNewExtent(
	readerAdapter *nodeReaderAdapter,
	writerAdapter *nodeWriterAdapter,
) (common.PageID, error) {
	extentID := allocator.nextExtentID
	startPage := FirstExtentStartPage + common.PageID((extentID-FirstExtentID)*PagesPerExtent)

	extent := ExtentInfo{
		ExtentID:  extentID,
		StartPage: startPage,
		Bitmap:    0x0000000000000001, // First page allocated
		FreeCount: PagesPerExtent - 1,
	}

	// Insert extent into B-Tree using wrapped adapters
	if err := allocator.btree.Insert(extentID, extent, readerAdapter.fetchNodeFn, writerAdapter.writeNodeFn, allocator.allocateNodeID); err != nil {
		return common.InvalidPageID, fmt.Errorf("failed to insert new extent: %w", err)
	}

	allocator.nextExtentID++
	return startPage, nil
}

// fetchNode reads a B-Tree node, using cache when available.
// Internal method - returns *BTreeNode for convenience.
func (allocator *BTreeExtentAllocator) fetchNode(nodeID TreeNodeID, reader NodeReader) (*BTreeNode, error) {
	// Check cache first
	if node, exists := allocator.nodeCache[nodeID]; exists {
		return node, nil
	}

	// Not in cache - read from storage using callback
	data, err := reader(nodeID)
	if err != nil {
		return nil, fmt.Errorf("failed to read node %d: %w", nodeID, err)
	}

	// Deserialize
	node := &BTreeNode{}
	if err := node.Deserialize(data); err != nil {
		return nil, fmt.Errorf("failed to deserialize node %d: %w", nodeID, err)
	}

	// Cache it
	allocator.nodeCache[nodeID] = node
	return node, nil
}

// writeNode writes a B-Tree node, updating the cache.
// Internal method - accepts *BTreeNode.
func (allocator *BTreeExtentAllocator) writeNode(node *BTreeNode, writer NodeWriter) error {
	// Serialize
	data := node.Serialize()

	// Write to storage using callback
	if err := writer(node.GetNodeID(), data); err != nil {
		return err
	}

	// Update cache
	allocator.nodeCache[node.GetNodeID()] = node
	return nil
}

// makeReaderAdapter creates a reader adapter that handles caching.
func (allocator *BTreeExtentAllocator) makeReaderAdapter(reader NodeReader) *nodeReaderAdapter {
	return &nodeReaderAdapter{
		fetchNodeFn: func(nodeID TreeNodeID) (*BTreeNode, error) {
			return allocator.fetchNode(nodeID, reader)
		},
	}
}

// makeWriterAdapter creates a writer adapter that handles caching.
func (allocator *BTreeExtentAllocator) makeWriterAdapter(writer NodeWriter) *nodeWriterAdapter {
	return &nodeWriterAdapter{
		writeNodeFn: func(node *BTreeNode) error {
			return allocator.writeNode(node, writer)
		},
	}
}
