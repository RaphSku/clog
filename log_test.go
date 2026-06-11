package clog

import (
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestLogInit tests the initialization of the log
func TestLogInit(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	require.NoError(t, err)
	require.Len(t, l.segments, 1)

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)

	entry := entries[0]
	require.True(t, entry.Type().IsRegular())
	require.Equal(t, "00000000000000000000.log", entry.Name())

	info, err := entry.Info()
	require.NoError(t, err)
	require.Equal(t, "0640", fmt.Sprintf("%#o", info.Mode().Perm()))
}

// TestLogWriteReturnsOffset tests whether the client correctly retrieves what has been written before.
func TestLogWriteReturnsOffset(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	if err != nil {
		t.Fatal(err)
	}

	offset, err := l.Write([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}

	if offset != 0 {
		t.Fatalf("expected offset 0, got %d", offset)
	}

	data, err := l.Read(offset)
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "hello" {
		t.Fatalf("expected hello, got %s", string(data))
	}
}

// TestLogWriteReturnsIncreasingOffsets tests whether offsets are incremented correctly after
// each write.
func TestLogWriteReturnsIncreasingOffsets(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	if err != nil {
		t.Fatal(err)
	}

	offset1, err := l.Write([]byte("first"))
	if err != nil {
		t.Fatal(err)
	}

	offset2, err := l.Write([]byte("second"))
	if err != nil {
		t.Fatal(err)
	}

	if offset1 != 0 {
		t.Fatalf("expected first offset 0, got %d", offset1)
	}

	if offset2 != 1 {
		t.Fatalf("expected second offset 1, got %d", offset2)
	}
}

// TestLogDelete tests whether the deletion of a record works and whether
// a successive read fails.
func TestLogDelete(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	if err != nil {
		t.Fatal(err)
	}

	offset, err := l.Write([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}

	if err := l.Delete(offset); err != nil {
		t.Fatal(err)
	}

	_, err = l.Read(offset)
	if err == nil {
		t.Fatal("expected read after delete to fail")
	}
}

// TestLogDeleteFromRange tests whether the range deletion works.
func TestLogDeleteFromRange(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	if err != nil {
		t.Fatal(err)
	}

	offset0, err := l.Write([]byte("zero"))
	if err != nil {
		t.Fatal(err)
	}

	offset1, err := l.Write([]byte("one"))
	if err != nil {
		t.Fatal(err)
	}

	offset2, err := l.Write([]byte("two"))
	if err != nil {
		t.Fatal(err)
	}

	if err := l.DeleteFromRange(offset0, offset1); err != nil {
		t.Fatal(err)
	}

	if _, err := l.Read(offset0); err == nil {
		t.Fatal("expected offset0 to be deleted")
	}

	if _, err := l.Read(offset1); err == nil {
		t.Fatal("expected offset1 to be deleted")
	}

	data, err := l.Read(offset2)
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "two" {
		t.Fatalf("expected two, got %s", string(data))
	}
}

// TestLogDeleteFromRangeInvalidRange tests whether a range delete fails
// when an invalid range is given.
func TestLogDeleteFromRangeInvalidRange(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	if err != nil {
		t.Fatal(err)
	}

	if err := l.DeleteFromRange(10, 5); err == nil {
		t.Fatal("expected invalid range to fail")
	}
}

// TestLogDeleteFromRangeMissingOffsets tests whether a range delete with
// a missing range fails.
func TestLogDeleteFromRangeMissingOffsets(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	if err != nil {
		t.Fatal(err)
	}

	if err := l.DeleteFromRange(10, 20); err == nil {
		t.Fatal("expected missing range to fail")
	}
}

// TestLogReadMissingOffset tests whether a read fails due to a missing offset.
func TestLogReadMissingOffset(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := l.Read(999); err == nil {
		t.Fatal("expected read of missing offset to fail")
	}
}

// TestLogDeleteThenDeleteAgain tests whether a second delete on the same offset
// fails.
func TestLogDeleteThenDeleteAgain(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	if err != nil {
		t.Fatal(err)
	}

	offset, err := l.Write([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}

	if err := l.Delete(offset); err != nil {
		t.Fatal(err)
	}

	if err := l.Delete(offset); err == nil {
		t.Fatal("expected deleting same offset twice to fail")
	}
}

// TestLogDeleteFromRangePartiallyExisting tests whether all records are
// deleted by a range delete for those offsets that do exist.
func TestLogDeleteFromRangePartiallyExisting(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	if err != nil {
		t.Fatal(err)
	}

	offset0, err := l.Write([]byte("zero"))
	if err != nil {
		t.Fatal(err)
	}

	offset1, err := l.Write([]byte("one"))
	if err != nil {
		t.Fatal(err)
	}

	if err := l.DeleteFromRange(offset0, offset1+100); err != nil {
		t.Fatal(err)
	}

	if _, err := l.Read(offset0); err == nil {
		t.Fatal("expected offset0 to be deleted")
	}

	if _, err := l.Read(offset1); err == nil {
		t.Fatal("expected offset1 to be deleted")
	}
}

// TestLogRotatesSegments tests whether a new segment is created when the maximum
// number of bytes is reached.
func TestLogRotatesSegments(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{
		MaxSegmentBytes: int64(getRecordHeaderSize() + len("first")),
	})
	require.NoError(t, err)

	offset0, err := l.Write([]byte("first"))
	require.NoError(t, err)

	offset1, err := l.Write([]byte("second"))
	require.NoError(t, err)

	require.Equal(t, uint64(0), offset0)
	require.Equal(t, uint64(1), offset1)

	require.Len(t, l.segments, 2)

	data0, err := l.Read(offset0)
	require.NoError(t, err)
	require.Equal(t, []byte("first"), data0)

	data1, err := l.Read(offset1)
	require.NoError(t, err)
	require.Equal(t, []byte("second"), data1)
}

// TestLogRecoversExistingRecords tests whether an existing segment are
// recovered once in-memory representation of log is lost.
func TestLogRecoversExistingRecords(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	require.NoError(t, err)

	offset0, err := l.Write([]byte("first"))
	require.NoError(t, err)

	offset1, err := l.Write([]byte("second"))
	require.NoError(t, err)

	require.Equal(t, uint64(0), offset0)
	require.Equal(t, uint64(1), offset1)

	recoveredLog, err := NewLog(dir, LogConfig{})
	require.NoError(t, err)

	data0, err := recoveredLog.Read(offset0)
	require.NoError(t, err)
	require.Equal(t, []byte("first"), data0)

	data1, err := recoveredLog.Read(offset1)
	require.NoError(t, err)
	require.Equal(t, []byte("second"), data1)

	require.Equal(t, uint64(1), recoveredLog.LastOffset)
}

// TestLogRecoversMultipleSegments tests whether multiple segments can be
// recovered.
func TestLogRecoversMultipleSegments(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{
		MaxSegmentBytes: int64(getRecordHeaderSize() + len("first")),
	})
	require.NoError(t, err)

	offset0, err := l.Write([]byte("first"))
	require.NoError(t, err)

	offset1, err := l.Write([]byte("second"))
	require.NoError(t, err)

	require.Len(t, l.segments, 2)

	recoveredLog, err := NewLog(dir, LogConfig{
		MaxSegmentBytes: int64(getRecordHeaderSize() + len("first")),
	})
	require.NoError(t, err)

	require.Len(t, recoveredLog.segments, 2)

	data0, err := recoveredLog.Read(offset0)
	require.NoError(t, err)
	require.Equal(t, []byte("first"), data0)

	data1, err := recoveredLog.Read(offset1)
	require.NoError(t, err)
	require.Equal(t, []byte("second"), data1)
}

// TestLogDeleteIsDurableAfterRecovery tests whether the log with a deleted record is durable.
func TestLogDeleteIsDurableAfterRecovery(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	require.NoError(t, err)

	offset, err := l.Write([]byte("hello"))
	require.NoError(t, err)

	err = l.Delete(offset)
	require.NoError(t, err)

	_, err = l.Read(offset)
	require.Error(t, err)

	recoveredLog, err := NewLog(dir, LogConfig{})
	require.NoError(t, err)

	_, err = recoveredLog.Read(offset)
	require.Error(t, err)
}

// TestLogDeleteAcrossSegmentsIsDurableAfterRecovery tests whether the log with deleted records
// across segments is durable.
func TestLogDeleteAcrossSegmentsIsDurableAfterRecovery(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{
		MaxSegmentBytes: int64(getRecordHeaderSize() + len("first")),
	})
	require.NoError(t, err)

	offset0, err := l.Write([]byte("first"))
	require.NoError(t, err)

	_, err = l.Write([]byte("second"))
	require.NoError(t, err)

	require.Len(t, l.segments, 2)

	err = l.Delete(offset0)
	require.NoError(t, err)

	_, err = l.Read(offset0)
	require.Error(t, err)

	recoveredLog, err := NewLog(dir, LogConfig{
		MaxSegmentBytes: int64(getRecordHeaderSize() + len("first")),
	})
	require.NoError(t, err)

	_, err = recoveredLog.Read(offset0)
	require.Error(t, err)
}

// TestLogDeleteFromRangeIsDurableAfterRecovery tests whether the log with range deleted records
// is durable.
func TestLogDeleteFromRangeIsDurableAfterRecovery(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	require.NoError(t, err)

	offset0, err := l.Write([]byte("zero"))
	require.NoError(t, err)

	offset1, err := l.Write([]byte("one"))
	require.NoError(t, err)

	offset2, err := l.Write([]byte("two"))
	require.NoError(t, err)

	err = l.DeleteFromRange(offset0, offset1)
	require.NoError(t, err)

	_, err = l.Read(offset0)
	require.Error(t, err)

	_, err = l.Read(offset1)
	require.Error(t, err)

	data, err := l.Read(offset2)
	require.NoError(t, err)
	require.Equal(t, []byte("two"), data)

	recoveredLog, err := NewLog(dir, LogConfig{})
	require.NoError(t, err)

	_, err = recoveredLog.Read(offset0)
	require.Error(t, err)

	_, err = recoveredLog.Read(offset1)
	require.Error(t, err)

	data, err = recoveredLog.Read(offset2)
	require.NoError(t, err)
	require.Equal(t, []byte("two"), data)
}

// TestLogDeleteFromRangePartialIsDurableAfterRecovery tests whether the log
// with partially range deleted records is durable.
func TestLogDeleteFromRangePartialIsDurableAfterRecovery(t *testing.T) {
	dir := t.TempDir()

	l, err := NewLog(dir, LogConfig{})
	require.NoError(t, err)

	offset0, err := l.Write([]byte("zero"))
	require.NoError(t, err)

	offset1, err := l.Write([]byte("one"))
	require.NoError(t, err)

	err = l.DeleteFromRange(offset0, offset1+100)
	require.NoError(t, err)

	recoveredLog, err := NewLog(dir, LogConfig{})
	require.NoError(t, err)

	_, err = recoveredLog.Read(offset0)
	require.Error(t, err)

	_, err = recoveredLog.Read(offset1)
	require.Error(t, err)
}
