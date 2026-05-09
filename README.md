# Buffer Pool Manager in Go

A robust, thread-safe implementation of a database buffer pool manager written in Go.

This project implements the core caching layer of a database system, designed to manage the reading and writing of database pages between the underlying Disk File Manager and memory. It acts as a central cache to keep "hot" pages in memory, selectively evicting them to disk when the pool reaches its fixed capacity.

## Features Implemented
* **Thread-Safe Concurrency**: Highly concurrent page access utilizing fine-grained latching (page-level read/write locks) instead of a single global lock.
* **Buffer Replacement Policy**: Efficient clock-based eviction algorithm to find and swap out unpinned victim pages.
* **Pinning & Dirty Tracking**: Reference counting and dirty-page tracking to ensure active pages are never evicted and modified pages are safely flushed to disk.
* **Disk I/O Management**: Seamless integration with a DBFileManager for lazy-loading pages from persistent storage and flushing them back.

## Testing & Acknowledgements
This implementation was rigorously verified and tested against the comprehensive test suite provided by the MIT DSG GoDB training assignment.

The test suite validates complex scenarios including disk I/O concurrency, eviction liveness, lost updates prevention, eviction storms, and scan resistance. I would like to acknowledge and thank MIT DSG for providing the excellent testing framework and scenarios that made validating this implementation possible.

## Repository
You can find the full project and test suite here:  
[MIT-DB-Class/GoDB-lab-s26](https://github.com/MIT-DB-Class/GoDB-lab-s26)
