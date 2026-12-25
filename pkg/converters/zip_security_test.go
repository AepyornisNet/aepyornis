package converters

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func buildZipBytes(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, err := zw.Create(name)
		require.NoError(t, err)
		_, err = w.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestParseZip_EnforcesNestingDepthAndEntryLimit(t *testing.T) {
	// Nested zip deeper than maxZipDepth (2) must fail with ErrArchiveTooDeep.
	lvl3 := buildZipBytes(t, map[string][]byte{"track.gpx": []byte("<gpx/>")})
	lvl2 := buildZipBytes(t, map[string][]byte{"inner2.zip": lvl3})
	lvl1 := buildZipBytes(t, map[string][]byte{"inner1.zip": lvl2})

	_, err := parseZip(lvl1)
	require.ErrorIs(t, err, ErrArchiveTooDeep)

	// Archive with more than maxZipEntries must fail with ErrArchiveTooManyEntries.
	many := make(map[string][]byte, maxZipEntries+5)
	for i := range maxZipEntries + 5 {
		many[string(rune('a'+(i/26)))+string(rune('a'+(i%26)))+".txt"] = []byte("x")
	}
	manyZip := buildZipBytes(t, many)
	_, err = parseZip(manyZip)
	require.ErrorIs(t, err, ErrArchiveTooManyEntries)
}
