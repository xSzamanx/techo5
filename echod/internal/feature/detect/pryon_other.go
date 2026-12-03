//go:build !((android && arm && cgo) || (linux && !android))

package detect

import "errors"

// newPryonBackend: Amazon's engine is the firmware's libpryon.so, which only an ARMv7 Android build
// can load (pryon_android.go). Elsewhere no firmware model is listed (lib/wake/firmware_none.go).
func newPryonBackend() (backend, error) {
	return nil, errors.New("wake: Amazon's engine is not part of this build")
}
