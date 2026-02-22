package btree

import (
	"fmt"
)

// Package btree provides a B-Tree implementation optimized for extent allocation.
// This is a pure data structure - it does not handle I/O.
// The caller (BTreeExtentAllocator) is responsible for reading/writing nodes.
type BTree struct {
	rootNodeID TreeNodeID
	height     int
}

// NewBTree creates a new empty B-Tree.
func NewBTree(rootNodeID TreeNodeID) *BTree {
	return &BTree{
		rootNodeID: rootNodeID,
		height:     0,
	}
}

// GetRootNodeID returns the root node ID.
func (bt *BTree) GetRootNodeID() TreeNodeID {
	return bt.rootNodeID
}

// SetRootNodeID sets the root node ID.
func (bt *BTree) SetRootNodeID(nodeID TreeNodeID) {
	bt.rootNodeID = nodeID
}

// GetHeight returns the height of the tree.
func (bt *BTree) GetHeight() int {
	return bt.height
}

func readNode(nodeID TreeNodeID, reader NodeReader) (*BTreeNode, error) {
	data, err := reader(nodeID)
	if err != nil {
		return nil, err
	}

	node := &BTreeNode{}
	if err := node.Deserialize(data); err != nil {
		return nil, fmt.Errorf("failed to deserialize node %d: %w", nodeID, err)
	}

	return node, nil
}

func writeNode(node *BTreeNode, writer NodeWriter) error {
	data := node.Serialize()
	return writer(node.GetNodeID(), data)
}

// Search finds an extent by its ID using iterative approach.
func (bt *BTree) Search(extentID uint32, reader NodeReader) (*ExtentInfo, error) {
	if bt.rootNodeID == 0 {
		return nil, fmt.Errorf("tree is empty")
	}

	currentNodeID := bt.rootNodeID
	for {
		node, err := readNode(currentNodeID, reader)
		if err != nil {
			return nil, err
		}

		index, found := node.Search(extentID)
		if err != nil {
			return nil, err
		}

		index, found = node.Search(extentID)

		if node.isLeaf {
			if found {
				extent, _ := node.GetExtentAt(index)
				return &extent, nil
			}
			return nil, fmt.Errorf("extent %d not found", extentID)
		}

		// Move to appropriate child
		currentNodeID = node.GetChildAt(index)
	}
}

// Insert adds a new extent to the tree using iterative approach with explicit stack.
func (bt *BTree) Insert(extentID uint32, extent ExtentInfo, reader NodeReader, writer NodeWriter, idAllocator NodeIDAllocator) error {
	if bt.rootNodeID == 0 {
		return fmt.Errorf("tree not initialized")
	}

	// Check if root needs splitting
	rootNode, err := readNode(bt.rootNodeID, reader)
	if err != nil {
		return err
	}

	if rootNode.IsFull() {
		// Create new root
		newRootID, err := idAllocator()
		if err != nil {
			return err
		}

		newRoot := NewInternalNode(newRootID, false)
		newRoot.internalChildren = append(newRoot.internalChildren, bt.rootNodeID)

		// Split old root
		middleKey, rightNode := rootNode.Split()

		rightNodeID, err := idAllocator()
		if err != nil {
			return err
		}
		rightNode.SetNodeID(rightNodeID)

		if err := newRoot.InsertInternal(middleKey, rightNodeID); err != nil {
			return err
		}

		if err := writeNode(rootNode, writer); err != nil {
			return err
		}
		if err := writeNode(rightNode, writer); err != nil {
			return err
		}
		if err := writeNode(newRoot, writer); err != nil {
			return err
		}

		bt.rootNodeID = newRootID
		bt.height++
	}

	// Iterative insert with path tracking
	type pathEntry struct {
		nodeID TreeNodeID
		node   *BTreeNode
	}

	path := make([]pathEntry, 0, bt.height+1)
	currentNodeID := bt.rootNodeID

	// Traverse down to leaf, tracking path
	for {
		node, err := readNode(currentNodeID, reader)
		if err != nil {
			return err
		}

		path = append(path, pathEntry{nodeID: currentNodeID, node: node})

		if node.IsLeaf() {
			// Insert into leaf
			if err := node.InsertLeaf(extentID, extent); err != nil {
				return err
			}
			return writeNode(node, writer)
		}

		// Find child to descend into
		index, _ := node.Search(extentID)
		childNodeID := node.GetChildAt(index)

		// Check if child needs splitting
		childNode, err := readNode(childNodeID, reader)
		if err != nil {
			return err
		}

		if childNode.IsFull() {
			// Split child
			middleKey, rightNode := childNode.Split()

			rightNodeID, err := idAllocator()
			if err != nil {
				return err
			}
			rightNode.SetNodeID(rightNodeID)

			if err := node.InsertInternal(middleKey, rightNodeID); err != nil {
				return err
			}

			if err := writeNode(childNode, writer); err != nil {
				return err
			}
			if err := writeNode(rightNode, writer); err != nil {
				return err
			}
			if err := writeNode(node, writer); err != nil {
				return err
			}

			// Determine which child to follow
			if extentID < middleKey {
				currentNodeID = childNode.GetNodeID()
			} else {
				currentNodeID = rightNode.GetNodeID()
			}
		} else {
			currentNodeID = childNodeID
		}
	}
}

// Delete removes an extent from the tree using iterative approach.
func (bt *BTree) Delete(extentID uint32, reader NodeReader, writer NodeWriter) error {
	if bt.rootNodeID == 0 {
		return fmt.Errorf("tree is empty")
	}

	currentNodeID := bt.rootNodeID

	// Iterative traversal to find and delete
	for {
		node, err := readNode(currentNodeID, reader)
		if err != nil {
			return err
		}

		index, found := node.Search(extentID)

		if node.IsLeaf() {
			if !found {
				return fmt.Errorf("extent %d not found", extentID)
			}

			// Remove from leaf
			copy(node.leafKeys[index:], node.leafKeys[index+1:])
			node.leafKeys = node.leafKeys[:len(node.leafKeys)-1]

			copy(node.leafExtents[index:], node.leafExtents[index+1:])
			node.leafExtents = node.leafExtents[:len(node.leafExtents)-1]

			node.numKeys--

			return writeNode(node, writer)
		}

		// Move to child
		currentNodeID = node.GetChildAt(index)
	}
}

// FindFirstFreeExtent finds the first extent with free pages using iterative approach.
func (bt *BTree) FindFirstFreeExtent(reader NodeReader) (*ExtentInfo, error) {
	if bt.rootNodeID == 0 {
		return nil, fmt.Errorf("tree is empty")
	}

	// Find leftmost leaf iteratively
	currentNodeID := bt.rootNodeID

	for {
		node, err := readNode(currentNodeID, reader)
		if err != nil {
			return nil, err
		}

		if node.IsLeaf() {
			// Scan this leaf and linked leaves
			leafNodeID := currentNodeID
			for leafNodeID != 0 {
				leafNode, err := readNode(leafNodeID, reader)
				if err != nil {
					return nil, err
				}

				// Check each extent in this leaf
				for i := 0; i < int(leafNode.numKeys); i++ {
					extent, _ := leafNode.GetExtentAt(i)
					if extent.FreeCount > 0 {
						return &extent, nil
					}
				}

				// Move to next leaf
				leafNodeID = leafNode.nextLeaf
			}

			return nil, fmt.Errorf("no free extents found")
		}

		// Follow first child (leftmost)
		currentNodeID = node.GetChildAt(0)
	}
}

// CalculateHeight calculates tree height by traversing to a leaf using iterative approach.
func (bt *BTree) CalculateHeight(reader NodeReader) error {
	if bt.rootNodeID == 0 {
		bt.height = 0
		return nil
	}

	currentNodeID := bt.rootNodeID
	height := 0

	for {
		node, err := readNode(currentNodeID, reader)
		if err != nil {
			return err
		}

		if node.IsLeaf() {
			bt.height = height
			return nil
		}

		// Go to first child
		currentNodeID = node.GetChildAt(0)
		height++
	}
}
