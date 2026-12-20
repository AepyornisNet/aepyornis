package model

import (
	"github.com/labstack/echo/v5"
)

type WorkoutFilters struct {
	Type          WorkoutType `query:"type"`
	SubType       string      `query:"sub_type"`
	Active        bool        `query:"active"`
	Since         string      `query:"since"`
	OrderBy       string      `query:"order_by"`
	OrderDir      string      `query:"order_dir"`
	IncludeIndoor bool        `query:"include_indoor"`
}

func GetWorkoutsFilters(c *echo.Context) (*WorkoutFilters, error) {
	filters := WorkoutFilters{}

	if err := c.Bind(&filters); err != nil {
		return nil, err
	}

	filters.setDefaults()

	return &filters, nil
}

func (wf *WorkoutFilters) setDefaults() {
	if wf.Since == "" {
		wf.Since = "10 years"
	}

	if wf.OrderBy == "" {
		wf.OrderBy = "date"
	}

	if wf.OrderDir == "" {
		wf.OrderDir = "desc"
	}
}
