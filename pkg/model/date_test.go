package model

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDate_JSONRoundTrip(t *testing.T) {
	d := NewDate(2026, time.April, 15)

	raw, err := json.Marshal(d)
	require.NoError(t, err)
	assert.Equal(t, `"2026-04-15"`, string(raw))

	var decoded Date
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, 2026, decoded.Time().Year())
	assert.Equal(t, time.April, decoded.Time().Month())
	assert.Equal(t, 15, decoded.Time().Day())

	// Empty/null JSON yields zero Date
	var zero Date
	require.NoError(t, json.Unmarshal([]byte(`null`), &zero))
	assert.True(t, zero.IsZero())

	require.NoError(t, json.Unmarshal([]byte(`""`), &zero))
	assert.True(t, zero.IsZero())

	// Zero Date marshals as null
	rawZero, err := json.Marshal(Date{})
	require.NoError(t, err)
	assert.Equal(t, "null", string(rawZero))
}

func TestDate_ScanAndValue(t *testing.T) {
	src := time.Date(2025, 11, 3, 14, 30, 0, 0, time.UTC)
	var d Date
	require.NoError(t, d.Scan(src))
	assert.Equal(t, 2025, d.Time().Year())
	assert.Equal(t, time.November, d.Time().Month())
	assert.Equal(t, 3, d.Time().Day())

	v, err := d.Value()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, time.November, 3, 0, 0, 0, 0, time.UTC), v)

	var nilDate Date
	require.NoError(t, nilDate.Scan(nil))
	assert.True(t, nilDate.IsZero())

	vNil, err := nilDate.Value()
	require.NoError(t, err)
	assert.Nil(t, vNil)
}
