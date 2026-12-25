package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWorkoutFilters_SetDefaults(t *testing.T) {
	f := &WorkoutFilters{}
	f.SetDefaults()
	assert.Equal(t, "10 years", f.Since)
	assert.Equal(t, "date", f.OrderBy)
	assert.Equal(t, "desc", f.OrderDir)

	custom := &WorkoutFilters{Since: "1 year", OrderBy: "total_distance", OrderDir: "asc"}
	custom.SetDefaults()
	assert.Equal(t, "1 year", custom.Since)
	assert.Equal(t, "total_distance", custom.OrderBy)
	assert.Equal(t, "asc", custom.OrderDir)
}
