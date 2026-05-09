package bufferpool

import (
	"container/list"
	"sync"
)

type PageFrame struct {
	Bytes [PageSize]byte

	PageLatch sync.RWMutex

	pageID    PageID
	pinCount  int32
	isDirty   bool
	metaLatch sync.Mutex
	lruElem   *list.Element
}
