package detect

import (
	"log/slog"
	"strings"

	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

// "<Amazon's wake word>, stop". The en-US ALEXA model set spots STOP for a moment after its own word. pryonOwnKeyword
// keeps that from being a second wake; here it is also what it is on a stock Echo: the stop word said after the wake
// word, acted on as soon as the engine hears it. Left to the turn, it waits for the end of speech and Home
// Assistant, and over loud music neither comes right: on an Echo Show 5 over its own music the turn ran 7 s without
// an end, speech-to-text heard the lyrics, and the agent asked what was wanted.
//
// Only while something sounds (music, a reply, a ring: what the engine is told plays) is it handed on, to
// pryonStop: the turn the word opened ends, and what sounds stops (voice.StopAfterWake, or the stop word's own way
// during a call). With nothing sounding it stays in the turn, since "Alexa, stop the timer" is a request.

// pryonStopWithin is how soon after the word's end STOP has to start to be the word's "stop", in samples: 2 s. It may
// start a little before, as Amazon's ends and begins overlap.
const pryonStopWithin = 2 * 16000

// pryonStop is what STOP after the wake word does; installed by New. Nil until then.
var pryonStop func()

// pryonIsStopAfter is whether a result of keyword kw beginning at begin is STOP said just after the decoder's own
// word, which ended at ownEnd (0: none yet), both on the decoder's own count.
func pryonIsStopAfter(kw string, begin, ownEnd uint64) bool {
	if !strings.EqualFold(kw, "STOP") || ownEnd == 0 {
		return false
	}
	d := int64(begin) - int64(ownEnd)
	return d > -pryonStopWithin/4 && d <= pryonStopWithin
}

// pryonStopNow hands "stop" on, off the audio path, when something sounds, and says whether it did.
func pryonStopNow(id string, sounding bool) bool {
	if !sounding || pryonStop == nil {
		slog.Info("Amazon's engine: \"stop\" after the wake word, nothing sounding: left to the turn", "id", id)
		return false
	}
	slog.Info("Amazon's engine: \"stop\" after the wake word: stopping what sounds", "id", id)
	safe.Go("Amazon's stop", pryonStop)
	return true
}
