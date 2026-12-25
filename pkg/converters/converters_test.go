package converters

import (
	"archive/zip"
	"bytes"
	"math"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveWorkoutType(t *testing.T) {
	wt, custom := resolveWorkoutType("running")
	assert.Equal(t, model.WorkoutTypeRunning, wt)
	assert.Empty(t, custom)

	_, custom = resolveWorkoutType("unknown_sport_xyz")
	assert.Equal(t, "unknown_sport_xyz", custom)
}

func TestFitHelpers(t *testing.T) {
	assert.Equal(t, 0.0, fitUint8Float(math.MaxUint8))
	assert.Equal(t, 120.0, fitUint8Float(120))

	assert.Equal(t, 0.0, fitUint16Float(math.MaxUint16))
	assert.Equal(t, 250.0, fitUint16Float(250))

	assert.Equal(t, 12.5, fitEnhancedOrRawUint32(10, func() float64 { return 12.5 }, 5, func() float64 { return 5 }))
	assert.Equal(t, 5.0, fitEnhancedOrRawUint32(math.MaxUint32, func() float64 { return 12.5 }, 5, func() float64 { return 5 }))
	assert.Equal(t, 0.0, fitEnhancedOrRawUint32(math.MaxUint32, func() float64 { return 12.5 }, math.MaxUint16, func() float64 { return 5 }))

	assert.Equal(t, 18.0, fitEnhancedOrRawUint16(18, func() float64 { return 18 }, 15))
	assert.Equal(t, 15.0, fitEnhancedOrRawUint16(math.MaxUint16, func() float64 { return 18 }, 15))
	assert.Equal(t, 0.0, fitEnhancedOrRawUint16(math.MaxUint16, func() float64 { return 18 }, math.MaxUint8))

	assert.Equal(t, time.Duration(0), fitDurationFromUint32(math.MaxUint32, 10))
	assert.Equal(t, time.Duration(0), fitDurationFromUint32(10, math.NaN()))
	assert.Equal(t, time.Duration(0), fitDurationFromUint32(10, -1))
	assert.Equal(t, 10*time.Second, fitDurationFromUint32(10, 10))
	assert.Equal(t, time.Duration(0), durationFromSeconds(math.NaN()))
	assert.Equal(t, 500*time.Millisecond, durationFromSeconds(0.5))
}

func TestParseCollection_UnsupportedExtension(t *testing.T) {
	_, err := ParseCollection("notes.txt", []byte("hello"))
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrUnsupportedFile)
}

func TestParseZip_SkipsDirectoriesAndUnsupportedFiles(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	_, err := zw.Create("nested/")
	require.NoError(t, err)

	f, err := zw.Create("README.txt")
	require.NoError(t, err)
	_, err = f.Write([]byte("ignore me"))
	require.NoError(t, err)

	gpxFile, err := zw.Create("nested/run.gpx")
	require.NoError(t, err)
	_, err = gpxFile.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="Test">
  <trk>
    <name>Morning Run</name>
    <type>running</type>
    <trkseg>
      <trkpt lat="48.8566" lon="2.3522"><ele>35</ele><time>2026-01-01T10:00:00Z</time></trkpt>
      <trkpt lat="48.8576" lon="2.3532"><ele>36</ele><time>2026-01-01T10:01:00Z</time></trkpt>
    </trkseg>
  </trk>
</gpx>`))
	require.NoError(t, err)
	require.NoError(t, zw.Close())

	workouts, err := parseZip(buf.Bytes())
	require.NoError(t, err)
	require.Len(t, workouts, 1)
	assert.Equal(t, "Morning Run", workouts[0].Name)
	assert.Equal(t, model.WorkoutTypeRunning, workouts[0].Type)
}
