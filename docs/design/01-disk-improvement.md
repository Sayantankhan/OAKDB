# Future Optimizations

## Page Allocator - B-Tree + Bitmap Hybrid

### Current Implementation (Phase 1)
- Simple bitmap allocator
- Good for databases up to ~10GB
- Located in: `pkg/disk/allocator/bitmap_allocator.go`

### Planned Optimization (Phase 4+)
Migrate to B-Tree + Bitmap hybrid (InnoDB-style):

**Architecture:**
- Bootstrap bitmap (pages 0-1023): Simple bitmap in meta page
- B-Tree extent allocator (pages 1024+): B-Tree of extents with bitmaps
- Each extent = 64 pages (512KB)

**Benefits:**
- O(log n) allocation instead of O(n)
- Better for large databases (>10GB)
- Efficient range allocation
- Scalable to TB-scale databases

**Dependencies:**
- Requires working B-Tree implementation (Phase 4)
- Requires extent-based allocation concept

**Implementation Plan:**
1. Build B-Tree for indexes (Phase 4)
2. Implement BTreeExtentAllocator using B-Tree
3. Implement HybridPageAllocator combining both
4. Migration path for existing databases

**Interface:**
The `PageAllocator` interface remains unchanged, allowing seamless swap.

### Status
- [ ] Phase 1: Bitmap implementation (IN PROGRESS)
- [ ] Phase 4: B-Tree implementation
- [ ] Phase 5: B-Tree extent allocator
- [ ] Phase 6: Hybrid allocator
- [ ] Phase 7: Migration tooling