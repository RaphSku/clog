package clog

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func appendRecordsToSegment(s *segment, data [][]byte) error {
	for _, datum := range data {
		timestamp := time.Now().UnixNano()
		metadata := recordMetadata{
			payloadLen: int64(len(datum)),
		}
		r := &record{
			timestamp: timestamp,
			metadata:  metadata,
			payload:   datum,
		}
		_, err := s.append(r)
		if err != nil {
			return err
		}
	}

	return nil
}

// TestSegmentInit tests the segment initialization.
func TestSegmentInit(t *testing.T) {
	t.Parallel()

	buf := newMemRW()

	s, err := newSegment(buf, 0)
	require.NoError(t, err)

	require.Equal(t, uint64(0), s.startOffset)
	require.Equal(t, uint64(0), s.runningOffset)
}

// TestWritingRecordToBuffer tests whether a record can be written to the segment.
func TestWritingRecordToBuffer(t *testing.T) {
	t.Parallel()

	data := convertStringToBytes("This is a test!")
	timestamp := time.Now().UnixNano()
	metadata := recordMetadata{
		payloadLen: int64(len(data)),
	}
	r := &record{
		timestamp: timestamp,
		metadata:  metadata,
		payload:   data,
	}

	buf := newMemRW()
	s, err := newSegment(buf, 0)
	require.NoError(t, err)
	rbuf := new(bytes.Buffer)
	err = s.writeRecordToBuffer(rbuf, r)
	require.NoError(t, err)

	headerSize := getRecordHeaderSize()
	psbp, pebp := getBytePositionOfPayloadLength()
	payloadLen := int64(s.byteOrder.Uint64(rbuf.Bytes()[psbp:pebp]))
	require.Equal(t, string(r.payload), string(rbuf.Bytes()[headerSize:]))
	require.Equal(t, metadata.payloadLen, payloadLen)
}

// TestDetermineBytePosition tests whether the correct byte position for the next
// record is computed.
func TestDetermineBytePosition(t *testing.T) {
	t.Parallel()

	buf := newMemRW()
	s, err := newSegment(buf, 0)
	require.NoError(t, err)

	msgs := []string{
		"This is a test!",
		"Let's test this out...",
		"Simply another test?!",
	}

	data := [][]byte{}
	totalDataLength := 0
	headerSize := getRecordHeaderSize()

	for _, msg := range msgs {
		datum := convertStringToBytes(msg)
		data = append(data, datum)
		totalDataLength += len(datum) + headerSize
	}

	err = appendRecordsToSegment(s, data)
	require.NoError(t, err)

	expBytePosition := totalDataLength

	actBytePos, err := s.determineWriteBytePosition()
	require.NoError(t, err)

	require.Equal(t, int64(expBytePosition), actBytePos)
}

// TestAppending tests whether appending records is working.
func TestAppending(t *testing.T) {
	t.Parallel()

	buf := newMemRW()
	s, err := newSegment(buf, 0)
	require.NoError(t, err)

	datum := convertStringToBytes("This test is about appending records to the segment")
	timestamp := time.Now().UnixNano()
	metadata := recordMetadata{
		payloadLen: int64(len(datum)),
	}
	r := &record{
		timestamp: timestamp,
		metadata:  metadata,
		payload:   datum,
	}
	_, err = s.append(r)
	require.NoError(t, err)

	headerSize := getRecordHeaderSize()
	psbp, pebp := getBytePositionOfPayloadLength()
	timestampEnd := int64(headerSize) - (pebp - psbp)

	actTimestamp := int64(s.byteOrder.Uint64(buf.data[:timestampEnd]))
	actPayloadLen := int64(s.byteOrder.Uint64(buf.data[psbp:pebp]))

	require.Equal(t, timestamp, actTimestamp)
	require.Equal(t, metadata.payloadLen, actPayloadLen)
	require.Equal(t, datum, buf.data[headerSize:])
}

// TestReading tests whether reading from a segment is working.
func TestReading(t *testing.T) {
	t.Parallel()

	buf := newMemRW()
	s, err := newSegment(buf, 0)
	require.NoError(t, err)

	expMsg := "This test is about reading!"
	msgs := []string{
		"This is a test!",
		expMsg,
		"Simply another test?!",
	}
	data := [][]byte{}
	for _, msg := range msgs {
		datum := convertStringToBytes(msg)
		data = append(data, datum)
	}
	err = appendRecordsToSegment(s, data)
	require.NoError(t, err)

	actData, err := s.read(uint64(1))
	require.NoError(t, err)
	require.Equal(t, expMsg, string(actData))
}
