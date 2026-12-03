//go:build linux && !android

package wake

import (
	"os"
	"path/filepath"
)

// PryonRoot is where TECHO5 Linux finds an Echo's own firmware for Amazon's engine: a folder holding that
// firmware's /system (libpryon.so and the keyword model sets) and the helper /pryon_stream, which the Pryon backend
// runs chrooted there (feature/detect/pryon_helper_linux.go). The owner copies it from their own Echo or its update
// file; nothing of Amazon's comes with TECHO5. TECHO5_PRYON_ROOT names another; without one, no firmware word is
// listed and nothing changes.
func PryonRoot() string {
	if r := os.Getenv("TECHO5_PRYON_ROOT"); r != "" {
		return r
	}
	return "/data/amzn-test"
}

func init() { FirmwareRoot = filepath.Join(PryonRoot(), "system/local/models/keyword") }
