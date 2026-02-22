package btree

import (
	"encoding/binary"
	"fmt"
	"oakdb/pkg/common"
)

type TreeNodeID uint32

const (
	// MaxInternalKeys is the maximum number of keys in an internal node
	MaxInternalKeys = 512

	// MaxLeafKeys is the maximum number of keys in a leaf node
	MaxLeafKeys = 169

	// MinKeys is the minimum number of keys before rebalancing
	MinKeys = 64

	// Node header size in bytes
	nodeHeaderSize = 16

	// MaxNodeSize is the maximum size of a serialized node
	MaxNodeSize = 8192
)

type ExtentInfo struct {
	ExtentID  uint32        // Which extent (1, 2, 3...)
	StartPage common.PageID // First page (e.g., 1024)
	Bitmap    uint64        // 64 bits for 64 pages
	FreeCount uint32        // How many pages are free
}

type BTreeNode struct {
	// Page identification
	nodeID TreeNodeID // Unique node ID (maps to storage location)

	// Node metadata
	isLeaf     bool       // Leaf or internal node?
	numKeys    uint16     // How many keys in this node
	parentNode TreeNodeID // Parent node (for traversal)

	// Internal node data
	internalKeys     []uint32     // Keys
	internalChildren []TreeNodeID // Child page pointers

	// Leaf node data
	leafKeys    []uint32     // Keys
	leafExtents []ExtentInfo // Extent information

	// Leaf linking
	nextLeaf TreeNodeID // Next leaf (for range scans)
}

// NewInternalNode creates a new internal (non-leaf) B-Tree node
func NewInternalNode(nodeId TreeNodeID, isLeaf bool) *BTreeNode {
	return &BTreeNode{
		nodeID:           nodeId,
		isLeaf:           isLeaf,
		numKeys:          0,
		parentNode:       0,
		internalKeys:     make([]uint32, 0, MaxInternalKeys),
		internalChildren: make([]TreeNodeID, 0, MaxInternalKeys+1),
		nextLeaf:         0,
	}
}

// IsLeaf returns whether this is a leaf node
func (n *BTreeNode) IsLeaf() bool {
	return n.isLeaf
}

// IsFull returns whether the node is full and needs splitting
func (n *BTreeNode) IsFull() bool {
	if n.isLeaf {
		return int(n.numKeys) >= MaxLeafKeys
	}
	return int(n.numKeys) >= MaxInternalKeys
}

// GetNodeID returns the node ID
func (n *BTreeNode) GetNodeID() TreeNodeID {
	return n.nodeID
}

// SetNodeID sets the node ID
func (n *BTreeNode) SetNodeID(nodeID TreeNodeID) {
	n.nodeID = nodeID
}

// Search returns the index where the key should be (binary search)
func (n *BTreeNode) Search(key uint32) (index int, found bool) {
	left, right := 0, int(n.numKeys)

	for left < right {
		mid := (left + right) / 2
		var midKey uint32

		if n.isLeaf {
			midKey = n.leafKeys[mid]
		} else {
			midKey = n.internalKeys[mid]
		}

		if midKey == key {
			return mid, true
		} else if midKey < key {
			left = mid + 1
		} else {
			right = mid
		}
	}

	return left, false
}

// InsertInternal inserts a key and child pointer into an internal node
func (n *BTreeNode) InsertInternal(key uint32, childNodeId TreeNodeID) error {
	if n.isLeaf {
		return fmt.Errorf("cannot insert internal entry into leaf node")
	}

	if n.IsFull() {
		return fmt.Errorf("node is full, split required")
	}

	index, _ := n.Search(key)
	// Insert key
	n.internalKeys = append(n.internalKeys, 0)
	copy(n.internalKeys[index+1:], n.internalKeys[index:])
	n.internalKeys[index] = key

	// Insert child pointer
	n.internalChildren = append(n.internalChildren, 0)
	copy(n.internalChildren[index+2:], n.internalChildren[index+1:])
	n.internalChildren[index+1] = childNodeId

	n.numKeys++

	return nil
}

// InsertLeaf inserts a key and extent info into a leaf node
func (n *BTreeNode) InsertLeaf(key uint32, extent ExtentInfo) error {
	if !n.isLeaf {
		return fmt.Errorf("cannot insert leaf entry into internal node")
	}

	if n.IsFull() {
		return fmt.Errorf("node is full, split required")
	}

	index, found := n.Search(key)
	if found {
		// Update existing entry
		n.leafExtents[index] = extent
		return nil
	}

	// Insert new entry
	n.leafKeys = append(n.leafKeys, 0)
	copy(n.leafKeys[index+1:], n.leafKeys[index:])
	n.leafKeys[index] = key

	n.leafExtents = append(n.leafExtents, ExtentInfo{})
	copy(n.leafExtents[index+1:], n.leafExtents[index:])
	n.leafExtents[index] = extent

	n.numKeys++

	return nil
}

// GetChildAt returns the child node ID at the given index (for internal nodes)
func (n *BTreeNode) GetChildAt(index int) TreeNodeID {
	if n.isLeaf || index < 0 || index >= len(n.internalChildren) {
		return 0
	}
	return n.internalChildren[index]
}

// GetExtentAt returns the extent info at the given index (for leaf nodes)
func (n *BTreeNode) GetExtentAt(index int) (ExtentInfo, error) {
	if !n.isLeaf || index < 0 || index >= len(n.leafExtents) {
		return ExtentInfo{}, fmt.Errorf("invalid index or not a leaf node")
	}
	return n.leafExtents[index], nil
}

// UpdateExtentAt updates the extent info at the given index (for leaf nodes)
func (n *BTreeNode) UpdateExtentAt(index int, extent ExtentInfo) error {
	if !n.isLeaf || index < 0 || index >= len(n.leafExtents) {
		return fmt.Errorf("invalid index or not a leaf node")
	}
	n.leafExtents[index] = extent
	return nil
}

// Split splits a full node into two nodes
func (n *BTreeNode) Split() (middleKey uint32, rightNode *BTreeNode) {
	mid := int(n.numKeys) / 2

	if n.isLeaf {
		rightNode = NewInternalNode(0, true)
		middleKey = n.leafKeys[mid]

		// Move right half to new
		rightNode.leafKeys = append(rightNode.leafKeys, n.leafKeys[mid:]...)
		rightNode.leafExtents = append(rightNode.leafExtents, n.leafExtents[mid:]...)
		rightNode.numKeys = uint16(len(rightNode.leafKeys))

		// Keep left half in current node
		n.leafKeys = n.leafKeys[:mid]
		n.leafExtents = n.leafExtents[:mid]
		n.numKeys = uint16(mid)

		// Link leaves together
		rightNode.nextLeaf = n.nextLeaf
		n.nextLeaf = rightNode.nodeID
	} else {
		rightNode = NewInternalNode(0, false)
		middleKey = n.internalKeys[mid]

		// Move right half to new node (excluding middle key)
		rightNode.internalKeys = append(rightNode.internalKeys, n.internalKeys[mid+1:]...)
		rightNode.internalChildren = append(rightNode.internalChildren, n.internalChildren[mid+1:]...)
		rightNode.numKeys = uint16(len(rightNode.internalKeys))

		// Keep left half in current node
		n.internalKeys = n.internalKeys[:mid]
		n.internalChildren = n.internalChildren[:mid+1]
		n.numKeys = uint16(mid)
	}

	return middleKey, rightNode
}

// Serialize converts the node to bytes for storage
func (n *BTreeNode) Serialize() []byte {
	data := make([]byte, MaxNodeSize)
	offset := 0

	// Node header (16 bytes)
	if n.isLeaf {
		data[offset] = 1
	} else {
		data[offset] = 0
	}
	offset++

	binary.LittleEndian.PutUint16(data[offset:], n.numKeys)
	offset += 2

	binary.LittleEndian.PutUint32(data[offset:], uint32(n.nodeID))
	offset += 4

	binary.LittleEndian.PutUint32(data[offset:], uint32(n.parentNode))
	offset += 4

	binary.LittleEndian.PutUint32(data[offset:], uint32(n.nextLeaf))
	offset += 4

	// Reserved
	offset += 1

	// Node data
	if n.isLeaf {
		// Leaf: keys + extents
		for i := 0; i < int(n.numKeys); i++ {
			binary.LittleEndian.PutUint32(data[offset:], uint32(n.leafKeys[i]))
			offset += 4

			ext := n.leafExtents[i]
			binary.LittleEndian.PutUint32(data[offset:], ext.ExtentID)
			offset += 4
			binary.LittleEndian.PutUint32(data[offset:], uint32(ext.StartPage))
			offset += 4
			binary.LittleEndian.PutUint64(data[offset:], ext.Bitmap)
			offset += 8
			binary.LittleEndian.PutUint32(data[offset:], ext.FreeCount)
			offset += 4
		}
	} else {
		// Internal: keys + children
		for i := 0; i < int(n.numKeys); i++ {
			binary.LittleEndian.PutUint32(data[offset:], uint32(n.internalKeys[i]))
			offset += 4
		}
		for i := 0; i <= int(n.numKeys); i++ {
			binary.LittleEndian.PutUint32(data[offset:], uint32(n.internalChildren[i]))
			offset += 4
		}
	}

	return data
}

// Deserialize reads the node from bytes
func (n *BTreeNode) Deserialize(data []byte) error {
	if len(data) < nodeHeaderSize {
		return fmt.Errorf("invalid node data: too small")
	}

	offset := 0

	// Node header (16 bytes)
	n.isLeaf = data[offset] == 1
	offset++

	n.numKeys = binary.LittleEndian.Uint16(data[offset:])
	offset += 2

	n.nodeID = TreeNodeID(binary.LittleEndian.Uint32(data[offset:]))
	offset += 4

	n.parentNode = TreeNodeID(binary.LittleEndian.Uint32(data[offset:]))
	offset += 4

	n.nextLeaf = TreeNodeID(binary.LittleEndian.Uint32(data[offset:]))
	offset += 4

	// Skip reserved byte
	offset += 1

	// Node data
	if n.isLeaf {
		// Leaf node: read keys (ExtentIDs) + extents
		n.leafKeys = make([]uint32, n.numKeys)
		n.leafExtents = make([]ExtentInfo, n.numKeys)

		for i := 0; i < int(n.numKeys); i++ {
			// Read key (ExtentID)
			n.leafKeys[i] = binary.LittleEndian.Uint32(data[offset:])
			offset += 4

			// Read ExtentInfo (20 bytes)
			n.leafExtents[i] = ExtentInfo{
				ExtentID:  binary.LittleEndian.Uint32(data[offset:]),
				StartPage: common.PageID(binary.LittleEndian.Uint32(data[offset+4:])),
				Bitmap:    binary.LittleEndian.Uint64(data[offset+8:]),
				FreeCount: binary.LittleEndian.Uint32(data[offset+16:]),
			}
			offset += 20
		}
	} else {
		// Internal node: read keys (ExtentIDs) + children (TreeNodeIDs)
		n.internalKeys = make([]uint32, n.numKeys)
		n.internalChildren = make([]TreeNodeID, n.numKeys+1)

		// Read keys (ExtentIDs)
		for i := 0; i < int(n.numKeys); i++ {
			n.internalKeys[i] = binary.LittleEndian.Uint32(data[offset:])
			offset += 4
		}

		// Read children (TreeNodeIDs) - n+1 children for n keys
		for i := 0; i <= int(n.numKeys); i++ {
			n.internalChildren[i] = TreeNodeID(binary.LittleEndian.Uint32(data[offset:]))
			offset += 4
		}
	}

	return nil
}
