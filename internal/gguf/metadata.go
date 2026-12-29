// Package gguf reads the metadata header of GGUF model files. It never touches
// tensor data, so inspecting a multi-gigabyte model stays cheap.
package gguf

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

const (
	typeUint8 uint32 = iota
	typeInt8
	typeUint16
	typeInt16
	typeUint32
	typeInt32
	typeFloat32
	typeBool
	typeString
	typeArray
	typeUint64
	typeInt64
	typeFloat64
)

const (
	maxStringLen = 64 << 20
	maxKeyCount  = 1 << 20
	// Per-layer arrays are short. Longer ones are tokenizer tables, which are
	// skipped instead of being held in memory.
	maxKeptArray = 4096
)

// Metadata holds the numeric, boolean and string header values of a model.
// Numbers and booleans are stored as int64 (true is 1); floats are dropped.
type Metadata struct {
	ints    map[string]int64
	arrays  map[string][]int64
	strings map[string]string
}

// ReadFile reads the metadata header of the GGUF file at path.
func ReadFile(path string) (*Metadata, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("gguf: %w", err)
	}
	defer f.Close()
	return Read(f)
}

// Read parses a GGUF v2 or v3 metadata header.
func Read(r io.Reader) (*Metadata, error) {
	d := &decoder{r: bufio.NewReaderSize(r, 1<<20)}
	if magic := d.bytes(4); d.err == nil && string(magic) != "GGUF" {
		return nil, errors.New("gguf: not a GGUF file")
	}
	version := d.uint(4)
	if d.err == nil && version != 2 && version != 3 {
		return nil, fmt.Errorf("gguf: unsupported version %d", version)
	}
	d.uint(8) // tensor count
	count := d.uint(8)
	if d.err == nil && count > maxKeyCount {
		return nil, fmt.Errorf("gguf: implausible metadata count %d", count)
	}

	m := &Metadata{ints: map[string]int64{}, arrays: map[string][]int64{}, strings: map[string]string{}}
	for i := uint64(0); i < count && d.err == nil; i++ {
		key := d.string()
		switch typ := uint32(d.uint(4)); typ {
		case typeString:
			m.strings[key] = d.string()
		case typeArray:
			if values, ok := d.array(); ok {
				m.arrays[key] = values
			}
		default:
			if v, ok := d.scalar(typ); ok {
				m.ints[key] = v
			}
		}
	}
	if d.err != nil {
		return nil, fmt.Errorf("gguf: read metadata: %w", d.err)
	}
	return m, nil
}

// decoder keeps the first error, so callers can check it once.
type decoder struct {
	r   *bufio.Reader
	err error
}

func (d *decoder) bytes(n int) []byte {
	buf := make([]byte, n)
	if d.err == nil {
		_, d.err = io.ReadFull(d.r, buf)
	}
	return buf
}

func (d *decoder) uint(size int) uint64 {
	var buf [8]byte
	if d.err == nil {
		_, d.err = io.ReadFull(d.r, buf[:size])
	}
	return binary.LittleEndian.Uint64(buf[:])
}

func (d *decoder) skip(n uint64) {
	if d.err != nil {
		return
	}
	if n > math.MaxInt64 {
		d.err = errors.New("implausible length")
		return
	}
	_, d.err = io.CopyN(io.Discard, d.r, int64(n))
}

func (d *decoder) string() string {
	n := d.uint(8)
	if d.err == nil && n > maxStringLen {
		d.err = fmt.Errorf("implausible string length %d", n)
	}
	if d.err != nil {
		return ""
	}
	return string(d.bytes(int(n)))
}

// scalar reads one fixed-size value. ok is false for floats, which are consumed
// but not kept.
func (d *decoder) scalar(typ uint32) (v int64, ok bool) {
	size := scalarSize(typ)
	if size == 0 {
		if d.err == nil {
			d.err = fmt.Errorf("unknown value type %d", typ)
		}
		return 0, false
	}
	u := d.uint(size)
	switch typ {
	case typeFloat32, typeFloat64:
		return 0, false
	case typeInt8:
		return int64(int8(u)), true
	case typeInt16:
		return int64(int16(u)), true
	case typeInt32:
		return int64(int32(u)), true
	default:
		return int64(u), true
	}
}

func (d *decoder) array() ([]int64, bool) {
	typ := uint32(d.uint(4))
	n := d.uint(8)
	if d.err != nil {
		return nil, false
	}
	if typ == typeString {
		for i := uint64(0); i < n && d.err == nil; i++ {
			d.skip(d.uint(8))
		}
		return nil, false
	}
	size := scalarSize(typ)
	if size == 0 {
		d.err = fmt.Errorf("unsupported array type %d", typ)
		return nil, false
	}
	if n > maxKeptArray || typ == typeFloat32 || typ == typeFloat64 {
		if n > math.MaxInt64/8 {
			d.err = fmt.Errorf("implausible array length %d", n)
			return nil, false
		}
		d.skip(n * uint64(size))
		return nil, false
	}
	values := make([]int64, n)
	for i := range values {
		values[i], _ = d.scalar(typ)
	}
	return values, d.err == nil
}

func scalarSize(typ uint32) int {
	switch typ {
	case typeUint8, typeInt8, typeBool:
		return 1
	case typeUint16, typeInt16:
		return 2
	case typeUint32, typeInt32, typeFloat32:
		return 4
	case typeUint64, typeInt64, typeFloat64:
		return 8
	default:
		return 0
	}
}
