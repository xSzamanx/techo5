//go:build (android && arm && cgo) || (linux && !android)

package wake

// firmwareEngine: an ARMv7 Android build has the Pryon backend (feature/detect/pryon_android.go), and a Linux build
// runs it through a helper in a chroot holding the firmware's /system (feature/detect/pryon_helper_linux.go).
const firmwareEngine = true
