package clog

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"time"
)

// segment represents a contiguous chunk of a log file that
// represents a portion of the total log history.
type segment struct {
	// startOffset is the base offset of the segment and thus does not change once assigned.
	startOffset uint64
	// runningOffset is a monotouous increasing offset starting from the startOffset and is assigned
	// for every new record that is appended to the segment.
	runningOffset uint64
	// recordIndex is an index used to map the offset of a record to its starting byte position in the
	// segment.
	recordIndex []segmentRecordIndexEntry
	// file is the actual segment file.
	file logReadWriter
	// byteOrder is the byte order that is used to store the bytes in file, the default is Little Endian.
	byteOrder binary.ByteOrder

	size int64
}

// newSegment creates a new segment, by default the byte order is Little Endian.
// Also, the startOffset and runningOffset are set to the same offset value.
// recordIndex is initialized as an empty slice of record index entries.
func newSegment(file logReadWriter, offset uint64) (*segment, error) {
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

	if err := binary.Write(buf, s.byteOrder, r.metadata.payloadLen); err != nil {
		return err
	}

	if err := binary.Write(buf, s.byteOrder, uint8(r.metadata.recordType)); err != nil {
		return err
	}

	if err := binary.Write(buf, s.byteOrder, r.metadata.targetOffset); err != nil {
		return err
	}

	if _, err := buf.Write(r.payload); err != nil {
		return err
	}

	return nil
}

func (s *segment) appendTombstone(targetOffset uint64) (uint64, error) {
	r := &record{
		timestamp: time.Now().UnixNano(),
		metadata: recordMetadata{
			payloadLen:   0,
			recordType:   recordTypeTombstone,
			targetOffset: targetOffset,
		},
		payload: nil,
	}

	return s.append(r)
}

// applyTombstone removes the corresponding record index that has been marked with a tombstone
func (s *segment) applyTombstone(targetOffset uint64) bool {
	for i, index := range s.recordIndex {
		if index.offset == targetOffset {
			s.recordIndex = append(s.recordIndex[:i], s.recordIndex[i+1:]...)
			return true
		}
	}

	return false
}

// determineWriteBytePosition is used to determine the next byte position
// at which the new record data can be written/appended to.
func (s *segment) determineWriteBytePosition() (int64, error) {
	return s.size, nil
}

// append is used to append a new record to the end of the segment. Also,
// a new segment record index entry is created, as well as the runningOffset
// is increased.
func (s *segment) append(r *record) (uint64, error) {
	buf := new(bytes.Buffer)
	if err := s.writeRecordToBuffer(buf, r); err != nil {
		return 0, fmt.Errorf("could not write record to buffer: %w", err)
	}

	bytePos, err := s.determineWriteBytePosition()
	if err != nil {
		return 0, fmt.Errorf("could not determine byte position: %w", err)
	}

	rBytes := buf.Bytes()

	_, err = s.file.WriteAt(rBytes, bytePos)
	if err != nil {
		return 0, fmt.Errorf("could not write record at byte position: %w", err)
	}

	s.size = bytePos + int64(len(rBytes))

	writtenOffset := s.runningOffset

	if r.metadata.recordType == recordTypeData {
		srie := segmentRecordIndexEntry{
			offset:   writtenOffset,
			position: bytePos,
		}

		s.recordIndex = append(s.recordIndex, srie)
	}

	s.runningOffset++

	return writtenOffset, nil
}

// read accepts an offset as an argument and allows for random-access reads within the
// segment.
func (s *segment) read(offset uint64) ([]byte, error) {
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

func (s *segment) delete(offset uint64) error {
	for i, index := range s.recordIndex {
		if index.offset == offset {
			s.recordIndex = append(s.recordIndex[:i], s.recordIndex[i+1:]...)
			return nil
		}
	}

	return fmt.Errorf("offset %d does not exist", offset)
}

func (s *segment) deleteRange(startOffset uint64, endOffset uint64) error {
	if startOffset > endOffset {
		return fmt.Errorf(
			"start offset %d cannot be greater than end offset %d",
			startOffset,
			endOffset,
		)
	}

	newIndex := make([]segmentRecordIndexEntry, 0, len(s.recordIndex))
	deletedAny := false

	for _, index := range s.recordIndex {
		if index.offset >= startOffset && index.offset <= endOffset {
			deletedAny = true
			continue
		}

		newIndex = append(newIndex, index)
	}

	if !deletedAny {
		return fmt.Errorf("no records found in offset range %d-%d", startOffset, endOffset)
	}

	s.recordIndex = newIndex
	return nil
}

func (s *segment) containsOffset(offset uint64) bool {
	return offset >= s.startOffset && offset < s.runningOffset
}

func (s *segment) overlapsRange(startOffset uint64, endOffset uint64) bool {
	return startOffset < s.runningOffset && endOffset >= s.startOffset
}

// loadIndex loads a segment file by parsing all records and tombstones from the segment file
// and restoring information like the record index entry
func (s *segment) loadIndex() error {
	s.recordIndex = []segmentRecordIndexEntry{}
	s.runningOffset = s.startOffset

	var bytePosition int64 = 0
	headerSize := getRecordHeaderSize()

	// Read the segment file as long as there are records or tombstones
	for {
		headerBuf := make([]byte, headerSize)

		n, err := s.file.ReadAt(headerBuf, bytePosition)
		if err != nil {
			// If we have reached EOF of the segment file, we are done
			if err == io.EOF {
				break
			}

			return fmt.Errorf("could not read record header at byte position %d: %w", bytePosition, err)
		}

		// If there are no bytes in the segment file, thus it is still empty, we are done
		if n == 0 {
			break
		}

		// If we have read less bytes than the size of a header, the header is incomplete and
		// we throw an error
		if n < headerSize {
			return fmt.Errorf("partial record header at byte position %d", bytePosition)
		}

		psbp, pebp := getBytePositionOfPayloadLength()
		payloadLen := int64(s.byteOrder.Uint64(headerBuf[psbp:pebp]))

		rtStart, rtEnd := getBytePositionOfRecordType()
		rt := recordType(headerBuf[rtStart:rtEnd][0])

		toStart, toEnd := getBytePositionOfTargetOffset()
		targetOffset := s.byteOrder.Uint64(headerBuf[toStart:toEnd])

		switch rt {
		case recordTypeData:
			s.recordIndex = append(s.recordIndex, segmentRecordIndexEntry{
				offset:   s.runningOffset,
				position: bytePosition,
			})

		case recordTypeTombstone:
			s.applyTombstone(targetOffset)

		default:
			return fmt.Errorf("unknown record type %d at byte position %d", rt, bytePosition)
		}

		s.runningOffset++

		bytePosition += int64(headerSize) + payloadLen
	}

	s.size = bytePosition

	return nil
}

// tombstones is very similar to loadIndex but tombstones just searches for
// the offsets of tombstone records
func (s *segment) tombstones() ([]uint64, error) {
	tombstoneOffsets := []uint64{}

	var bytePosition int64 = 0
	headerSize := getRecordHeaderSize()

	for {
		headerBuf := make([]byte, headerSize)

		n, err := s.file.ReadAt(headerBuf, bytePosition)
		if err != nil {
			if err == io.EOF {
				break
			}

			return nil, fmt.Errorf("could not read record header at byte position %d: %w", bytePosition, err)
		}

		if n == 0 {
			break
		}

		if n < headerSize {
			return nil, fmt.Errorf("partial record header at byte position %d", bytePosition)
		}

		psbp, pebp := getBytePositionOfPayloadLength()
		payloadLen := int64(s.byteOrder.Uint64(headerBuf[psbp:pebp]))

		rtStart, rtEnd := getBytePositionOfRecordType()
		rt := recordType(headerBuf[rtStart:rtEnd][0])

		toStart, toEnd := getBytePositionOfTargetOffset()
		targetOffset := s.byteOrder.Uint64(headerBuf[toStart:toEnd])

		if rt == recordTypeTombstone {
			tombstoneOffsets = append(tombstoneOffsets, targetOffset)
		}

		bytePosition += int64(headerSize) + payloadLen
	}

	return tombstoneOffsets, nil
}

// hasLiveOffset checks whether this segment contains the target offset
func (s *segment) hasLiveOffset(offset uint64) bool {
	for _, index := range s.recordIndex {
		if index.offset == offset {
			return true
		}
	}

	return false
}
