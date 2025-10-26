package clog

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// segment represents a contiguous chunk of a log file that
// represents a portion of the total log history.
type segment struct {
	// startOffset is the base offset of the segment and thus does not change once assigned.
	startOffset int64
	// runningOffset is a monotouous increasing offset starting from the startOffset and is assigned
	// for every new record that is appended to the segment.
	runningOffset int64
	// recordIndex is an index used to map the offset of a record to its starting byte position in the
	// segment.
	recordIndex []segmentRecordIndexEntry
	// file is the actual segment file.
	file logReadWriter
	// byteOrder is the byte order that is used to store the bytes in file, the default is Little Endian.
	byteOrder binary.ByteOrder
}

// newSegment creates a new segment, by default the byte order is Little Endian.
// Also, the startOffset and runningOffset are set to the same offset value.
// recordIndex is initialized as an empty slice of record index entries.
func newSegment(file logReadWriter, offset int64) (*segment, error) {
	return &segment{
		startOffset:   offset,
		runningOffset: offset,
		recordIndex:   []segmentRecordIndexEntry{},
		file:          file,
		byteOrder:     binary.LittleEndian,
	}, nil
}

// writeRecordToBuffer accepts a buffer and a record as arguments and
// writes the content of the record to the buffer.
func (s *segment) writeRecordToBuffer(buf *bytes.Buffer, r *record) error {
	if err := binary.Write(buf, s.byteOrder, r.timestamp); err != nil {
		return err
	}
	if err := binary.Write(buf, s.byteOrder, r.metadata); err != nil {
		return err
	}
	_, err := buf.Write(r.payload)
	if err != nil {
		return err
	}

	return nil
}

// determineWriteBytePosition is used to determine the next byte position
// at which the new record data can be written/appended to.
func (s *segment) determineWriteBytePosition() (int64, error) {
	var newBytePosition int64
	if len(s.recordIndex) == 0 {
		return 0, nil
	}

	lastIndexEntry := s.recordIndex[len(s.recordIndex)-1]
	lastRecordBytePosition := lastIndexEntry.position

	headerSize := getRecordHeaderSize()
	headerBuf := make([]byte, headerSize)
	_, err := s.file.ReadAt(headerBuf, lastRecordBytePosition)
	if err != nil {
		return newBytePosition, err
	}

	psbp, pebp := getBytePositionOfPayloadLength()
	payloadLen := int(s.byteOrder.Uint64(headerBuf[psbp:pebp]))
	fullRecordSize := headerSize + payloadLen
	newBytePosition = lastRecordBytePosition + int64(fullRecordSize) + 1

	return newBytePosition, nil
}

// append is used to append a new record to the end of the segment. Also,
// a new segment record index entry is created, as well as the runningOffset
// is increased.
func (s *segment) append(r *record) error {
	buf := new(bytes.Buffer)
	if err := s.writeRecordToBuffer(buf, r); err != nil {
		return fmt.Errorf("could not write record to buffer: %w", err)
	}

	bytePos, err := s.determineWriteBytePosition()
	if err != nil {
		return fmt.Errorf("could not determine byte position: %w", err)
	}

	rBytes := buf.Bytes()
	_, err = s.file.WriteAt(rBytes, bytePos)
	if err != nil {
		return fmt.Errorf("could not write record at byte position: %w", err)
	}

	srie := segmentRecordIndexEntry{
		offset:   s.runningOffset,
		position: bytePos,
	}
	s.runningOffset = s.runningOffset + 1
	s.recordIndex = append(s.recordIndex, srie)

	return nil
}

// read accepts an offset as an argument and allows for random-access reads within the
// segment.
func (s *segment) read(offset int64) ([]byte, error) {
	bytePosition := int64(-1)
	for _, index := range s.recordIndex {
		if index.offset == offset {
			bytePosition = index.position
		}
	}
	if bytePosition == int64(-1) {
		return nil, fmt.Errorf("offset %d does not exist", offset)
	}

	headerSize := getRecordHeaderSize()
	headerBuf := make([]byte, headerSize)
	if _, err := s.file.ReadAt(headerBuf, bytePosition); err != nil {
		return nil, fmt.Errorf("could not read record header: %w", err)
	}
	psbp, pebp := getBytePositionOfPayloadLength()
	payloadLen := int(s.byteOrder.Uint64(headerBuf[psbp:pebp]))

	buf := make([]byte, payloadLen)
	if _, err := s.file.ReadAt(buf, bytePosition+int64(headerSize)); err != nil {
		return nil, err
	}

	return buf, nil
}
