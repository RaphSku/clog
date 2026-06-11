package clog

// Note: Needs to be adjusted when changing the data type of
// timestamp or adding/modifying the record metadata.
const (
	headerSize = 25

	startPayloadLength = 8
	endPayloadLength   = 16

	startRecordType = 16
	endRecordType   = 17

	startTargetOffset = 17
	endTargetOffset   = 25
)

type recordType uint8

const (
	recordTypeData recordType = iota
	recordTypeTombstone
)

// recordMetadata is a structure that allows to store all kind of metadata
// that belongs to a particular record. For instance, the payload length is
// used to read a record. The metadata is stored contiguously with the
// data and belongs to the header of the record.
type recordMetadata struct {
	// payloadLen is the number of bytes occupied by the data.
	payloadLen int64
	// recordType is either a record type or a tombstone type.
	recordType recordType
	// targetOffset is the offset used by the tombstone record.
	targetOffset uint64
}

// record represents an actual record in the log which consists of
// the header and the payload data. The header consists of the timestamp
// and the record metadata.
type record struct {
	// timestamp represents the time of record creation in UNIX nanoseconds.
	timestamp int64
	// metadata contains the record's metadata.
	metadata recordMetadata
	// payload is the data itself represented by a list of bytes.
	payload []byte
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

// getBytePositionOfRecordType returns the byte position of the record type embedded in the header.
func getBytePositionOfRecordType() (int64, int64) {
	return startRecordType, endRecordType
}

// getBytePositionOfTargetOffset returns the byte position of the target offset embedded in the header.
func getBytePositionOfTargetOffset() (int64, int64) {
	return startTargetOffset, endTargetOffset
}
