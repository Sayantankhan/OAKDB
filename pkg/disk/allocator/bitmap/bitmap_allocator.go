package bitmap

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"oakdb/internal/config"
	"oakdb/pkg/common"
	"sync"
)

// BitmapAllocator implements PageAllocator using a bitmap.
// Each bit represents one page: 0 = free, 1 = allocated.
// This is a simple and efficient approach for small to medium databases.
const (
	// PagesPerBlock is how many pages each summary bit represents
	PagesPerBlock = 64

	// BitsPerWord is bits in uint64
	BitsPerWord = 64
)

/*
	CLZ (Count Leading Zeros) Approach

* 	Instead of checking pages one-by-one, check 64 pages at once using a single CPU instruction.
* 	Bitmap word (64 pages): 11111111 11111111 11101111 11111111
* 	                                             ↑
* 	                                      This 0 = free page!
* 	CPU instruction finds that 0 bit instantly.
*   Best case: O(1) - free page in first block
*	Worst case: O(n/64) - scan all blocks
*	Average case: O(n/128) - scan half the blocks

	Multi-Level Bitmap Design [Implemented]

*	Level 0 (Summary): Each bit represents 64 pages (1 uint64 block)
*	Level 1 (Detailed): Actual page bitmap

*.  Example with 4096 pages:
*.  Level 0: 64 bits (4096 / 64 = 64 blocks)
*.  Level 1: 4096 bits (actual pages)

*.  Level 0 Summary (each bit = 64 pages):
*.  [1][1][0][1][1][1][0][1]
*.         ↑           ↑
*.      Block 2     Block 6 has free pages
*.
*.  Level 1 Detail for Block 2 (Pages 128-191):
*.  [1][1][0][1][1][1][1][1]...
*.         ↑
*.     Page 130 is free!
*/
type BitmapAllocator struct {
	mu sync.RWMutex

	// Level 0: Summary bitmap
	// Each bit represents one block of 64 pages
	// 0 = block has at least one free page
	// 1 = block is completely full
	summary []uint64

	// Bitmap tracking allocated pages
	// Each uint64 tracks 64 pages
	bitmap []uint64

	// Total number of pages tracked
	numPages uint32

	// Number of currently allocated pages
	numAllocated uint32

	// Hint for next free page (optimization to avoid scanning from start)
	nextFreeHint uint32
}

func NewBitmapAllocator(initialSize uint32) *BitmapAllocator {

	if initialSize == 0 {
		initialSize = uint32(config.InitialPageAllocatorSize)
	}
	initialPages := initialSize

	// Level 1: Detailed bitmap
	bitmapSize := (initialPages + BitsPerWord - 1) / BitsPerWord

	// Level 0: Summary bitmap
	numBlocks := (initialPages + PagesPerBlock - 1) / PagesPerBlock
	summarySize := (numBlocks + BitsPerWord - 1) / BitsPerWord

	ba := &BitmapAllocator{
		summary:      make([]uint64, summarySize),
		bitmap:       make([]uint64, bitmapSize),
		numPages:     initialPages,
		numAllocated: 0,
		nextFreeHint: 0,
	}

	// Reserve system pages (e.g. meta page)
	ba.allocateSystemPage(common.MetaPageID)

	return ba
}

func (ba *BitmapAllocator) allocateSystemPage(pageID common.PageID) {
	ba.mu.Lock()
	defer ba.mu.Unlock()

	ba.allocateSystemPageUnsafe(pageID)
}

func (ba *BitmapAllocator) isAllocatedPageUnsafe(pageID common.PageID) bool {
	index := uint32(pageID) / BitsPerWord
	bit := uint32(pageID) % BitsPerWord

	if index >= uint32(len(ba.bitmap)) {
		return false
	}

	return (ba.bitmap[index] & (1 << bit)) != 0
}

// allocateSpecificPageUnsafe marks a specific page as allocated (without locking).
func (ba *BitmapAllocator) allocateSystemPageUnsafe(pageID common.PageID) {
	// Calculate which uint64 element in the bitmap array contains this page's bit
	// Example: pageID 150 → 150/64 = 2 (3rd element in bitmap array)
	index := uint32(pageID) / BitsPerWord

	// Calculate the bit position within that uint64 element (0-63)
	// Example: pageID 150 → 150%64 = 22 (bit 22 in that uint64)
	bit := uint32(pageID) % BitsPerWord

	// Ensure bitmap is large enough
	if index >= uint32(len(ba.bitmap)) {
		return
	}

	// check if already allocated
	// 1 << bit - Creates a mask with only the target bit set to 1.
	// Initial state:
	// ba.bitmap[0] = 0b01010010  (bits 1, 4, 6 are allocated)
	// 1. Create mask for bit 4: 1 << 4 = 0b00010000
	// 2. Check if bit 4 is allocated: ba.bitmap[0] & (1 << 4) = 0b01010010 & 0b00010000 = 0b00010000 (non-zero, allocated)
	//  2.1 If Zero, it means the bit is not set (free). If non-zero, it means the bit is set (allocated).
	if ba.bitmap[index]&(1<<bit) == 0 {
		ba.bitmap[index] |= (1 << bit)
		ba.numAllocated++

		// Update Level 0 summary if block is now full
		ba.updateSummaryForBlock(uint32(pageID)/PagesPerBlock, true)
	}
}

// updateSummaryForBlock updates Level 0 summary bit for a block.
func (ba *BitmapAllocator) updateSummaryForBlock(blockIndex uint32, checkIfFull bool) {

	// update summary bit
	summaryIndex := blockIndex / BitsPerWord
	summaryBit := blockIndex % BitsPerWord

	// Add bounds check BEFORE accessing array
	if summaryIndex >= uint32(len(ba.summary)) {
		return
	}

	if !checkIfFull {
		ba.summary[summaryIndex] &^= (1 << summaryBit) // Mark block as not full
		return
	}

	// Check if block is full
	startPage := blockIndex * PagesPerBlock
	endPage := startPage + PagesPerBlock
	if endPage > ba.numPages {
		endPage = ba.numPages
	}

	isFull := true
	for pageId := startPage; pageId < endPage; pageId++ {
		if !ba.isAllocatedPageUnsafe(common.PageID(pageId)) {
			isFull = false
			break
		}
	}

	if isFull {
		ba.summary[summaryIndex] |= (1 << summaryBit) // Mark block as full
	} else {
		ba.summary[summaryIndex] &^= (1 << summaryBit) // Mark block as not full
	}
}

func (ba *BitmapAllocator) freeSystemPageUnsafe(pageID common.PageID) {
	// Calculate which uint64 element in the bitmap array contains this page's bit
	// Example: pageID 150 → 150/64 = 2 (3rd element in bitmap array)
	index := uint32(pageID) / BitsPerWord

	// Calculate the bit position within that uint64 element (0-63)
	// Example: pageID 150 → 150%64 = 22 (bit 22 in that uint64)
	bit := uint32(pageID) % BitsPerWord

	if index >= uint32(len(ba.bitmap)) {
		return
	}

	// check if allocated
	if ba.bitmap[index]&(1<<bit) != 0 {
		ba.bitmap[index] &^= (1 << bit) // Clear the bit to mark as free
		ba.numAllocated--

		// Update Level 0 summary (block is no longer full)
		ba.updateSummaryForBlock(uint32(pageID)/PagesPerBlock, false)
	}
}

// findFreeBlock finds a block with at least one free page (Level 0 lookup).
func (ba *BitmapAllocator) findFreeBlock() uint32 {
	numBlocks := (ba.numPages + PagesPerBlock - 1) / PagesPerBlock
	startBlock := ba.nextFreeHint

	// Search from hint onwards
	for blockIdx := startBlock; blockIdx < numBlocks; blockIdx++ {
		if !ba.isBlockFull(blockIdx) {
			return blockIdx
		}
	}

	// Wrap around
	for blockIdx := uint32(0); blockIdx < startBlock; blockIdx++ {
		if !ba.isBlockFull(blockIdx) {
			return blockIdx
		}
	}

	return ^uint32(0) // Not found
}

// findFreePageInBlock finds a free page within a block (Level 1 lookup with CLZ).
func (ba *BitmapAllocator) findFreePageInBlock(blockIndex uint32) common.PageID {
	startPage := blockIndex * PagesPerBlock
	endPage := startPage + PagesPerBlock
	if endPage > ba.numPages {
		endPage = ba.numPages
	}

	startWordIdx := startPage / BitsPerWord
	endWordIdx := (endPage + BitsPerWord - 1) / BitsPerWord

	for wordIdx := startWordIdx; wordIdx < endWordIdx; wordIdx++ {
		if wordIdx >= uint32(len(ba.bitmap)) {
			break
		}

		word := ba.bitmap[wordIdx]
		if word != 0xFFFFFFFFFFFFFFFF {
			// Found a word with free pages - use CLZ to find first free bit
			invertedWord := ^word
			bit := bits.TrailingZeros64(invertedWord)
			pageID := common.PageID(wordIdx*BitsPerWord + uint32(bit))

			// Verify within bounds and within this block
			if uint32(pageID) < ba.numPages &&
				uint32(pageID) >= startPage &&
				uint32(pageID) < endPage {
				return pageID
			}
		}
	}

	return common.InvalidPageID
}

// isBlockFull checks if a block is completely full (Level 0 check).
func (ba *BitmapAllocator) isBlockFull(blockIndex uint32) bool {
	summaryIdx := blockIndex / BitsPerWord
	summaryBit := blockIndex % BitsPerWord

	if summaryIdx >= uint32(len(ba.summary)) {
		return false
	}

	return (ba.summary[summaryIdx] & (1 << summaryBit)) != 0
}

// ====== PageAllocator Interface Implementation =====
func (ba *BitmapAllocator) AllocatePage() (common.PageID, error) {

	ba.mu.Lock()
	defer ba.mu.Unlock()

	// check if we have free pages
	if ba.numAllocated >= ba.numPages {
		return common.InvalidPageID, common.ErrAllocatorNoFreePages
	}

	// Find a block with free pages using Level 0 summary
	freeBlock := ba.findFreeBlock()
	if freeBlock == ^uint32(0) {
		return common.InvalidPageID, common.ErrAllocatorNoFreePages
	}

	// Find exact free page in that block using Level 1 with CLZ
	pageID := ba.findFreePageInBlock(freeBlock)
	if pageID == common.InvalidPageID {
		return common.InvalidPageID, common.ErrAllocatorNoFreePages
	}

	// Allocate the page
	ba.allocateSystemPageUnsafe(pageID)

	// Update hint
	ba.nextFreeHint = freeBlock

	return pageID, nil
}

// FreePage marks a page as free and available for reuse.
func (ba *BitmapAllocator) FreePage(pageID common.PageID) error {
	ba.mu.Lock()
	defer ba.mu.Unlock()

	// Validate page ID
	if pageID >= common.PageID(ba.numPages) {
		return common.ErrAllocatorInvalidPageID
	}

	// Cannot free meta page
	if pageID == common.MetaPageID {
		return common.ErrAllocatorInvalidPageID
	}

	// Check if already free
	if !ba.isAllocatedPageUnsafe(pageID) {
		return common.ErrAllocatorPageAlreadyFree
	}

	// Free the page
	ba.freeSystemPageUnsafe(pageID)
	// Update hint if this block is before current hint
	blockIndex := uint32(pageID) / PagesPerBlock
	if blockIndex < ba.nextFreeHint {
		ba.nextFreeHint = blockIndex
	}

	return nil

}

// IsAllocated checks if a page is currently allocated.
func (ba *BitmapAllocator) IsAllocated(pageID common.PageID) bool {
	ba.mu.RLock()
	defer ba.mu.RUnlock()

	if pageID >= common.PageID(ba.numPages) {
		return false
	}

	return ba.isAllocatedPageUnsafe(pageID)
}

// GetNumPages returns the total number of pages tracked.
func (ba *BitmapAllocator) GetNumPages() uint32 {
	ba.mu.RLock()
	defer ba.mu.RUnlock()

	return ba.numPages
}

// GetNumAllocatedPages returns the count of allocated pages.
func (ba *BitmapAllocator) GetNumAllocatedPages() uint32 {
	ba.mu.RLock()
	defer ba.mu.RUnlock()

	return ba.numAllocated
}

// GetNumFreePages returns the count of free pages.
func (ba *BitmapAllocator) GetNumFreePages() uint32 {
	ba.mu.RLock()
	defer ba.mu.RUnlock()
	return ba.numPages - ba.numAllocated
}

// Grow expands the allocator to track more pages.
func (ba *BitmapAllocator) Grow(newSize uint32) error {
	ba.mu.Lock()
	defer ba.mu.Unlock()

	if newSize <= ba.numPages {
		return nil // No need to grow
	}

	// Expand Level 1 bitmap
	newBitmapSize := (newSize + BitsPerWord - 1) / BitsPerWord
	if uint32(len(ba.bitmap)) < newBitmapSize {
		newBitmap := make([]uint64, newBitmapSize)
		copy(newBitmap, ba.bitmap)
		ba.bitmap = newBitmap
	}

	// Expand Level 0 bitmap
	newNumBlocks := (newSize + PagesPerBlock - 1) / PagesPerBlock
	newSummarySize := (newNumBlocks + BitsPerWord - 1) / BitsPerWord
	if uint32(len(ba.summary)) < newSummarySize {
		newSummary := make([]uint64, newSummarySize)
		copy(newSummary, ba.summary)
		ba.summary = newSummary
	}

	ba.numPages = newSize
	return nil

}

// Reset clears all allocations and resets to initial state.
func (ba *BitmapAllocator) Reset() {
	ba.mu.Lock()
	defer ba.mu.Unlock()

	for i := range ba.bitmap {
		ba.bitmap[i] = 0
	}
	for i := range ba.summary {
		ba.summary[i] = 0
	}

	ba.numAllocated = 0
	ba.nextFreeHint = 0

	// Re-reserve system pages - Meta Page 0
	ba.allocateSystemPageUnsafe(common.MetaPageID)
}

func (ba *BitmapAllocator) Serialize() []byte {
	ba.mu.RLock()
	defer ba.mu.RUnlock()

	// Calculate size needed
	// 4 bytes: numPages
	// 4 bytes: numAllocated
	// 4 bytes: nextFreeHint
	// 4 bytes: bitmap length
	// N bytes: bitmap data
	// 4 bytes: summary length
	// M bytes: summary data

	bitmapBytes := len(ba.bitmap) * 8 // uint64 = 8 bytes
	summaryBytes := len(ba.summary) * 8

	totalSize := 4 + 4 + 4 + 4 + bitmapBytes + 4 + summaryBytes
	data := make([]byte, totalSize)

	offset := 0

	// Write numPages
	binary.LittleEndian.PutUint32(data[offset:], ba.numPages)
	offset += 4

	// Write numAllocated
	binary.LittleEndian.PutUint32(data[offset:], ba.numAllocated)
	offset += 4

	// Write nextFreeHint
	binary.LittleEndian.PutUint32(data[offset:], ba.nextFreeHint)
	offset += 4

	// Write bitmap length
	binary.LittleEndian.PutUint32(data[offset:], uint32(len(ba.bitmap)))
	offset += 4

	// Write bitmap data
	for _, word := range ba.bitmap {
		binary.LittleEndian.PutUint64(data[offset:], word)
		offset += 8
	}

	// Write summary length
	binary.LittleEndian.PutUint32(data[offset:], uint32(len(ba.summary)))
	offset += 4

	// Write summary data
	for _, word := range ba.summary {
		binary.LittleEndian.PutUint64(data[offset:], word)
		offset += 8
	}

	return data
}

// Restore imports the allocator state from serialized data.
func (ba *BitmapAllocator) Restore(data []byte) error {
	ba.mu.Lock()
	defer ba.mu.Unlock()

	if len(data) < 16 {
		return fmt.Errorf("invalid serialized data: too short")
	}

	offset := 0

	// Read numPages
	ba.numPages = binary.LittleEndian.Uint32(data[offset:])
	offset += 4

	// Read numAllocated
	ba.numAllocated = binary.LittleEndian.Uint32(data[offset:])
	offset += 4

	// Read nextFreeHint
	ba.nextFreeHint = binary.LittleEndian.Uint32(data[offset:])
	offset += 4

	// Read bitmap length
	bitmapLen := binary.LittleEndian.Uint32(data[offset:])
	offset += 4

	// Read bitmap data
	ba.bitmap = make([]uint64, bitmapLen)
	for i := uint32(0); i < bitmapLen; i++ {
		if offset+8 > len(data) {
			return fmt.Errorf("invalid serialized data: bitmap truncated")
		}
		ba.bitmap[i] = binary.LittleEndian.Uint64(data[offset:])
		offset += 8
	}

	// Read summary length
	if offset+4 > len(data) {
		return fmt.Errorf("invalid serialized data: missing summary length")
	}
	summaryLen := binary.LittleEndian.Uint32(data[offset:])
	offset += 4

	// Read summary data
	ba.summary = make([]uint64, summaryLen)
	for i := uint32(0); i < summaryLen; i++ {
		if offset+8 > len(data) {
			return fmt.Errorf("invalid serialized data: summary truncated")
		}
		ba.summary[i] = binary.LittleEndian.Uint64(data[offset:])
		offset += 8
	}

	return nil
}
