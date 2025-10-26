package clog

// Note: Needs to be adjusted when changing the data type of
// timestamp or adding/modifying the record metadata.
// The header size is 16 since we store two int64
// which are 8 bytes each.
const (
	headerSize         = 16
	startPayloadLength = 8
	endPayloadLength   = 16
)

// recordMetadata is a structure that allows to store all kind of metadata
// that belongs to a particular record. For instance, the payload length is
// used to read a record. The metadata is stored contiguously with the
// data and belongs to the header of the record.
type recordMetadata struct {
	// payloadLen is the number of bytes occupied by the data.
	payloadLen int64
}

// record represents an actual record in the log which consists of
// the header and the payload data. The header consists of the timestamp
// and the record metadata.
type record struct {
	// timestamp represents the time of record creation in UNIX nanoseconds.
	timestamp int64
	metadata  recordMetadata
	payload   []byte
}

// getBytePositionOfPayloadLength returns the relative byte position of the payload
// length within a record.
func getBytePositionOfPayloadLength() (int64, int64) {
	return startPayloadLength, endPayloadLength
}

// getRecordHeaderSize returns the size of the header in bytes.
func getRecordHeaderSize() int {
	return headerSize
}
