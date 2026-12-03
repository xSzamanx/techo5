//go:build !((android && arm && cgo) || (linux && !android))

package wake

// firmwareEngine: no Pryon backend in this build, so the firmware's model sets are not offered.
const firmwareEngine = false
