package matcher

import (
	"sync/atomic"

	"golang.org/x/sys/cpu"
)

// SIMDLevel represents the level of SIMD support detected at runtime.
type SIMDLevel int

const (
	SIMDNone SIMDLevel = iota
	SIMDSSE42
	SIMDAVX2
	SIMDNEON
)

func (s SIMDLevel) String() string {
	switch s {
	case SIMDAVX2:
		return "AVX2"
	case SIMDSSE42:
		return "SSE4.2"
	case SIMDNEON:
		return "NEON"
	default:
		return "None (Scalar Fallback)"
	}
}

var activeSIMD atomic.Int32

// ActiveSIMD returns the detected or forced SIMD capability.
func ActiveSIMD() SIMDLevel {
	return SIMDLevel(activeSIMD.Load())
}

func init() {
	level := SIMDNone
	if cpu.X86.HasAVX2 {
		level = SIMDAVX2
	} else if cpu.X86.HasSSE42 {
		level = SIMDSSE42
	} else if cpu.ARM64.HasASIMD {
		level = SIMDNEON
	}
	activeSIMD.Store(int32(level))
}

// ForceSIMD overrides the active SIMD level (primarily for testing/benchmarking).
func ForceSIMD(level SIMDLevel) {
	activeSIMD.Store(int32(level))
}
