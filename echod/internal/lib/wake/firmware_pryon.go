//go:build android && arm && cgo

package wake

// firmwareEngine: an ARMv7 Android build has the Pryon backend (feature/detect/pryon_android.go).
const firmwareEngine = true
