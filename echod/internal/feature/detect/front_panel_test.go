//go:build panel

package detect

import "testing"

// TestThePanelWakesOnTheExactFrontEnd: the Panel's microWakeWord words (on an Echo's Fire OS, the stop and command words) run on
// the exact front end unless TECHO5_WAKE_FRONTEND says otherwise.
func TestThePanelWakesOnTheExactFrontEnd(t *testing.T) {
	if !exactByDefault || !exactFrontEnd("", exactByDefault) || exactFrontEnd("approx", exactByDefault) {
		t.Fatal("the Panel's default is not the exact front end, or the environment no longer overrides it")
	}
}
