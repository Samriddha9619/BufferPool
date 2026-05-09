package bufferpool

import "fmt"

type GoDBErrorCode int

const (
	DuplicateObjectError GoDBErrorCode = iota

	NoSuchObjectError

	DeadlockError

	LogClosedError

	LockNotFoundError
)

func (ec GoDBErrorCode) String() string {
	switch ec {
	case DuplicateObjectError:
		return "DuplicateObjectError"
	case NoSuchObjectError:
		return "NoSuchObjectError"
	case DeadlockError:
		return "DeadlockError"
	}
	return "unknown"
}

type GoDBError struct {
	Code      GoDBErrorCode
	ErrString string
}

func (e GoDBError) Error() string {
	return fmt.Sprintf("err: %s; msg: %s", e.Code.String(), e.ErrString)
}
