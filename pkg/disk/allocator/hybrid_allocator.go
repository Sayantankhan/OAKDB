package allocator

import (
	"fmt"
	"oakdb/pkg/common"
	"oakdb/pkg/disk/allocator/bitmap"
	"oakdb/pkg/disk/allocator/btree"
	"sync"
)

const (
	// BootstrapPages is the number of pages managed by bitmap allocator before switching to B-tree allocator.
	BootstrapPages = 1024

	// BootstrapStartPage is the first page in bootstrap region
	BootstrapStartPage = common.PageID(0)

	// BootstrapEndPage is the last page in bootstrap region (inclusive)
	BootstrapEndPage = common.PageID(1023)

	// ExtentStartPage is the first page managed by B-Tree extent allocator
	ExtentStartPage = common.PageID(1024)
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

	// File path for B-Tree storage
	btreeFilePath string
}

// NewHybridPageAllocator creates a new hybrid page allocator.
func NewHybridPageAllocator(btreeFilePath string) (*HybridPageAllocator, error) {
	// Create bootstrap bitmap allocator (pages 0-1023)
	bootstrapAllocator := bitmap.NewBitmapAllocator(BootstrapPages)

	// Create B-Tree extent allocator (pages 1024+)
	extentAllocator, err := btree.NewBTreeExtentAllocator()
	if err != nil {
		return nil, fmt.Errorf("failed to create extent allocator: %w", err)
	}

	return &HybridPageAllocator{
		bootstrapAllocator: bootstrapAllocator,
		extentAllocator:    extentAllocator,
		btreeFilePath:      btreeFilePath,
	}, nil
}

// OpenHybridPageAllocator opens an existing hybrid allocator.
func OpenHybridPageAllocator(
	btreeFilePath string,
	bootstrapState []byte,
	rootNodeID uint32,
	nextExtentID uint32,
	nextNodeID uint32,
) (*HybridPageAllocator, error) {
	// Restore bootstrap allocator from state
	bootstrapAllocator := bitmap.NewBitmapAllocator(BootstrapPages)
	if err := bootstrapAllocator.Restore(bootstrapState); err != nil {
		return nil, fmt.Errorf("failed to restore bootstrap allocator: %w", err)
	}

	// Open B-Tree extent allocator
	extentAllocator, err := btree.OpenBTreeExtentAllocator(
		btree.TreeNodeID(rootNodeID),
		nextExtentID,
		btree.TreeNodeID(nextNodeID),
	)

	if err != nil {
		return nil, fmt.Errorf("failed to open extent allocator: %w", err)
	}

	return &HybridPageAllocator{
		bootstrapAllocator: bootstrapAllocator,
		extentAllocator:    extentAllocator,
		btreeFilePath:      btreeFilePath,
	}, nil
}

// func (ha *HybridPageAllocator) readNode(nodeID TreeNodeID) ([]byte, error) {
// 	offset := int64(nodeID-1) * 8192
// 	data := make([]byte, 8192)
// 	_, err := ha.btreeFile.ReadAt(data, offset)
// 	return data, err
// }

// func (ha *HybridPageAllocator) writeNode(nodeID TreeNodeID, data []byte) error {
// 	offset := int64(nodeID-1) * 8192
// 	_, err := ha.btreeFile.WriteAt(data, offset)
// 	return err
// }
