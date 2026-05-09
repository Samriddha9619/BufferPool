package bufferpool

import "fmt"

func Align8(n int) int {
	return (n + 7) &^ 7
}

func AlignedTo8(n int) bool {
	return n%8 == 0
}

func Assert(cond bool, format string, args ...any) {
	if !cond {
		panic(fmt.Sprintf(format, args...))
	}
}

const (
	offset64 = 14695981039346656037
	prime64  = 1099511628211
)

func Hash(data []byte) uint64 {

	var h uint64 = offset64
	for _, b := range data {
		h ^= uint64(b)
		h *= prime64
	}
	return h
}
