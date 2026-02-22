# Disk Layer

The Disk Layer is the foundation of OakDB's storage engine. It manages physical page storage, allocation, and I/O operations.

## Architecture

```
┌─────────────────────────────────────────────┐
│           Upper Layers                       │
│     (Heap, Index, Transactions)             │
└─────────────────────────────────────────────┘
                    ↓
┌─────────────────────────────────────────────┐
│          Buffer Pool Manager                 │
│      (Phase 1.5 - Not Yet Implemented)      │
└─────────────────────────────────────────────┘
                    ↓
┌─────────────────────────────────────────────┐
│           Disk Manager                       │
│  - File I/O (read/write pages)              │
│  - Direct I/O support                        │
│  - Checksum verification                     │
│  - Meta page management                      │
└─────────────────────────────────────────────┘
                    ↓
┌─────────────────────────────────────────────┐
│          Page Allocator                      │
│  - Multi-level bitmap (2-level)             │
│  - Free page tracking                        │
│  - Fast allocation (O(n/64) with CLZ)       │
└─────────────────────────────────────────────┘
                    ↓
┌─────────────────────────────────────────────┐
│             Page Structures                  │
│  - Page interface (8KB pages)               │
│  - SlottedPage (heap storage)               │
│  - MetaPage (database metadata)             │
└─────────────────────────────────────────────┘
                    ↓
                Disk Storage
```

## Components

### 1. Page Interface (`page/page.go`)

Defines the contract that all page types must implement.

**Key Operations:**
- `GetPageID()` / `SetPageID()` - Page identification
- `GetLSN()` / `SetLSN()` - WAL integration
- `GetPageType()` - Heap, Index, Meta, FSM
- `Marshal()` / `Unmarshal()` - Serialization
- `ComputeChecksum()` / `VerifyChecksum()` - Data integrity
- `GetData()` / `GetHeader()` / `GetSpecial()` - Raw access

**Page Structure (8KB):**
```
┌──────────────┬───────────────┬────────────┬──────────┬─────┐
│ Page Header  │ Type-Specific │   Data     │ Special  │ CRC │
│  (24 bytes)  │   (varies)    │ (variable) │(24 bytes)│ (4) │
└──────────────┴───────────────┴────────────┴──────────┴─────┘
 0            24                            8164       8188  8192
```

### 2. Slotted Page (`page/slotted_page.go`)

Heap page implementation using slotted page format for variable-length tuples.

**Features:**
- Variable-length tuple storage
- Line pointer array for indirection
- Automatic compaction
- Free space tracking
- Supports tuple updates with redirection

**Layout:**
```
┌──────────────┬───────────────┬────────────┬──────────┬──────────┬─────┐
│ Page Header  │ Line Pointers │   Free     │  Tuples  │ Special  │ CRC │
│   (24 bytes) │  (grows →)    │   Space    │ (← grows)│(24 bytes)│ (4) │
└──────────────┴───────────────┴────────────┴──────────┴──────────┴─────┘
```

**Performance:**
```
Benchmark Results (Apple M1):
- Insert: 391 ns/op, 0 allocs
- Get:     22 ns/op,  1 alloc (24 bytes)
- Marshal: 1773 ns/op, 1 alloc (8192 bytes)
```

### 3. Page Allocator (`allocator/bitmap_allocator.go`)

Multi-level bitmap allocator for efficient free page tracking.

**Design: Two-Level Bitmap**
```
Level 0 (Summary): 1 bit per 64 pages (block)
Level 1 (Detail):  1 bit per page

Allocation Speed:
- Best case:  O(1) - free page in first block
- Worst case: O(n/64) - scan all blocks
- Average:    O(n/128) - scan half blocks
```

**Features:**
- CLZ (Count Leading Zeros) optimization using `bits.TrailingZeros64`
- Thread-safe (mutex-protected)
- Dynamic growth support
- System page reservation (Page 0 for metadata)

**Scalability:**
```
Database Size | Pages     | Summary Size | Lookup Speed
--------------|-----------|--------------|-------------
32MB          | 4,096     | 1 uint64     | ~1 check
1GB           | 131,072   | 32 uint64s   | ~32 checks
10GB          | 1,310,720 | 320 uint64s  | ~320 checks
100GB         | 13,107,200| 3,200 uint64s| ~3,200 checks
```

**Future Optimization (Phase 6):**
- Migrate to B-Tree + Bitmap hybrid (InnoDB-style)
- Support for extent-based allocation
- Better scalability for TB+ databases

### 4. Disk Manager (`disk_manager.go`)

Manages file I/O operations and page persistence.

**Responsibilities:**
- File management (create, open, close)
- Page I/O (read, write with checksums)
- Direct I/O support (bypass OS cache)
- Meta page auto-save (allocator state)
- File growth and sync operations

**File Structure:**
```
Database File (oakdb.dat):

Offset 0:      Meta Page (Page 0)
Offset 8192:   Page 1
Offset 16384:  Page 2
...
Offset (PageID * 8192): Page N
```

**Direct I/O:**
```
Benefits:
- Avoids double-caching (OS cache + Buffer Pool)
- Predictable performance
- Better control over I/O

Requirements:
- 4KB-aligned buffers
- 4KB-aligned file offsets
- Read/write sizes in multiples of alignment
```

**Meta Page Management (Hybrid Approach):**
- Disk Manager auto-loads allocator state on Open
- Disk Manager auto-saves allocator state on Close
- Upper layers can still read/write meta page for their data

### 5. Meta Page (`meta_page.go`)

Page 0 stores database metadata and allocator state.

**Contents:**
```
- Magic Number:      0x4F414B44 ("OAKD")
- Version:           Database format version
- Page Size:         8192
- Total Pages:       Database size
- Allocator State:   Serialized bitmap
- Last Checkpoint:   LSN (for WAL recovery)
```

## Design Decisions

### Page Size: 8KB

**Why 8KB?**
- PostgreSQL default (proven at scale)
- Good balance between I/O efficiency and memory usage
- Aligns well with OS page size (typically 4KB)
- With 8KB pages: 1GB = 131,072 pages (manageable)

**Trade-offs:**
- Larger pages (16KB): Better for sequential scans, worse for random access
- Smaller pages (4KB): Better for random access, more metadata overhead

### Two-Level Bitmap (Now) → B-Tree Hybrid (Future)

**Current: Two-Level Bitmap**
- Simple, fast, production-ready
- Good for databases up to ~100GB
- O(n/64) allocation speed

**Future: B-Tree + Bitmap Hybrid**
- Bootstrap bitmap for pages 0-1023
- B-Tree tracks extents (groups of 64 pages)
- Bitmap within each extent
- O(log n) allocation speed
- Scales to TB+ databases

**Why not more bitmap levels?**
- B-Tree provides better scalability
- Proven approach (InnoDB, Oracle use this)
- Can track extent ranges efficiently

### Direct I/O: Enabled from Start

**Why Direct I/O now?**
- Avoid double-caching (OS cache + our Buffer Pool)
- Better for production databases
- Predictable performance

**Implementation:**
- Use `syscall.O_DIRECT` flag
- 4KB-aligned buffers via `AlignedAlloc`
- Page size (8KB) is already aligned

### Meta Page: Hybrid Management

**Disk Manager Auto-Handles:**
- Allocator state persistence
- Database file validation (magic number)
- Version compatibility checks

**Upper Layers Control:**
- WAL checkpoint LSN
- Root page IDs for tables/indexes
- Application-specific metadata

## File Organization

```
pkg/disk/
├── README.md                    # This file
│
├── page/                        # Page structures
│   ├── page.go                  # Page interface
│   ├── slotted_page.go          # Heap page implementation
│   └── slotted_page_test.go     # Tests
│
├── allocator/                   # Page allocation
│   ├── page_allocator.go        # Interface
│   ├── bitmap_allocator.go      # Multi-level bitmap
│   └── bitmap_allocator_test.go # Tests
│
├── disk_manager.go              # File I/O
├── disk_manager_test.go         # Tests
```

## Usage Example

```go
// Create database
allocator := allocator.NewBitmapAllocator(0)
diskMgr, err := NewDiskManager("mydb.dat", allocator)
if err != nil {
    panic(err)
}
defer diskMgr.Close()

// Allocate a page
pageID, err := diskMgr.AllocatePage()
if err != nil {
    panic(err)
}

// Create a slotted page
slottedPage := page.NewSlottedPage(pageID)

// Insert a tuple
tupleData := []byte("Hello, OakDB!")
slotID, err := slottedPage.InsertTuple(tupleData)
if err != nil {
    panic(err)
}

// Write page to disk
err = diskMgr.WritePage(pageID, slottedPage)
if err != nil {
    panic(err)
}

// Sync to ensure durability
err = diskMgr.Sync()
if err != nil {
    panic(err)
}

// Later: Read page from disk
readPage, err := diskMgr.ReadPage(pageID)
if err != nil {
    panic(err)
}

// Verify checksum
err = readPage.VerifyChecksum()
if err != nil {
    panic(err) // Data corruption!
}

// Get tuple back
tuple, err := readPage.(*page.SlottedPage).GetTuple(slotID)
fmt.Println(string(tuple)) // "Hello, OakDB!"
```

## Testing

Run all disk layer tests:
```bash
go test ./pkg/disk/...
```

Run with race detector:
```bash
go test -race ./pkg/disk/...
```

Run benchmarks:
```bash
go test -bench=. ./pkg/disk/page/
go test -bench=. ./pkg/disk/allocator/
```

Generate coverage report:
```bash
go test -coverprofile=coverage.out ./pkg/disk/...
go tool cover -html=coverage.out
```

## Performance Characteristics

| Operation | Complexity | Notes |
|-----------|-----------|-------|
| Page Allocation | O(n/64) | Multi-level bitmap with CLZ |
| Page Free | O(1) | Direct bitmap update |
| Page Read | O(1) | Direct file offset calculation |
| Page Write | O(1) | Direct file offset calculation |
| Checksum Verify | O(n) | CRC32 over 8KB page |
| Slotted Insert | O(n) | Scan for free slot |
| Slotted Get | O(1) | Direct slot access |

## Future Enhancements

### Phase 1.5: Buffer Pool
- In-memory page cache
- Clock or LRU-K eviction policy
- Pin/unpin mechanism
- Dirty page tracking

### Phase 2: WAL Integration
- Write-Ahead Logging
- Physiological logging
- ARIES recovery
- Group commit

### Phase 6: B-Tree Allocator
- Extent-based allocation
- B-Tree tracking of free extents
- Bitmap within extents
- Better scalability (TB+ databases)

### Future Optimizations
- Asynchronous I/O (io_uring on Linux)
- Page compression
- Transparent page encryption
- Multi-segment files (for FS limits)

## References

- PostgreSQL Internals: [https://www.interdb.jp/pg/](https://www.interdb.jp/pg/)
- MySQL InnoDB: [https://dev.mysql.com/doc/internals/en/innodb.html](https://dev.mysql.com/doc/internals/en/innodb.html)
- Database Internals (Book by Alex Petrov)
- ARIES Recovery Algorithm: [https://cs.stanford.edu/people/chrismre/cs345/rl/aries.pdf](https://cs.stanford.edu/people/chrismre/cs345/rl/aries.pdf)
