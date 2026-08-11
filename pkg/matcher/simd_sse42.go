//go:build amd64

package matcher

//go:noescape
func indexByte2SSE42(b []byte, c1, c2 byte) int
