//go:build panel

package detect

// exactByDefault: the Panel scores its microWakeWord words on the exact front end (ExactFrontEnd). technolexa
// (TECHO5 Panel on an Echo's own Fire OS) wakes on Amazon's engine, so only the stop and command words run on
// microWakeWord here, and the exact front end costs no more CPU than the approximate one (TECHO5 #795, the
// maintainer); on the Echos' audio it scored the word better (replays, 2026-12-03). TECHO5_WAKE_FRONTEND=approx
// is still the way back.
const exactByDefault = true
