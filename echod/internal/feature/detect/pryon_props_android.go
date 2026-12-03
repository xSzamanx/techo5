//go:build android && arm && cgo

package detect

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>

// The layout echo-dot-assist recovered (src/include/pryon_api.h): a property's value is an int64 at +8, an event
// {1, &property}; the library walks count events, takes only 1 in the first word, and stamps them with the decoder's
// own sample index. Values hold until pushed again.
typedef struct { const char *name; uint32_t pad; int64_t value; } pryon_prop;
typedef struct { uint32_t one; const pryon_prop *property; } pryon_prop_event;

static int (*p_push_props)(const char *, const pryon_prop_event *, uint32_t);

// pryon_props tells one decoder what plays. The library is loaded already (pryon_init): this handle is a second one.
static int pryon_props(const char *decoder, int music, int playback, int alarm) {
	if (!p_push_props) {
		void *h = dlopen("/system/lib/libpryon.so", RTLD_NOW | RTLD_GLOBAL);
		if (!h || !(*(void **)&p_push_props = dlsym(h, "PryonDecoder_PushClientEvents"))) return -1;
	}
	pryon_prop props[3] = {{"AudioPlayerState", 0, music}, {"audio_playback", 0, playback}, {"AlarmState", 0, alarm}};
	pryon_prop_event ev[3];
	for (int i = 0; i < 3; i++) { ev[i].one = 1; ev[i].property = &props[i]; }
	return p_push_props(decoder, ev, 3);
}
*/
import "C"

import (
	"log/slog"
	"sync/atomic"

	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/feature/ring"
)

// Amazon's engine is told what the Echo is playing, as stock's wake word service and echo-dot-assist (hassmic,
// wake_pryon.c) tell it. A model set's thresholds depend on client properties: the firmware's en-US ALEXA
// (alexa-wakeworddecoder/alexa_spotter.cfg.json, the Echo Show 5's Fire OS 8149) accepts at 0.92, at 0.84 while
// AudioPlayerState or audio_playback is 1, and at 0.65 while AlarmState is 1. Without them the word is judged
// as in a quiet room over the Echo's own music, and "Alexa, stop" over a ringing alarm as any other wake.
//
// TECHO5's own allowance for playing (thresholdWithPlayback) never reaches this engine: Pryon reports decisions,
// not scores, and on Fire OS TECHO5's echo canceller is off (Amazon's front end cancels), which is what gates it.
//
// What the room hears is asked every pryonPropsEvery of audio, outside the backend's lock, and a decoder is told
// only when it changes, and whenever it is made (a load, a restart after the engine ended it).

// pryonProps is what the Echo plays, as the engine's client properties name it.
type pryonProps struct {
	music  bool // AudioPlayerState: music, radio or a stream the room hears
	speech bool // with music, audio_playback: a reply or an announcement sounding
	alarm  bool // AlarmState: an alarm or a timer ringing
}

// sounding is whether anything the room hears plays: music, a reply, a ring.
func (p pryonProps) sounding() bool { return p.music || p.speech || p.alarm }

// pryonPropsEvery is how often what plays is asked: a quarter of a second of audio.
const pryonPropsEvery = pryonRate / 4

// pryonPropsNow is what plays now. A var, for tests, which have no player.
var pryonPropsNow = func() pryonProps {
	p := media.Get()
	if p.Muted() {
		return pryonProps{alarm: ring.IsSounding()}
	}
	return pryonProps{music: p.Audible(), speech: p.Speaking(), alarm: ring.IsSounding()}
}

// propsPoll is feed's, before it takes the lock: whether a quarter second has passed, and then what plays.
type propsPoll struct {
	fed  atomic.Uint64
	last atomic.Uint64
}

func (q *propsPoll) due(n int) (pryonProps, bool) {
	fed := q.fed.Add(uint64(n))
	if fed-q.last.Load() < pryonPropsEvery {
		return pryonProps{}, false
	}
	q.last.Store(fed)
	return pryonPropsNow(), true
}

// propsApply tells every live decoder whose properties differ from want. Called with b.mu held.
func (b *pryonBackend) propsApply(want pryonProps) {
	if want != b.props {
		slog.Info("Amazon's engine: told what plays", "music", want.music, "reply", want.speech, "alarm", want.alarm)
		b.props = want
	}
	for id, d := range b.decs {
		if !d.dead && (!d.propsSent || d.props != want) {
			b.propsTell(id, d)
		}
	}
}

// propsTell gives one decoder the properties last asked for. Called with b.mu held.
func (b *pryonBackend) propsTell(id string, d *pryonDecoder) {
	p := b.props
	if rc := C.pryon_props(d.dec, boolInt(p.music), boolInt(p.music || p.speech), boolInt(p.alarm)); rc != 0 {
		slog.Warn("Amazon's engine: what plays not taken", "id", id, "rc", int(rc))
		return
	}
	d.props, d.propsSent = p, true
}

func boolInt(v bool) C.int {
	if v {
		return 1
	}
	return 0
}
