package voice

import (
	"log/slog"

	"github.com/HuskerMinion/techo5/echod/internal/feature/ring"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

// StopAfterWake is "<wake word>, stop" known for what it is: Amazon's engine spots its set's STOP right after its
// word (detect's pryon_stopafter.go). Interrupt hears the same from the stop word only while the turn still listens,
// but here the turn may have ended its listening on the word itself, and Stop would cancel that turn and leave the
// music playing. So the turn the wake word opened is canceled, whatever its phase, and what sounds is stopped as
// Stop would: a ring first, an announcement, a video, the music. Reports whether anything sounded.
func (v *Voice) StopAfterWake() bool {
	v.Cancel()
	what := ""
	switch {
	case ring.IsSounding() && ring.End():
		what = "the ring"
	case speaker.Sound().Busy():
		speaker.Sound().Silence()
		what = "the announcement"
	case videoRunning():
		stopVideo()
		what = "the video"
	case musicPlaying():
		pauseMusic()
		what = "the music"
	default:
		slog.Info("stop after the wake word: nothing sounding, the turn canceled")
		return false
	}
	slog.Info("stop after the wake word: stopped", "what", what)
	return true
}
