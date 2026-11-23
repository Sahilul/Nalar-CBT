package service

import "math"

// clampInt32 mengubah int menjadi int32 dengan pembatasan agar tidak overflow.
func ClampInt32(v int) int32 {
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	if v < math.MinInt32 {
		return math.MinInt32
	}
	return int32(v)
}

// clampInt64 mengubah uint64 menjadi int64 dengan pembatasan agar tidak overflow.
func ClampInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}
