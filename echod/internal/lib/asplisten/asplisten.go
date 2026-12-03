// Package asplisten tells Amazon's audio front end when somebody is talking to the device: TECHO5 Panel on an Echo
// still running Fire OS, whose microphone is Amazon's processed stream (VOICE_RECOGNITION, libasp in the audio HAL).
//
// While the front end's listening mode is on, its echo canceller (AEC_V2) and interference canceller (ARA_V2) stop
// adapting and the beam merger keeps its beam group. Without it they adapt to the talker and take the voice for
// interference after about 1.5 s: on an Echo Dot 3 (the same libasp design) a quiet sentence sank to 0-3 dB over the
// floor in the processed stream while the raw microphones still had it at 8-10 dB; with it the processed stream stayed
// within 1 dB of the raw one for a 4 s sentence (echo-dot-assist, hassmic main.c listening(), measured 2026-09-30).
// Stock Alexa sets it around every request, and so does echo-dot-assist; the front end has no timeout of its own.
//
// A request holds it (Hold) for as long as its microphone stream runs. The mode is set from a goroutine of its own,
// latest wish wins, so a turn never waits on it (the Android side runs a tool, about 0.1 s); it is cleared once at
// start, in case the daemon died while listening. Every build but android's has no front end to tell: Hold does nothing.
package asplisten

import (
	"log/slog"
	"sync"
	"sync/atomic"
)

// apply sets the front end's listening mode. nil where there is none.
var apply func(on bool) error

var (
	held  atomic.Int32
	start sync.Once
	kick  = make(chan struct{}, 1)
)

// Hold says a request is being listened to, until the func it returns is called (more calls do nothing).
func Hold() (release func()) {
	if apply == nil {
		return func() {}
	}
	start.Do(func() { go loop() })
	held.Add(1)
	poke()
	var done atomic.Bool
	return func() {
		if done.CompareAndSwap(false, true) {
			held.Add(-1)
			poke()
		}
	}
}

func poke() {
	select {
	case kick <- struct{}{}:
	default:
	}
}

// loop applies the wanted state: cleared first, then on while anything holds it. A failed set is tried again at the
// next change.
func loop() {
	is, want := -1, 0
	for {
		if want != is {
			if err := apply(want == 1); err != nil {
				slog.Warn("Amazon's front end: listening mode not set", "on", want == 1, "err", err)
			} else {
				if is >= 0 || want == 1 {
					slog.Info("Amazon's front end: listening mode", "on", want == 1)
				}
				is = want
			}
		}
		<-kick
		want = 0
		if held.Load() > 0 {
			want = 1
		}
	}
}
