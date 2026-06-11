// Package clog provides an abstraction over a segmented log.
// Features implemented as of now:
// - Creating a new log that maintains a rotating segment
// - Appending to segments and reading from segments
// - Record indexing in segments.
// - Logical deletion/range deletion of records with tombstone records.
package clog
