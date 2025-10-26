package clog

// segmentRecordIndexEntry is an index structure that allows
// to lookup the byte position of a record associated with
// a specific offset.
type segmentRecordIndexEntry struct {
	offset int64
	// position is the byte position of the record.
	position int64
}
