package clog

import (
	"bytes"
	"io"
)

type memRW struct {
	data []byte
}

func newMemRW() *memRW {
	return &memRW{
		data: []byte{},
	}
}

func (m *memRW) ReadAt(p []byte, offset int64) (n int, err error) {
	if offset >= int64(len(m.data)) {
		return 0, io.EOF
	}
	n = copy(p, m.data[offset:])
	if n < len(p) {
		err = io.EOF
	}
	return
}

func (m *memRW) WriteAt(p []byte, offset int64) (n int, err error) {
	end := int(offset) + len(p)
	if end > len(m.data) {
		newData := make([]byte, end)
		copy(newData, m.data)
		m.data = newData
	}
	n = copy(m.data[offset:], p)
	return
}

func convertStringToBytes(s string) []byte {
	buf := new(bytes.Buffer)
	buf.WriteString(s)

	return buf.Bytes()
}
