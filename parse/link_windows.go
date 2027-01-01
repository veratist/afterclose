//go:build windows

package parse

/*
// Rust std's Windows futex calls WaitOnAddress/WakeByAddress*, which
// mingw-w64 exposes through libsynchronization rather than libkernel32.
#cgo windows LDFLAGS: -lsynchronization
*/
import "C"
