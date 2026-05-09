package bufferpool

import (
	"encoding/binary"
	"fmt"
	"math"
	"unsafe"
)

const (
	PageSize     int = 4096
	IntSize      int = 8
	StringLength int = 32
)

type Type int8

const (
	DefaultType Type = iota
	IntType
	StringType
)

func (t Type) Size() int {
	switch t {
	case IntType:
		return IntSize
	case StringType:
		return StringLength
	default:
		panic("unknown type")
	}
}

func (t Type) String() string {
	switch t {
	case IntType:
		return "int"
	case StringType:
		return "string"
	}
	return "unknown"
}

type ObjectID uint32

const InvalidObjectID ObjectID = 0

type PageID struct {
	Oid     ObjectID
	PageNum int32
}

const PageIDSize = 8

func (p *PageID) String() string {
	return fmt.Sprintf("Page(%d, %d)", p.Oid, p.PageNum)
}

func (p *PageID) IsNil() bool {
	return p.Oid == 0
}

func (p *PageID) WriteTo(data []byte) {
	if len(data) < PageIDSize {
		panic("buffer too small")
	}
	binary.LittleEndian.PutUint32(data, uint32(p.Oid))
	binary.LittleEndian.PutUint32(data[4:], uint32(p.PageNum))
}

func (p *PageID) LoadFrom(data []byte) {
	if len(data) < PageIDSize {
		panic("buffer too small")
	}
	p.Oid = ObjectID(binary.LittleEndian.Uint32(data))
	p.PageNum = int32(binary.LittleEndian.Uint32(data[4:]))
}

type RecordID struct {
	PageID
	Slot int32
}

const RecordIDSize = 12

func (r *RecordID) IsNil() bool {
	return r.PageID.IsNil()
}

func (r *RecordID) String() string {
	return fmt.Sprintf("rid(%s, %d)", r.PageID.String(), r.Slot)
}

func (r *RecordID) WriteTo(data []byte) {
	if len(data) < RecordIDSize {
		panic("buffer too small")
	}
	r.PageID.WriteTo(data)
	binary.LittleEndian.PutUint32(data[PageIDSize:], uint32(r.Slot))
}

func (r *RecordID) LoadFrom(data []byte) {
	if len(data) < RecordIDSize {
		panic("buffer too small")
	}
	r.PageID.LoadFrom(data)
	r.Slot = int32(binary.LittleEndian.Uint32(data[PageIDSize:]))
}

type TransactionID uint64

const InvalidTransactionID TransactionID = 0

type Value struct {
	t                Type
	safeString       bool
	null             bool
	underlyingInt    int64
	underlyingString string
}

func AsValue(t Type, source []byte) Value {
	val := Value{t: t}
	switch t {
	case IntType:
		val.underlyingInt = int64(binary.LittleEndian.Uint64(source))
		if val.underlyingInt == math.MinInt64 {
			val.null = true
		}
	case StringType:
		if source[0] == 0xFF {
			val.null = true
			val.safeString = true
		} else {
			Assert(len(source) >= StringLength, "string too short")
			realLen := StringLength
			for i := 0; i < StringLength; i++ {
				if source[i] == 0 {
					realLen = i
					break
				}
			}

			if realLen == 0 {
				val.underlyingString = ""
				val.safeString = true
			} else {
				val.underlyingString = unsafe.String(&source[0], realLen)
				val.safeString = false
			}
		}
	}
	return val
}

func (v Value) IsNil() bool {
	return v.t == DefaultType
}

func (v Value) Copy() Value {
	if v.t == StringType && !v.null && !v.safeString {
		safeStr := string([]byte(v.underlyingString))
		return Value{
			t:                StringType,
			underlyingString: safeStr,
			null:             false,
			safeString:       true,
		}
	}

	return v
}

func NewIntValue(v int64) Value {
	return Value{
		t:             IntType,
		underlyingInt: v,
		null:          false,
	}
}

func NewStringValue(v string) Value {
	if len(v) > StringLength {
		panic("string too long")
	}
	return Value{
		t:                StringType,
		underlyingString: v,
		null:             false,
		safeString:       true,
	}
}

func NewNullInt() Value {
	return Value{
		t:    IntType,
		null: true,
	}
}

func NewNullString() Value {
	return Value{
		t:          StringType,
		null:       true,
		safeString: true,
	}
}

func (v Value) Type() Type {
	return v.t
}

func (v Value) IsNull() bool {
	return v.null
}

func (v Value) IntValue() int64 {
	Assert(v.t == IntType, "type mismatch in IntValue")
	Assert(!v.null, "accessing value of NULL int")
	return v.underlyingInt
}

func (v Value) StringValue() string {
	Assert(v.t == StringType, "type mismatch in StringValue")
	Assert(!v.null, "accessing value of NULL string")
	return v.underlyingString
}

func (v Value) Increment() Value {
	Assert(!v.null, "incrementing NULL value")
	switch v.t {
	case IntType:
		Assert(v.underlyingInt < math.MaxInt64, "int overflow in Increment")
		return NewIntValue(v.underlyingInt + 1)
	case StringType:
		return NewStringValue(nextLexString(v.underlyingString))
	default:
		panic("unknown type")
	}
}

func (v Value) Decrement() Value {
	Assert(!v.null, "decrementing NULL value")
	switch v.t {
	case IntType:
		Assert(v.underlyingInt > math.MinInt64, "int underflow in Decrement")
		return NewIntValue(v.underlyingInt - 1)
	case StringType:
		return NewStringValue(prevLexString(v.underlyingString))
	default:
		panic("unknown type")
	}
}

func (v Value) SizeInBytes() int {
	return v.t.Size()
}

func (v Value) WriteTo(data []byte) {
	Assert(len(data) >= v.SizeInBytes(), "buffer too small")

	if v.null {

		switch v.t {
		case IntType:
			binary.LittleEndian.PutUint64(data, 0x8000000000000000)
		case StringType:
			data[0] = 0xFF
			for i := 1; i < StringLength; i++ {
				data[i] = 0
			}
		}
		return
	}

	switch v.t {
	case IntType:
		binary.LittleEndian.PutUint64(data, uint64(v.underlyingInt))
	case StringType:
		n := copy(data, v.underlyingString)
		for i := n; i < StringLength; i++ {
			data[i] = 0
		}
	}
}

func (v Value) Compare(other Value) int {
	Assert(v.t == other.t, "type mismatch in comparison")

	if v.null && other.null {
		return 0
	}
	if v.null {
		return -1
	}
	if other.null {
		return 1
	}

	switch v.t {
	case IntType:
		if v.underlyingInt < other.underlyingInt {
			return -1
		}
		if v.underlyingInt > other.underlyingInt {
			return 1
		}
		return 0
	case StringType:
		if v.underlyingString < other.underlyingString {
			return -1
		}
		if v.underlyingString > other.underlyingString {
			return 1
		}
		return 0
	}
	panic("unreachable")
}

func (v Value) String() string {
	if v.Type() == StringType {
		if v.IsNull() {
			return "NULL(string)"
		}
		return fmt.Sprintf("'%s'", v.StringValue())
	}
	if v.IsNull() {
		return "NULL(int)"
	}
	return fmt.Sprintf("%d", v.IntValue())
}

func nextLexString(s string) string {
	b := []byte(s)
	Assert(len(b) <= StringLength, "string too long")

	if len(b) < StringLength {
		return string(append(b, 0x00))
	}

	for i := len(b) - 1; i >= 0; i-- {
		if b[i] != 0xFF {
			b[i]++
			for j := i + 1; j < len(b); j++ {
				b[j] = 0x00
			}
			return string(b)
		}
	}

	panic("string overflow in Increment")
}

func prevLexString(s string) string {
	b := []byte(s)
	Assert(len(b) <= StringLength, "string too long")
	Assert(len(b) > 0, "string underflow in Decrement")

	if b[len(b)-1] == 0x00 {
		return string(b[:len(b)-1])
	}

	b[len(b)-1]--
	for len(b) < StringLength {
		b = append(b, 0xFF)
	}
	return string(b)
}
