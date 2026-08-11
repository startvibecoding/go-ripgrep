//go:build amd64

package matcher

//go:noescape
func indexByte2AVX2(b []byte, c1, c2 byte) int

// indexByte2SIMD dispatches to the best available amd64 implementation.
// The length guards ensure the assembly routines only issue full-vector loads;
// each routine handles the remaining bytes with a scalar loop. SSE4.2 uses
// SSE2 byte operations, which are available on every amd64 SSE4.2 CPU.
func indexByte2SIMD(b []byte, c1, c2 byte) int {
	switch ActiveSIMD() {
	case SIMDAVX2:
		if len(b) >= 32 {
			return indexByte2AVX2(b, c1, c2)
		}
	case SIMDSSE42:
		if len(b) >= 16 {
			return indexByte2SSE42(b, c1, c2)
		}
	}
	return IndexByte2Generic(b, c1, c2)
}
