package voice

import "testing"

// "Alexa, stop" over music pauses it, over an alarm ends the ring and leaves the music, and with nothing
// sounding does nothing but end the turn.
func TestStopAfterWake(t *testing.T) {
	v, _, paused := stopRoom(t, true)
	if !v.StopAfterWake() || *paused != 1 {
		t.Fatalf("over music: paused %d times, want 1", *paused)
	}
	v, _, paused = stopRoom(t, true)
	sound(t)
	if !v.StopAfterWake() || *paused != 0 || ringing.Load() {
		t.Fatalf("over a ring: paused %d times, ringing %v; want the ring ended and the music left", *paused, ringing.Load())
	}
	v, _, paused = stopRoom(t, false)
	if v.StopAfterWake() || *paused != 0 {
		t.Fatal("with nothing sounding something was stopped")
	}
}
