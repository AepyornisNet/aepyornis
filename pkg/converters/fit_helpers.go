package converters

import (
	"math"
	"time"
)

func fitUint8Float(v uint8) float64 {
	if v == math.MaxUint8 {
		return 0
	}
	return float64(v)
}

func fitUint16Float(v uint16) float64 {
	if v == math.MaxUint16 {
		return 0
	}
	return float64(v)
}

func fitEnhancedOrRawUint32(enhanced uint32, enhancedScaled func() float64, raw uint16, rawScaled func() float64) float64 {
	if enhanced != math.MaxUint32 {
		return enhancedScaled()
	}
	if raw != math.MaxUint16 {
		return rawScaled()
	}
	return 0
}

func fitEnhancedOrRawUint16(enhanced uint16, enhancedScaled func() float64, raw uint8) float64 {
	if enhanced != math.MaxUint16 {
		return enhancedScaled()
	}
	if raw != math.MaxUint8 {
		return float64(raw)
	}
	return 0
}

func fitDurationFromUint32(raw uint32, scaled float64) time.Duration {
	if raw == math.MaxUint32 || scaled <= 0 || math.IsNaN(scaled) {
		return 0
	}
	return durationFromSeconds(scaled)
}

func durationFromSeconds(seconds float64) time.Duration {
	if seconds <= 0 || math.IsNaN(seconds) {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}
