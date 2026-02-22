package btree

// NodeReader reads a B-Tree node from storage.
// The implementation is provided by the caller (e.g., HybridPageAllocator).
type NodeReader func(nodeID TreeNodeID) ([]byte, error)

// NodeWriter writes a B-Tree node to storage.
// The implementation is provided by the caller (e.g., HybridPageAllocator).
type NodeWriter func(nodeID TreeNodeID, data []byte) error

// NodeIDAllocator allocates a new TreeNodeID.
// The implementation is provided by the caller (e.g., HybridPageAllocator).
type NodeIDAllocator func() (TreeNodeID, error)
