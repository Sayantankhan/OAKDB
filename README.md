# OakDB

> Strong foundations for your data

OakDB is a production-grade SQL storage engine built with Go, featuring MVCC, WAL, and comprehensive crash recovery.

## Features

- 🌳 **Durable**: Write-Ahead Logging with Point-in-Time Recovery
- ⚡ **Fast**: Group commit, efficient buffer pool with Clock/LRU-K eviction
- 🔒 **Safe**: ACID transactions with Snapshot Isolation (MVCC)
- 📊 **Observable**: Prometheus metrics, structured logging with zerolog
- 🛠️ **Production-ready**: Comprehensive testing and benchmarks

## Architecture

OakDB implements a layered storage engine architecture:

- **Disk Layer**: 8KB page-based I/O with checksumming
- **Buffer Pool**: In-memory page cache with Clock/LRU-K replacement
- **WAL**: Physiological logging with compression (ZSTD)
- **Recovery**: ARIES-style crash recovery with checkpointing
- **Heap Storage**: Slotted pages with Free Space Map (FSM)
- **Index**: B+ Tree with MVCC-aware visibility
- **Transactions**: Snapshot Isolation with delta-chain versioning
- **Lock Manager**: Multi-version 2PL with deadlock detection
- **VACUUM**: Index-guided garbage collection

## Documentation

- [Architecture Overview](docs/architecture.md)
- [Design Documents](docs/design/)
- [API Reference](docs/api/)

## Project Status

🚧 **Under Active Development** 🚧

OakDB is currently in development. This is a learning and production-grade implementation project.

## License

[To be determined]

---

**Built with ❤️ and Go**
