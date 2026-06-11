package clog

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// defaultMaxSegmentBytes is the default maximum number of bytes for each segment
const defaultMaxSegmentBytes int64 = 1024 * 1024 * 1 // 1 MiB

// logReadWriter is an interface that allows to use os.File but also allows
// to use buffers instead for testing.
type logReadWriter interface {
	io.WriterAt
	io.ReaderAt
}

// LogConfig is the log configuration that is configurable by the user
type LogConfig struct {
	// The maximum number of bytes that a segment should have
	MaxSegmentBytes int64
}

// log represents the complete log which constitutes of all created segments.
type Log struct {
	// logDir specifies the directory where the logs should be written to.
	logDir string
	// segments is a slice that stores the reference to all created segments.
	segments []*segment
	// the current maximum offset that stores a log entry
	LastOffset uint64

	// The maximum number of bytes that a segment should have
	maxSegmentBytes int64
}

// NewLog is used to create a new log, we can pass logDir as an argument which
// let us choose the directory where all the logs are written to.
// NewLog throws an error if the logDir does not exist or if it is not a directory.
// Also, LogConfig lets you configure the log behavior.
func NewLog(logDir string, cfg LogConfig) (*Log, error) {
	// Check if log directory exists
	exists, err := directoryExists(logDir)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("the directory %s does not exist", logDir)
	}

	// Override log defaults with user configurations
	if cfg.MaxSegmentBytes <= 0 {
		cfg.MaxSegmentBytes = defaultMaxSegmentBytes
	}

	// Instantiation of the log
	l := &Log{
		logDir:          logDir,
		segments:        []*segment{},
		maxSegmentBytes: cfg.MaxSegmentBytes,
	}

	// Find already existing segment files in log directory.
	files, err := findSegmentFiles(logDir)
	if err != nil {
		return nil, err
	}

	// If there are no segment files, a new segment file will be created.
	if len(files) == 0 {
		s, err := l.createSegment(0)
		if err != nil {
			return nil, err
		}

		l.segments = append(l.segments, s)

		return l, nil
	}

	// If there are existing segment files, we parse the starting offset of each segment
	// and load the record metadata into memory, as well as applying existing tombstones
	for _, fileName := range files {
		startOffset, err := parseSegmentStartOffset(fileName)
		if err != nil {
			return nil, err
		}

		file, err := os.OpenFile(fileName, os.O_CREATE|os.O_RDWR, 0640)
		if err != nil {
			return nil, fmt.Errorf("could not open segment file %s: %w", fileName, err)
		}

		s, err := newSegment(file, startOffset)
		if err != nil {
			return nil, fmt.Errorf("could not create log segment: %w", err)
		}

		if err := s.loadIndex(); err != nil {
			return nil, fmt.Errorf("could not load segment index for %s: %w", fileName, err)
		}

		l.segments = append(l.segments, s)
	}

	lastSegment := l.segments[len(l.segments)-1]

	if err := l.applyTombstones(); err != nil {
		return nil, fmt.Errorf("could not apply tombstones: %w", err)
	}

	// If the running offset is larger than the start offset of the last/current
	// segment, then we know that the last offset must be the running offset
	if lastSegment.runningOffset > lastSegment.startOffset {
		l.LastOffset = lastSegment.runningOffset - 1
	}

	return l, nil
}

// directoryExists checks whether the given directory path exists and whether
// it is a directory
func directoryExists(dir string) (bool, error) {
	fileInfo, err := os.Stat(dir)
	if err != nil {
		return false, fmt.Errorf("could not check file information for directory %s", dir)
	}

	if !fileInfo.IsDir() {
		return false, nil
	}

	return true, nil
}

// Write allows to write byte data to the current active segment.
func (l *Log) Write(data []byte) (uint64, error) {
	activeSegment := l.segments[len(l.segments)-1]

	// Create another segment when the maximum size of bytes is reached
	if activeSegment.size >= l.maxSegmentBytes {
		var err error

		activeSegment, err = l.createNextSegment()
		if err != nil {
			return 0, err
		}
	}

	// Once we have a valid segment, we can append a new record
	timestamp := time.Now().UnixNano()

	metadata := recordMetadata{
		payloadLen:   int64(len(data)),
		recordType:   recordTypeData,
		targetOffset: 0,
	}

	r := &record{
		timestamp: timestamp,
		metadata:  metadata,
		payload:   data,
	}

	lastOffset, err := activeSegment.append(r)
	if err != nil {
		return 0, fmt.Errorf("write operation failed: %w", err)
	}

	l.LastOffset = lastOffset

	return lastOffset, nil
}

// Read is used to find the content of a record belonging to a specific offset.
func (l *Log) Read(offset uint64) ([]byte, error) {
	// TODO:: It is inefficient to search across all segments to see if it
	// contains the target offset
	for _, s := range l.segments {
		if !s.hasLiveOffset(offset) {
			continue
		}

		data, err := s.read(offset)
		if err != nil {
			return nil, fmt.Errorf("read operation failed: %w", err)
		}

		return data, nil
	}

	return nil, fmt.Errorf("offset %d does not exist", offset)
}

// Delete logically deletes the record at the given offset.
// The record bytes remain on disk, but the offset is removed from the segment index.
func (l *Log) Delete(offset uint64) error {
	var targetSegment *segment

	// Find the segment that contains the target offset
	for _, s := range l.segments {
		if !s.containsOffset(offset) {
			continue
		}

		if _, err := s.read(offset); err != nil {
			return fmt.Errorf("delete operation failed: %w", err)
		}

		targetSegment = s
		break
	}

	// If we did not find any segment, the offset does not exist
	if targetSegment == nil {
		return fmt.Errorf("offset %d does not exist", offset)
	}

	activeSegment := l.segments[len(l.segments)-1]

	// Since we will add a tombstone record, we check whether we need
	// to create a new segment
	if activeSegment.size >= l.maxSegmentBytes {
		var err error

		activeSegment, err = l.createNextSegment()
		if err != nil {
			return err
		}
	}

	// Append a new tombstone record marking the offset as logically deleted
	tombstoneOffset, err := activeSegment.appendTombstone(offset)
	if err != nil {
		return fmt.Errorf("could not append tombstone: %w", err)
	}

	l.LastOffset = tombstoneOffset

	targetSegment.applyTombstone(offset)

	return nil
}

// DeleteFromRange logically deletes all records from startOffset through endOffset.
// The record bytes remain on disk, but tombstones are appended so deletion survives recovery.
func (l *Log) DeleteFromRange(startOffset uint64, endOffset uint64) error {
	// Guard conditions
	if startOffset > endOffset {
		return fmt.Errorf(
			"start offset %d cannot be greater than end offset %d",
			startOffset,
			endOffset,
		)
	}

	deletedAny := false

	for offset := startOffset; ; offset++ {
		if err := l.Delete(offset); err == nil {
			deletedAny = true
		}

		if offset == endOffset {
			break
		}
	}

	if !deletedAny {
		return fmt.Errorf("no records found in offset range %d-%d", startOffset, endOffset)
	}

	return nil
}

// createNextSegment is responsible for the creation of a new segment since the previous
// segment has reached its maximum size.
func (l *Log) createNextSegment() (*segment, error) {
	activeSegment := l.segments[len(l.segments)-1]
	nextOffset := activeSegment.runningOffset

	s, err := l.createSegment(nextOffset)
	if err != nil {
		return nil, err
	}

	l.segments = append(l.segments, s)

	return s, nil
}

// createSegment creates a new segment file, the name of the new segment file is
// determined by its starting offset.
func (l *Log) createSegment(startOffset uint64) (*segment, error) {
	fileName := fmt.Sprintf("%s/%020d.log", l.logDir, startOffset)

	file, err := os.OpenFile(fileName, os.O_CREATE|os.O_RDWR, 0640)
	if err != nil {
		return nil, fmt.Errorf("could not create segment file: %w", err)
	}

	s, err := newSegment(file, startOffset)
	if err != nil {
		return nil, fmt.Errorf("could not create log segment: %w", err)
	}

	return s, nil
}

// parseSegmentStartOffset will check if the given path points to a segment file.
// Note, that each segment is named after the offset that it will start using.
// That offset is then returned.
func parseSegmentStartOffset(path string) (uint64, error) {
	base := filepath.Base(path)

	if !strings.HasSuffix(base, ".log") {
		return 0, fmt.Errorf("segment file %s does not end with .log", base)
	}

	offsetString := strings.TrimSuffix(base, ".log")

	offset, err := strconv.ParseUint(offsetString, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("could not parse segment offset from %s: %w", base, err)
	}

	return offset, nil
}

// findSegmentFiles returns a sorted list of all segment files that it can find in the given
// log directory. The segment files are sorted by their starting offset.
func findSegmentFiles(logDir string) ([]string, error) {
	pattern := filepath.Join(logDir, "*.log")

	files, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("could not list segment files: %w", err)
	}

	sort.Slice(files, func(i, j int) bool {
		offsetI, errI := parseSegmentStartOffset(files[i])
		offsetJ, errJ := parseSegmentStartOffset(files[j])

		if errI != nil || errJ != nil {
			return files[i] < files[j]
		}

		return offsetI < offsetJ
	})

	return files, nil
}

// applyTombstones searches for all tombstone records across all segments and
// removes all record indices that were marked by tombstones
func (l *Log) applyTombstones() error {
	for _, s := range l.segments {
		// Find out all tombstone offsets in that segment
		tombstoneOffsets, err := s.tombstones()
		if err != nil {
			return err
		}

		// Apply each tombstone to whichever segment contains the deleted record
		for _, targetOffset := range tombstoneOffsets {
			for _, targetSegment := range l.segments {
				targetSegment.applyTombstone(targetOffset)
			}
		}
	}

	return nil
}
