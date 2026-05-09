package bufferpool

type DBFile interface {
	AllocatePage(numPages int) (int, error)

	ReadPage(pageNum int, frame []byte) error

	WritePage(pageNum int, frame []byte) error

	Sync() error

	Close() error

	NumPages() (int, error)
}

type DBFileManager interface {
	GetDBFile(oid ObjectID) (DBFile, error)

	DeleteDBFile(oid ObjectID) error
}
