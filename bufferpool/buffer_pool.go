package bufferpool

import (
	"container/list"
	"github.com/puzpuzpuz/xsync/v3"
	"runtime"
	"sync"
)

type BufferPool struct {
	storageManager DBFileManager
	frames         []*PageFrame
	pageTable      *xsync.MapOf[PageID, *PageFrame]
	poolLatch      sync.Mutex
	lruList        *list.List
	lruMutex       sync.Mutex
}

func NewBufferPool(numPages int, storageManager DBFileManager) *BufferPool {
	bp := &BufferPool{
		storageManager: storageManager,
		frames:         make([]*PageFrame, numPages),
		pageTable:      xsync.NewMapOf[PageID, *PageFrame](),
		lruList:        list.New(),
	}
	for i := 0; i < numPages; i++ {
		frame := &PageFrame{}
		bp.frames[i] = frame
		frame.lruElem = bp.lruList.PushFront(frame)
	}
	return bp
}

func (bp *BufferPool) StorageManager() DBFileManager {
	return bp.storageManager
}

func (bp *BufferPool) GetPage(pageID PageID) (*PageFrame, error) {
	for {
		if frame, ok := bp.pageTable.Load(pageID); ok {
			frame.metaLatch.Lock()
			if frame.pageID == pageID {
				wasUnpinned := frame.pinCount == 0
				frame.pinCount++
				frame.metaLatch.Unlock()
				
				if wasUnpinned {
					bp.lruMutex.Lock()
					if frame.lruElem != nil {
						bp.lruList.Remove(frame.lruElem)
						frame.lruElem = nil
					}
					bp.lruMutex.Unlock()
				}
				return frame, nil
			}
			frame.metaLatch.Unlock()
			continue
		}

		bp.poolLatch.Lock()

		if frame, ok := bp.pageTable.Load(pageID); ok {
			bp.poolLatch.Unlock()
			frame.metaLatch.Lock()
			if frame.pageID == pageID {
				wasUnpinned := frame.pinCount == 0
				frame.pinCount++
				frame.metaLatch.Unlock()
				if wasUnpinned {
					bp.lruMutex.Lock()
					if frame.lruElem != nil {
						bp.lruList.Remove(frame.lruElem)
						frame.lruElem = nil
					}
					bp.lruMutex.Unlock()
				}
				return frame, nil
			}
			frame.metaLatch.Unlock()
			continue
		}

		var victim *PageFrame
		bp.lruMutex.Lock()
		for e := bp.lruList.Back(); e != nil; e = e.Prev() {
			frame := e.Value.(*PageFrame)
			
			if frame.metaLatch.TryLock() {
				if frame.pinCount == 0 {
					victim = frame
					bp.lruList.Remove(e)
					frame.lruElem = nil
					break
				}
				frame.metaLatch.Unlock()
			}
		}
		bp.lruMutex.Unlock()

		if victim == nil {
			bp.poolLatch.Unlock()
			runtime.Gosched()
			continue
		}

		oldPageID := victim.pageID
		victim.pinCount = 1
		victim.pageID = pageID
		bp.pageTable.Store(pageID, victim)

		bp.poolLatch.Unlock()

		if victim.isDirty {
			dbFile, err := bp.storageManager.GetDBFile(oldPageID.Oid)
			if err != nil {
				bp.pageTable.Delete(pageID)
				bp.pageTable.Delete(oldPageID)
				victim.pinCount = 0
				victim.pageID = PageID{}
				
				bp.lruMutex.Lock()
				victim.lruElem = bp.lruList.PushFront(victim)
				bp.lruMutex.Unlock()
				
				victim.metaLatch.Unlock()
				return nil, err
			}
			err = dbFile.WritePage(int(oldPageID.PageNum), victim.Bytes[:])
			if err != nil {
				bp.pageTable.Delete(pageID)
				bp.pageTable.Delete(oldPageID)
				victim.pinCount = 0
				victim.pageID = PageID{}
				
				bp.lruMutex.Lock()
				victim.lruElem = bp.lruList.PushFront(victim)
				bp.lruMutex.Unlock()
				
				victim.metaLatch.Unlock()
				return nil, err
			}
			victim.isDirty = false
		}

		if oldPageID.Oid != 0 {
			bp.pageTable.Delete(oldPageID)
		}

		dbFile, err := bp.storageManager.GetDBFile(pageID.Oid)
		if err != nil {
			bp.pageTable.Delete(pageID)
			victim.pinCount = 0
			victim.pageID = PageID{}
			
			bp.lruMutex.Lock()
			victim.lruElem = bp.lruList.PushFront(victim)
			bp.lruMutex.Unlock()
			
			victim.metaLatch.Unlock()
			return nil, err
		}
		err = dbFile.ReadPage(int(pageID.PageNum), victim.Bytes[:])
		if err != nil {
			bp.pageTable.Delete(pageID)
			victim.pinCount = 0
			victim.pageID = PageID{}
			
			bp.lruMutex.Lock()
			victim.lruElem = bp.lruList.PushFront(victim)
			bp.lruMutex.Unlock()
			
			victim.metaLatch.Unlock()
			return nil, err
		}

		victim.metaLatch.Unlock()
		return victim, nil
	}
}

func (bp *BufferPool) UnpinPage(frame *PageFrame, setDirty bool) {
	frame.metaLatch.Lock()
	if frame.pinCount != 0 {
		frame.pinCount--
	}
	if setDirty {
		frame.isDirty = true
	}
	isUnpinned := frame.pinCount == 0
	frame.metaLatch.Unlock()

	if isUnpinned {
		bp.lruMutex.Lock()
		if frame.lruElem == nil {
			frame.lruElem = bp.lruList.PushFront(frame)
		}
		bp.lruMutex.Unlock()
	}
}

func (bp *BufferPool) flushFrame(frame *PageFrame) error {
	if !frame.isDirty {
		return nil
	}
	dbFile, err := bp.storageManager.GetDBFile(frame.pageID.Oid)
	if err != nil {
		return err
	}
	err = dbFile.WritePage(int(frame.pageID.PageNum), frame.Bytes[:])
	if err != nil {
		return err
	}
	frame.isDirty = false
	return nil
}

func (bp *BufferPool) FlushAllPages() error {
	for i := 0; i < len(bp.frames); i++ {
		frame := bp.frames[i]
		frame.metaLatch.Lock()
		err := bp.flushFrame(frame)
		if err != nil {
			frame.metaLatch.Unlock()
			return err
		}
		frame.metaLatch.Unlock()
	}
	return nil
}
