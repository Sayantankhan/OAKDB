package page

import (
	"fmt"
	"oakdb/internal/config"
	"oakdb/pkg/common"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewSlottedPage(t *testing.T) {
	pageID := common.PageID(1)
	page := NewSlottedPage(pageID)

	assert.NotNil(t, page)
	assert.Equal(t, pageID, page.GetPageID())
	assert.Equal(t, common.PageTypeHeap, page.GetPageType())
	assert.Equal(t, common.InvalidLSN, page.GetLSN())
	assert.Equal(t, uint16(0), page.itemCount)

	// Lower should be right after page header
	expectedLower := uint16(config.PageHeaderSize)
	assert.Equal(t, expectedLower, page.lower)

	// Upper should start at special space offset
	expectedUpper := uint16(config.PageSpecialOffset)
	assert.Equal(t, expectedUpper, page.upper)

	// Free space should be the data area size
	expectedFreeSpace := uint16(config.PageDataSize)
	assert.Equal(t, expectedFreeSpace, page.GetFreeSpace())
}

// TestSlottedPageGetHeader tests getting header section.
func TestSlottedPageGetHeader(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))

	header := page.GetHeader()
	assert.Equal(t, config.PageHeaderSize, len(header))
}

// TestSlottedPageInsertTuple tests inserting tuples.
func TestSlottedPageInsertTuple(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))
	assert.NotNil(t, page)

	// Insert a tuple
	tuple1 := []byte("Hello, World!")
	slotId1, err := page.InsertTuple(tuple1)
	require.NoError(t, err)
	assert.Equal(t, common.SlotID(0), slotId1)
	assert.True(t, page.IsDirty())

	// Insert another tuple
	tuple2 := []byte("OakDB is awesome!")
	slotId2, err := page.InsertTuple(tuple2)
	require.NoError(t, err)
	assert.Equal(t, common.SlotID(1), slotId2)

	// Verify item count
	assert.Equal(t, uint16(2), page.itemCount)

	// Verify free space decreased
	assert.Less(t, page.GetFreeSpace(), uint16(config.PageDataSize))
}

// TestSlottedPageGetTuple tests retrieving tuples.
func TestSlottedPageGetTuple(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))

	// Insert tuples
	tuple1 := []byte("First tuple")
	tuple2 := []byte("Second tuple")
	tuple3 := []byte("Third tuple")

	slotID1, _ := page.InsertTuple(tuple1)
	slotID2, _ := page.InsertTuple(tuple2)
	slotID3, _ := page.InsertTuple(tuple3)

	// Retrieve tuples
	retrieved1, err := page.GetTuple(slotID1)
	require.NoError(t, err)
	assert.Equal(t, tuple1, retrieved1)

	retrieved2, err := page.GetTuple(slotID2)
	require.NoError(t, err)
	assert.Equal(t, tuple2, retrieved2)

	retrieved3, err := page.GetTuple(slotID3)
	require.NoError(t, err)
	assert.Equal(t, tuple3, retrieved3)
}

// TestSlottedPageGetTupleInvalidSlot tests getting tuple with invalid slot.
func TestSlottedPageGetTupleInvalidSlot(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))

	// Try to get tuple from invalid slot
	_, err := page.GetTuple(common.SlotID(99))
	assert.ErrorIs(t, err, common.ErrHeapInvalidSlot)
}

func TestSlottedPageDeleteTuple(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))
	assert.NotNil(t, page)

	// Insert a tuple
	tuple := []byte("Tuple to delete")
	slotId, _ := page.InsertTuple(tuple)

	// Verify tuple exists
	retrieved, err := page.GetTuple(slotId)
	require.NoError(t, err)
	assert.Equal(t, tuple, retrieved)

	// Delete the tuple
	err = page.DeleteTuple(slotId)
	require.NoError(t, err)

	// Try to get the deleted tuple
	_, err = page.GetTuple(slotId)
	assert.ErrorIs(t, err, common.ErrHeapTupleNotFound)

	// Verify line pointer is marked as dead
	lp := page.getLinePointer(slotId)
	assert.Equal(t, LP_DEAD, lp.Flags)

}

// TestSlottedPageDeleteInvalidSlot tests deleting with invalid slot.
func TestSlottedPageDeleteInvalidSlot(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))

	// Try to delete invalid slot
	err := page.DeleteTuple(common.SlotID(99))
	assert.ErrorIs(t, err, common.ErrHeapInvalidSlot)
}

// TestSlottedPageDeleteAlreadyDeleted tests deleting already deleted tuple.
func TestSlottedPageDeleteAlreadyDeleted(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))

	tuple := []byte("Delete twice")
	slotID, _ := page.InsertTuple(tuple)

	// Delete once
	err := page.DeleteTuple(slotID)
	require.NoError(t, err)

	// Try to delete again
	err = page.DeleteTuple(slotID)
	assert.ErrorIs(t, err, common.ErrHeapTupleNotFound)
}

// TestSlottedPageFreeSpaceTracking tests free space tracking.
func TestSlottedPageFreeSpaceTracking(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))

	initialFreeSpace := page.GetFreeSpace()
	assert.Equal(t, config.PageDataSize, int(initialFreeSpace))

	// Insert tuple
	tuple := []byte("Test tuple for free space")
	tupleLen := uint16(len(tuple))

	slotID, err := page.InsertTuple(tuple)
	require.NoError(t, err)

	// Free space should decrease by tuple size + line pointer size
	expectedFreeSpace := initialFreeSpace - tupleLen - config.LinePointerSize
	assert.Equal(t, expectedFreeSpace, page.GetFreeSpace())

	// Delete tuple
	err = page.DeleteTuple(slotID)
	require.NoError(t, err)

	// Free space should not increase (line pointer is dead but still occupies space until compaction)
	assert.Equal(t, expectedFreeSpace, page.GetFreeSpace())

}

// TestSlottedPagePageFull tests inserting when page is full.
func TestSlottedPagePageFull(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))

	// Create a large tuple that will fill most of the page
	largeTuple := make([]byte, config.PageDataSize-config.LinePointerSize-100)
	for i := range largeTuple {
		largeTuple[i] = byte(i % 256)
	}

	// Insert large tuple
	_, err := page.InsertTuple(largeTuple)
	require.NoError(t, err)

	// Try to insert another tuple (should fail - page full)
	anotherTuple := make([]byte, 200)
	_, err = page.InsertTuple(anotherTuple)
	assert.ErrorIs(t, err, common.ErrHeapPageFull)
}

// TestSlottedPageCompact tests page compaction.
func TestSlottedPageCompact(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))

	// Insert 5 tuples
	tuples := [][]byte{
		[]byte("Tuple 1"),
		[]byte("Tuple 2"),
		[]byte("Tuple 3"),
		[]byte("Tuple 4"),
		[]byte("Tuple 5"),
	}

	initialFreeSpace := page.GetFreeSpace()
	assert.Equal(t, config.PageDataSize, int(initialFreeSpace))

	slotIDs := make([]common.SlotID, len(tuples))
	for i, tuple := range tuples {
		slotID, err := page.InsertTuple(tuple)
		require.NoError(t, err)
		slotIDs[i] = slotID
	}

	// Delete tuples 1, 2, 4 (creates holes)
	page.DeleteTuple(slotIDs[1])
	page.DeleteTuple(slotIDs[2])
	page.DeleteTuple(slotIDs[4])

	fmt.Printf("\nLine pointers BEFORE compaction\n")
	for i := uint16(0); i < page.itemCount; i++ {
		lp := page.getLinePointer(common.SlotID(i))
		fmt.Printf("  Slot %d: Offset=%d, Length=%d, Flags=%d\n", i, lp.Offset, lp.Length, lp.Flags)
	}
	fmt.Printf("itemCount: %d, lower: %d, upper: %d, freeSpace: %d\n",
		page.itemCount, page.lower, page.upper, page.GetFreeSpace())

	freeSpaceBeforeCompact := page.GetFreeSpace()
	page.Compact()
	freeSpaceAfterCompact := page.GetFreeSpace()

	// Free space should increase after compaction
	assert.Greater(t, freeSpaceAfterCompact, freeSpaceBeforeCompact)

	// Free space should not have increased due to dead line pointers
	//expectedFreeSpace := initialFreeSpace - uint16(len(tuples[0])+len(tuples[3])) - 2*config.LinePointerSize
	//assert.Equal(t, expectedFreeSpace, freeSpaceAfterCompact)

	// Remaining tuples should still be retrievable
	retrieved0, err := page.GetTuple(slotIDs[0])
	require.NoError(t, err)
	assert.Equal(t, tuples[0], retrieved0)

	fmt.Printf("\nLine pointers AFTER compaction\n")
	for i := uint16(0); i < page.itemCount; i++ {
		lp := page.getLinePointer(common.SlotID(i))
		fmt.Printf("  Slot %d: Offset=%d, Length=%d, Flags=%d\n", i, lp.Offset, lp.Length, lp.Flags)
	}
	fmt.Printf("itemCount: %d, lower: %d, upper: %d, freeSpace: %d\n",
		page.itemCount, page.lower, page.upper, page.GetFreeSpace())

	retrieved3, err := page.GetTuple(slotIDs[3])
	require.NoError(t, err)
	assert.Equal(t, tuples[3], retrieved3)

	// New Inserts should reuse freed space

	tuples = [][]byte{
		[]byte("New Tuple After Compact 1"),
		[]byte("New Tuple After Compact 2"),
		[]byte("New Tuple After Compact 3"),
		[]byte("New Tuple After Compact 4"),
	}
	slots := []common.SlotID{1, 2, 4, 5} // Reuse deleted slots and one new slot

	for i, tuple := range tuples {
		slotID, err := page.InsertTuple(tuple)
		require.NoError(t, err)
		require.Equal(t, slots[i], slotID)

		retrieved, err := page.GetTuple(slotID)
		require.NoError(t, err)
		require.Equal(t, tuple, retrieved)
		fmt.Printf("New Tuple %d: %s\n", i, string(retrieved))
	}

	fmt.Printf("\nLine pointers AFTER compaction AND new Row:\n")
	for i := uint16(0); i < page.itemCount; i++ {
		lp := page.getLinePointer(common.SlotID(i))
		fmt.Printf("  Slot %d: Offset=%d, Length=%d, Flags=%d\n", i, lp.Offset, lp.Length, lp.Flags)
	}
	fmt.Printf("itemCount: %d, lower: %d, upper: %d, freeSpace: %d\n",
		page.itemCount, page.lower, page.upper, page.GetFreeSpace())
}

// TestSlottedPageMultipleInsertDelete tests complex insert/delete pattern.
func TestSlottedPageMultipleInsertDelete(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))

	// Insert 10 tuples
	for i := 0; i < 10; i++ {
		tuple := []byte(fmt.Sprintf("Tuple %d", i))
		_, err := page.InsertTuple(tuple)
		require.NoError(t, err)
	}

	assert.Equal(t, uint16(10), page.itemCount)

	// Delete every other tuple
	for i := 0; i < 10; i += 2 {
		err := page.DeleteTuple(common.SlotID(i))
		require.NoError(t, err)
	}

	// Verify odd-numbered tuples still exist
	for i := 1; i < 10; i += 2 {
		tuple, err := page.GetTuple(common.SlotID(i))
		require.NoError(t, err)
		expected := []byte(fmt.Sprintf("Tuple %d", i))
		assert.Equal(t, expected, tuple)
	}

	// Verify even-numbered tuples are dead
	for i := 0; i < 10; i += 2 {
		_, err := page.GetTuple(common.SlotID(i))
		assert.ErrorIs(t, err, common.ErrHeapTupleNotFound)
	}
}

// TestSlottedPageChecksumValid tests valid checksum.
func TestSlottedPageChecksumValid(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))
	page.InsertTuple([]byte("Test data"))

	// Marshal writes checksum
	data, err := page.Marshal()
	require.NoError(t, err)

	// Unmarshal verifies checksum
	page2 := &SlottedPage{}
	err = page2.Unmarshal(data)
	require.NoError(t, err)
}

// TestSlottedPageChecksumInvalid tests corrupted checksum detection.
func TestSlottedPageChecksumInvalid(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))
	page.InsertTuple([]byte("Test data"))

	// Marshal
	data, err := page.Marshal()
	require.NoError(t, err)

	// Corrupt the data (change a byte in the middle)
	data[100] ^= 0xFF

	// Unmarshal should fail checksum verification
	page2 := &SlottedPage{}
	err = page2.Unmarshal(data)
	assert.ErrorIs(t, err, common.ErrDiskChecksumMismatch)
}

// TestSlottedPageBoundaryConditions tests edge cases.
func TestSlottedPageBoundaryConditions(t *testing.T) {
	page := NewSlottedPage(common.PageID(1))

	// Insert empty tuple
	emptyTuple := []byte{}
	slotID, err := page.InsertTuple(emptyTuple)
	require.NoError(t, err)

	retrieved, err := page.GetTuple(slotID)
	require.NoError(t, err)
	assert.Equal(t, 0, len(retrieved))

	// Insert single byte tuple
	oneByte := []byte{0x42}
	slotID2, err := page.InsertTuple(oneByte)
	require.NoError(t, err)

	retrieved2, err := page.GetTuple(slotID2)
	require.NoError(t, err)
	assert.Equal(t, oneByte, retrieved2)
}

// ========================================
// Benchmarks
// ========================================

// BenchmarkSlottedPageInsert benchmarks tuple insertion.
func BenchmarkSlottedPageInsert(b *testing.B) {
	page := NewSlottedPage(common.PageID(1))
	tuple := []byte("Benchmark tuple data")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		page.InsertTuple(tuple)
		if page.GetFreeSpace() < 100 {
			page.Reset()
		}
	}
}

// BenchmarkSlottedPageGet benchmarks tuple retrieval.
func BenchmarkSlottedPageGet(b *testing.B) {
	page := NewSlottedPage(common.PageID(1))
	tuple := []byte("Benchmark tuple data")

	// Pre-populate page
	for i := 0; i < 100; i++ {
		page.InsertTuple(tuple)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		slotID := common.SlotID(i % 100)
		page.GetTuple(slotID)
	}
}

// BenchmarkSlottedPageMarshal benchmarks page serialization.
func BenchmarkSlottedPageMarshal(b *testing.B) {
	page := NewSlottedPage(common.PageID(1))
	tuple := []byte("Benchmark tuple data")

	// Pre-populate page
	for i := 0; i < 50; i++ {
		page.InsertTuple(tuple)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		page.Marshal()
	}
}
