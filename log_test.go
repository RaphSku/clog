package clog

import (
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLogInit(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	log, err := NewLog(tmpDir)
	require.NoError(t, err)
	require.Len(t, log.segments, 1)

	entries, err := os.ReadDir(tmpDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	entry := entries[0]
	require.True(t, entry.Type().IsRegular())
	require.Equal(t, "00000000000000000000.log", entry.Name())
	info, err := entry.Info()
	require.NoError(t, err)
	require.Equal(t, "0640", fmt.Sprintf("%#o", info.Mode().Perm()))
}
