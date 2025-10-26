package clog

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// logReadWriter is an interface that allows to use os.File but also allows
// to use buffers instead for testing.
type logReadWriter interface {
	io.WriterAt
	io.ReaderAt
}

// log represents the complete log which constitutes of all created segments.
type log struct {
	// logDir specifies the directory where the logs should be written to.
	logDir string
	// segments is a slice that stores the reference to all created segments.
	segments []*segment
}

// NewLog is used to create a new log, we can pass logDir as an argument which
// let us choose the directory where all the logs are written to.
// NewLog throws an error if the logDir does not exist or if it is not a directory.
func NewLog(logDir string) (*log, error) {
	fileInfo, err := os.Stat(logDir)
	if err != nil {
		return nil, fmt.Errorf("the directory %s does not exist", logDir)
	}
	if !fileInfo.IsDir() {
		return nil, errors.New("you need to provide a log directory, not log file")
	}

	var offset int64
	offset = 0
	fileName := fmt.Sprintf("%s/%020d.log", logDir, offset)
	file, err := os.OpenFile(fileName, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0640)
	if err != nil {
		return nil, fmt.Errorf("could not create segment file: %w", err)
	}
	s, err := newSegment(file, offset)
	if err != nil {
		return nil, fmt.Errorf("could not create log segment: %w", err)
	}

	return &log{
		logDir:   logDir,
		segments: []*segment{s},
	}, nil
}

// Write allows to write byte data to the currently active segment.
func (l *log) Write(data []byte) error {
	timestamp := time.Now().UnixNano()
	metadata := recordMetadata{
		payloadLen: int64(len(data)),
	}
	r := &record{
		timestamp: timestamp,
		metadata:  metadata,
		payload:   data,
	}
	activeSegment := l.segments[len(l.segments)-1]
	if err := activeSegment.append(r); err != nil {
		return fmt.Errorf("write operation failed: %w", err)
	}

	return nil
}

// Read is used to find the content of a record belonging to a specific offset.
func (l *log) Read(offset int64) ([]byte, error) {
	activeSegment := l.segments[len(l.segments)-1]
	data, err := activeSegment.read(offset)
	if err != nil {
		return nil, fmt.Errorf("read operation failed: %w", err)
	}

	return data, nil
}
