package model

import (
	"time"
)

type Measurement struct {
	Model
	Date             Date    `form:"date" json:"date"`                             // The date of the measurement
	Weight           float64 `form:"weight" json:"weight"`                         // The weight of the user, in kilograms
	Height           float64 `form:"height" json:"height"`                         // The height of the user, in centimeter
	Steps            float64 `form:"steps" json:"steps"`                           // The number of steps taken
	FTP              float64 `form:"ftp" json:"ftp"`                               // Functional Threshold Power, in watts
	RestingHeartRate float64 `form:"resting_heart_rate" json:"resting_heart_rate"` // Resting heart rate, in bpm
	MaxHeartRate     float64 `form:"max_heart_rate" json:"max_heart_rate"`         // Maximum heart rate, in bpm
	UserID           uint64  `json:"userID"`                                       // The ID of the user who owns the measurement
}

func (u *User) NewMeasurement(d time.Time) *Measurement {
	return &Measurement{
		UserID: u.ID,
		Date:   DateFromTime(d),
	}
}

func (m *Measurement) Time() *time.Time {
	t := m.Date.Time()
	return &t
}

func (m *Measurement) DateString() string {
	return m.Date.String()
}
