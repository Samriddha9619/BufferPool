package bufferpool

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/puzpuzpuz/xsync/v3"
)

type DiskDBFile struct {
	file *os.File

	numPages atomic.Int32

	allocMu sync.Mutex
}

func NewDiskDBFile(file *os.File) (*DiskDBFile, error) {
	stat, err := file.Stat()
	if err != nil {
		return nil, err
	}

	numPages := int32(stat.Size() / int64(PageSize))

	dbFile := &DiskDBFile{
		file: file,
	}
	dbFile.numPages.Store(numPages)
	return dbFile, nil
}

func (f *DiskDBFile) AllocatePage(numPages int) (int, error) {
	Assert(numPages > 0, "cannot allocate negative number of pages")
	f.allocMu.Lock()
	defer f.allocMu.Unlock()

	currentPages := f.numPages.Load()
	newTotalPages := currentPages + int32(numPages)
	newSizeBytes := int64(newTotalPages) * int64(PageSize)

	if err := f.file.Truncate(newSizeBytes); err != nil {
		return 0, fmt.Errorf("failed to allocate pages: %w", err)
	}
	f.numPages.Store(newTotalPages)
	return int(currentPages), nil
}

func (f *DiskDBFile) ReadPage(pageNum int, frame []byte) error {
	Assert(len(frame) == PageSize, "buffer numBits must match PageSize")
	if int32(pageNum) >= f.numPages.Load() {
		return fmt.Errorf("read out of bounds: page %d does not exist (file has %d pages)", pageNum, f.numPages.Load())
	}

	offset := int64(pageNum) * int64(PageSize)
	_, err := f.file.ReadAt(frame, offset)

	if err != nil {
		return err
	}

	return nil
}

func (f *DiskDBFile) WritePage(pageNum int, frame []byte) error {
	Assert(len(frame) == PageSize, "buffer numBits must match PageSize")

	if int32(pageNum) >= f.numPages.Load() {
		return fmt.Errorf("write out of bounds: page %d does not exist", pageNum)
	}

	offset := int64(pageNum) * int64(PageSize)
	_, err := f.file.WriteAt(frame, offset)
	if err != nil {
		return err
	}
	return nil
}

func (f *DiskDBFile) Sync() error {
	return f.file.Sync()
}

func (f *DiskDBFile) Close() error {
	return f.file.Close()
}

func (f *DiskDBFile) NumPages() (int, error) {
	return int(f.numPages.Load()), nil
}

type DiskDBFileManager struct {
	rootPath  string
	fileCache *xsync.MapOf[ObjectID, DBFile]
}

func NewDiskStorageManager(rootPath string) *DiskDBFileManager {
	return &DiskDBFileManager{
		rootPath:  rootPath,
		fileCache: xsync.NewMapOf[ObjectID, DBFile](),
	}
}

func (dsm *DiskDBFileManager) GetDBFile(oid ObjectID) (DBFile, error) {
	if file, ok := dsm.fileCache.Load(oid); ok {
		return file, nil
	}

	path := filepath.Join(dsm.rootPath, fmt.Sprintf("dbo_%d.dat", oid))
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0666)
	if err != nil {
		return nil, err
	}
	newDBFile, err := NewDiskDBFile(f)
	if err != nil {
		_ = f.Close()
		return nil, err
	}

	actualFile, loaded := dsm.fileCache.LoadOrStore(oid, newDBFile)
	if loaded {

		_ = newDBFile.Close()
		return actualFile, nil
	}

	return newDBFile, nil
}

func (dsm *DiskDBFileManager) DeleteDBFile(oid ObjectID) error {
	file, loaded := dsm.fileCache.LoadAndDelete(oid)
	if loaded {
		if err := file.Close(); err != nil {

			fmt.Printf("Failed to close DB file %d when deleting: %v, proceeding with deletion\n", oid, err)
		}
	}

	path := filepath.Join(dsm.rootPath, fmt.Sprintf("dbo_%d.dat", oid))
	return os.Remove(path)
}

type StatsDBFile struct {
	DBFile
	ReadCnt, WriteCnt atomic.Int64
}

func (f *StatsDBFile) ReadPage(pageNum int, frame []byte) error {
	f.ReadCnt.Add(1)
	return f.DBFile.ReadPage(pageNum, frame)
}

func (f *StatsDBFile) WritePage(pageNum int, frame []byte) error {
	f.WriteCnt.Add(1)
	return f.DBFile.WritePage(pageNum, frame)
}

type StatsDBFileManager struct {
	Inner DBFileManager
	Files *xsync.MapOf[ObjectID, *StatsDBFile]
}

func (m *StatsDBFileManager) GetDBFile(oid ObjectID) (DBFile, error) {
	if f, ok := m.Files.Load(oid); ok {
		return f, nil
	}
	realFile, err := m.Inner.GetDBFile(oid)
	if err != nil {
		return nil, err
	}
	statsFile := &StatsDBFile{DBFile: realFile}
	actual, _ := m.Files.LoadOrStore(oid, statsFile)
	return actual, nil
}

func (m *StatsDBFileManager) DeleteDBFile(oid ObjectID) error {
	m.Files.Delete(oid)
	return m.Inner.DeleteDBFile(oid)
}
