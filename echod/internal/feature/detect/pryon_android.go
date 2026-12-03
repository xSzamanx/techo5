//go:build android && arm && cgo

package detect

// Amazon's Pryon, the wake word engine of the Echo's own firmware, for TECHO5 Panel on an Echo still
// running Fire OS (the Echo Show 5, checkers). Fire OS keeps it in /system/lib/libpryon.so and its
// model sets beside the others (lib/wake/firmware.go). It is loaded when the first such wake word is
// chosen, into this process: an executable started by the app links against /system/lib the way any
// does, and the library runs as the app's own user (checked on checkers, Fire OS 8149, 2026-12-01).
//
// The API is a process-wide singleton addressed by string ids. The calls and the layout of a result
// are those recovered by echo-dot-assist (hassmic, MIT; src/include/pryon_api.h, docs/re-pryon.md).
// Results come on the library's own decoder threads; they are queued in C and taken by feed, so no
// Go code runs on a thread Go did not start. Pryon reports a decision, not a running score: an accept
// is a score of 1, a near miss NearMiss (logged as one, never over a threshold that means anything),
// and anything else 0.

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
	int32_t encoding, sampleRate, bitsPerSample, numChannels;
	int32_t channelTypes[32];
} pryon_format;

typedef struct {
	uint8_t     u00[0x08];
	uint64_t    begin;        // +0x08
	uint8_t     u10[0x0c];
	const char *keyword;      // +0x1c
	uint8_t     u20[0x04];
	int32_t     type;         // +0x24: 0 near miss, 2 accept
	uint32_t    meta_size;    // +0x28
	const void *meta;         // +0x2c
	uint8_t     u30[0x10];
	uint64_t    end;          // +0x40
} pryon_result;

typedef void (*pryon_log_cb)(int, const char *, const char *);
typedef void (*pryon_result_cb)(const char *, pryon_result *);

static int (*p_set_log)(pryon_log_cb);
static int (*p_set_result)(pryon_result_cb);
static int (*p_set_new)(const char *, const char *, const char *);
static int (*p_set_delete)(const char *);
static void (*p_format_default)(pryon_format *);
static int (*p_decoder_new)(const char *, const char *, const char *, pryon_format, const char *);
static int (*p_push)(const char *, uint64_t, const int16_t *, uint32_t);
static int (*p_decoder_delete)(const char *);

typedef struct {
	char decoder[48];
	char keyword[24];
	int32_t type;
	uint64_t begin, end;
} pryon_event;

#define PRYON_QUEUE 32
static pryon_event queue[PRYON_QUEUE];
static int queued;
static unsigned lost;
static pthread_mutex_t queue_mu = PTHREAD_MUTEX_INITIALIZER;

static void on_log(int level, const char *tag, const char *msg) {
	// 0 to 2 are errors and warnings; the rest is the library talking to itself, hundreds of lines a minute.
	if (level <= 2) fprintf(stderr, "pryon %s: %s\n", tag ? tag : "", msg ? msg : "");
}

static void on_result(const char *decoder, pryon_result *r) {
	if (!decoder || !r) return;
	// turn taking's own word (pryon_ntt_android.go) is never a wake
	if (r->keyword && !strcmp(r->keyword, "_WAKEWORDFREE_")) return;
	pthread_mutex_lock(&queue_mu);
	if (queued < PRYON_QUEUE) {
		pryon_event *e = &queue[queued++];
		snprintf(e->decoder, sizeof e->decoder, "%s", decoder);
		snprintf(e->keyword, sizeof e->keyword, "%s", r->keyword ? r->keyword : "");
		e->type = r->type;
		e->begin = r->begin;
		e->end = r->end;
	} else {
		lost++;
	}
	pthread_mutex_unlock(&queue_mu);
}

static const char *pryon_init(void) {
	static const char *err;
	static int done;
	if (done) return err;
	done = 1;
	void *h = dlopen("/system/lib/libpryon.so", RTLD_NOW | RTLD_GLOBAL);
	if (!h) return err = dlerror();
#define SYM(v, name) if (!(*(void **)&v = dlsym(h, name))) return err = "libpryon.so lacks " name
	SYM(p_set_log, "PryonApi_SetLoggingCallback");
	SYM(p_set_result, "PryonApi_SetEnumeratedResultCallback");
	SYM(p_set_new, "PryonModelSet_New");
	SYM(p_set_delete, "PryonModelSet_Delete");
	SYM(p_format_default, "PryonDecoder_NewPryonMultichannelAudioFormat_Default");
	SYM(p_decoder_new, "PryonDecoder_NewSpotterAudioDecoder");
	SYM(p_push, "PryonDecoder_PushAudioEventSamples");
	SYM(p_decoder_delete, "PryonDecoder_Delete");
#undef SYM
	p_set_log(on_log);
	p_set_result(on_result);
	return NULL;
}

static int pryon_decoder_new(const char *set, const char *decoder) {
	pryon_format f;
	p_format_default(&f);
	return p_decoder_new(decoder, set, "pryon", f, "{}");
}

static int pryon_open(const char *set, const char *decoder, const char *manifest) {
	int rc = p_set_new(set, manifest, "");
	if (rc) return 100 + rc;
	rc = pryon_decoder_new(set, decoder);
	if (rc) { p_set_delete(set); return 200 + rc; }
	return 0;
}

// pryon_close with live 0: the decoder is gone already (it ended itself and none was made since).
static void pryon_close(const char *set, const char *decoder, int live) {
	if (live) p_decoder_delete(decoder);
	p_set_delete(set);
}

static void pryon_decoder_delete(const char *decoder) {
	p_decoder_delete(decoder);
}

static int pryon_push(const char *decoder, uint64_t at, const int16_t *s, uint32_t n) {
	return p_push(decoder, at, s, n);
}

static int pryon_take(pryon_event *out, int max, unsigned *dropped) {
	pthread_mutex_lock(&queue_mu);
	int n = queued < max ? queued : max;
	memcpy(out, queue, n * sizeof *out);
	memmove(queue, queue + n, (queued - n) * sizeof *queue);
	queued -= n;
	*dropped = lost;
	lost = 0;
	pthread_mutex_unlock(&queue_mu);
	return n;
}
*/
import "C"

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/HuskerMinion/techo5/echod/internal/layout"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wakealign"
)

const (
	pryonNearMiss = 0
	pryonAccept   = 2
)

// Where the request after an accepted word starts (echo-dot-assist's way, main.c word_tail_end): Amazon's end is
// where the engine was sure, not where the word ends, and starting there cuts the command's first sound or leaves the
// word's tail in about half the time. So an accept is held until half a second past that end is in, the word is
// aligned in the window around it (lib/wakealign) off the audio path, and the wake is reported with where the request
// starts (setSpeechFrom): the aligned end, or the middle of a pause after it. Without an aligner, or with no answer
// near Amazon's end, or none within a second past the window, the request starts pryonFallback before Amazon's end, as
// a turn always reached back: the word's tail rather than the command's first word.
const (
	pryonRate      = 16000
	pryonRecent    = 3 * pryonRate               // what is kept of what was fed: the window and the wait
	pryonEarliest  = 4 * pryonRate / 10          // an aligned end may be up to 0.4 s before Amazon's (main.c align_near)
	pryonLate      = wakealign.After + pryonRate // the answer is waited for until 1 s past the window
	pryonFallback  = pryonRate / 10              // 100 ms before Amazon's end without an aligned one
	adaptSaveEvery = 10 * time.Minute
)

// AlignDir is where the aligners are: hassmic's install on an Echo running Fire OS. A var, for tests.
var AlignDir = "/system/hassmic"

// alignLocale is the spoken language's model: hassmic's choice on this household's Show (en-US, the word's own).
var alignLocale = "en-US"

var (
	pryonOnce sync.Once
	pryonErr  error
)

// pryonDecoder is one wake word's model set and decoder in the library, under ids of its own.
type pryonDecoder struct {
	set, dec *C.char
	at       uint64           // samples pushed: the decoder's clock
	base     uint64           // the backend's count when it was made, which maps the decoder's clock onto recent
	align    *wakealign.Model // nil: none for this word
	keyword  string           // the word's own keyword in its model set ("ALEXA"); others it reports are no wake
	pending  *pryonWord       // an accept waiting for its alignment
	ownEnd   uint64           // where the word's own last accept ended, on the decoder's clock (pryon_stopafter.go)

	// A decoder that ended itself (restart): dead while none could be made since, nothing pushed to it then.
	dead          bool
	retry, said   time.Time // the next try; when a restart was last said
	unsaid, ended int       // restarts not said since; in all

	props     pryonProps // what plays, as this decoder was last told (pryon_props_android.go)
	propsSent bool       // told at all since it was made
}

// pryonWord is an accepted word on its way to being reported.
type pryonWord struct {
	end     uint64 // Amazon's end, on the backend's count
	started bool
	done    chan int64 // the aligned start on the backend's count, -1 none
}

type pryonBackend struct {
	mu     sync.Mutex
	decs   map[string]*pryonDecoder // by model id
	byDec  map[string]string        // decoder id -> model id
	scores map[string]float64
	gone   []string
	events [32]C.pryon_event
	serial int

	recent []int16 // the last pryonRecent samples fed; total how many in all
	total  uint64

	aligning atomic.Bool            // one alignment at a time, learning included, as on the Echo (main.c align_busy)
	adapts   map[uint64]*adaptState // the household's speaker adaptation, per feature space

	ntt nttState // Amazon's turn taking, logged only (pryon_ntt_android.go)

	props pryonProps // what plays, as last asked (pryon_props_android.go)
	poll  propsPoll  // when to ask: feed's, outside mu
}

type adaptState struct {
	a     *wakealign.Adapt
	saved time.Time
	at    int // requests when last saved
}

func newPryonBackend() (backend, error) {
	pryonOnce.Do(func() {
		if e := C.pryon_init(); e != nil {
			pryonErr = fmt.Errorf("wake: Amazon's engine: %s", C.GoString(e))
		}
	})
	if pryonErr != nil {
		return nil, pryonErr
	}
	return &pryonBackend{decs: map[string]*pryonDecoder{}, byDec: map[string]string{}, scores: map[string]float64{},
		adapts: map[uint64]*adaptState{}}, nil
}

// alignerFor is the aligner of a firmware word ("amazon_alexa" -> alexa-en-US.wa), nil where there is none.
func alignerFor(id string) *wakealign.Model {
	word := strings.TrimPrefix(id, "amazon_")
	path := filepath.Join(AlignDir, word+"-"+alignLocale+".wa")
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	m, err := wakealign.Load(path)
	if err != nil {
		slog.Warn("wake word aligner not loaded", "id", id, "err", err)
		return nil
	}
	slog.Info("wake word aligned", "id", id, "by", path)
	return m
}

func (b *pryonBackend) load(m wake.Model) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.decs[m.ID]; ok {
		b.unloadLocked(m.ID)
	}
	// Fresh ids for every load: the library keys everything by them, and a set being deleted under an
	// id while a new one is made under the same would be a race inside it.
	b.serial++
	setID := fmt.Sprintf("techo5-ms-%d", b.serial)
	decID := fmt.Sprintf("techo5-dec-%d", b.serial)
	d := &pryonDecoder{set: C.CString(setID), dec: C.CString(decID), base: b.total, align: alignerFor(m.ID),
		keyword: pryonKeyword(m.Path)}
	manifest := C.CString(m.Path)
	defer C.free(unsafe.Pointer(manifest))
	if rc := C.pryon_open(d.set, d.dec, manifest); rc != 0 {
		C.free(unsafe.Pointer(d.set))
		C.free(unsafe.Pointer(d.dec))
		d.align.Close()
		return fmt.Errorf("wake: Amazon's engine refused %s (%d)", m.Path, int(rc))
	}
	b.decs[m.ID] = d
	b.byDec[decID] = m.ID
	b.nttApply(m.ID, d)
	b.propsTell(m.ID, d)
	slog.Info("wake word on Amazon's engine", "id", m.ID, "phrase", m.Phrase, "model", m.Path)
	return nil
}

func (b *pryonBackend) unload(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.unloadLocked(id)
}

func (b *pryonBackend) unloadLocked(id string) {
	d, ok := b.decs[id]
	if !ok {
		return
	}
	live := C.int(1)
	if d.dead {
		live = 0
	}
	C.pryon_close(d.set, d.dec, live)
	delete(b.byDec, C.GoString(d.dec))
	C.free(unsafe.Pointer(d.set))
	C.free(unsafe.Pointer(d.dec))
	// d.align is not freed: an alignment's learning may still read it after the wake was reported, and a word is
	// only unloaded when another is chosen (about 200 KB each).
	delete(b.decs, id)
	delete(b.scores, id)
}

func (b *pryonBackend) feed(frame []int16) (map[string]float64, bool) {
	want, ask := b.poll.due(len(frame)) // the player and the ring asked outside the lock
	b.mu.Lock()
	defer b.mu.Unlock()
	if ask {
		b.propsApply(want)
	}
	if len(frame) > 0 {
		b.recent = append(b.recent, frame...)
		if over := len(b.recent) - pryonRecent; over > 0 {
			b.recent = append(b.recent[:0], b.recent[over:]...)
		}
		b.total += uint64(len(frame))
		for id, d := range b.decs {
			if d.dead {
				b.restart(id, d, 0)
				continue // a new one starts with the next frame
			}
			if rc := C.pryon_push(d.dec, C.uint64_t(d.at), (*C.int16_t)(unsafe.Pointer(&frame[0])), C.uint32_t(len(frame))); rc != 0 {
				b.restart(id, d, int(rc))
				continue
			}
			d.at += uint64(len(frame))
		}
	}
	for id := range b.decs {
		b.scores[id] = 0
	}
	var dropped C.uint
	n := int(C.pryon_take(&b.events[0], C.int(len(b.events)), &dropped))
	if dropped > 0 {
		slog.Warn("Amazon's engine: results lost", "count", int(dropped))
	}
	for i := 0; i < n; i++ {
		e := &b.events[i]
		id, ok := b.byDec[C.GoString(&e.decoder[0])]
		if !ok {
			continue
		}
		d := b.decs[id]
		lag := float64(d.at-uint64(e.end)) / 16
		if kw := C.GoString(&e.keyword[0]); !pryonOwnKeyword(d.keyword, kw) {
			// The ALEXA set also spots STOP for a moment after the word ("Alexa, stop"): that is the request, not
			// a second wake. Over something sounding it stops that at once (pryon_stopafter.go), and a wake still
			// waiting for its alignment opens no turn; otherwise the turn the word opened hears it.
			if int(e._type) == pryonAccept {
				if pryonIsStopAfter(kw, uint64(e.begin), d.ownEnd) {
					if pryonStopNow(id, b.props.sounding()) && d.pending != nil {
						d.pending = nil
						slog.Info("Amazon's engine: \"stop\" before the wake was reported: no turn", "id", id)
					}
				} else {
					slog.Info("Amazon's engine: another keyword of the set, not a wake", "id", id, "keyword", kw)
				}
			}
			continue
		}
		switch int(e._type) {
		case pryonAccept:
			d.ownEnd = uint64(e.end)
			slog.Info("Amazon's engine: accept", "id", id, "word_ms", float64(uint64(e.end)-uint64(e.begin))/16, "reported_after_ms", lag)
			if d.pending == nil {
				d.pending = &pryonWord{end: d.base + uint64(e.end)}
			}
		case pryonNearMiss:
			b.scores[id] = max(b.scores[id], NearMiss)
			slog.Info("Amazon's engine: near miss", "id", id, "reported_after_ms", lag)
		}
	}
	for id, d := range b.decs {
		if d.pending != nil {
			b.advance(id, d)
		}
	}
	b.nttFeed()
	return b.scores, true
}

// restart makes a decoder that refused audio again, on the model set it had (which stays loaded). libpryon ends a
// decoder after too many detections in a short time ("Defensively restarting Pryon decoder due to too many detection
// events in a short period of time. Accept count: 12") and refuses every push after; the restart is the caller's, as
// stock's wake word service does it ("Restarting ape due to engine failure") and echo-dot-assist since its #243.
// Taking the word out instead (the engine's drop, then dropped.go's reload) left it out for good when a second burst
// came within ten minutes: a few "Alexa"s in a row, or a TV saying it, could leave the Echo deaf to its wake word.
// The refused frame is lost to it; the new decoder, under a fresh id like every load's, counts from the next frame.
// Tried at most once a second while none can be made, nothing pushed meanwhile; said once each way, and a decoder
// that ends again within ten seconds of the last restart only every ten seconds with a count.
func (b *pryonBackend) restart(id string, d *pryonDecoder, rc int) {
	now := time.Now()
	if now.Before(d.retry) {
		return
	}
	d.retry = now.Add(time.Second)
	was := d.dead
	if !was {
		C.pryon_decoder_delete(d.dec)
		d.ended++
	}
	delete(b.byDec, C.GoString(d.dec))
	C.free(unsafe.Pointer(d.dec))
	b.serial++
	decID := fmt.Sprintf("techo5-dec-%d", b.serial)
	d.dec = C.CString(decID)
	d.at, d.base, d.ownEnd = 0, b.total, 0
	d.dead = C.pryon_decoder_new(d.set, d.dec) != 0
	if !d.dead {
		b.byDec[decID] = id
		b.nttApply(id, d)
		d.propsSent = false
		b.propsTell(id, d)
	}
	if d.dead && was || !d.dead && !was && !d.said.IsZero() && now.Sub(d.said) < 10*time.Second {
		d.unsaid++
		return
	}
	if d.dead {
		slog.Error("Amazon's engine ended its decoder and could not start it again; trying once a second", "id", id, "rc", rc)
	} else {
		slog.Warn("Amazon's engine ended its decoder; started again", "id", id, "rc", rc, "more_since_last_said", d.unsaid, "restarts", d.ended)
	}
	d.said, d.unsaid = now, 0
}

// advance moves an accepted word on: its alignment started once the window is in, its wake reported once the answer
// is (or the wait is over), with where the request starts.
func (b *pryonBackend) advance(id string, d *pryonDecoder) {
	w := d.pending
	if d.align == nil {
		b.report(id, d, -1, "no aligner for this word")
		return
	}
	if !w.started {
		if b.total < w.end+wakealign.After {
			return // the window fills
		}
		if b.aligning.Load() {
			b.report(id, d, -1, "an alignment was already running")
			return
		}
		first := b.total - uint64(len(b.recent))
		from := max(first, w.end-min(w.end, wakealign.Before))
		win := append([]int16(nil), b.recent[from-first:w.end+wakealign.After-first]...)
		ad := b.adaptFor(d.align.Space())
		w.started, w.done = true, make(chan int64, 1)
		b.aligning.Store(true)
		model := d.align
		go b.align(model, ad, win, from, w.end, w.done)
		return
	}
	select {
	case at := <-w.done:
		b.report(id, d, at, "")
	default:
		if b.total >= w.end+pryonLate {
			b.report(id, d, -1, "the aligner took over a second")
		}
	}
}

// align runs one alignment off the audio path (main.c align_thread): through the household's adaptation where it has a
// transform, plainly where that finds nothing near Amazon's end; what it settled on is learned from.
func (b *pryonBackend) align(m *wakealign.Model, ad *adaptState, win []int16, from, end uint64, done chan<- int64) {
	defer b.aligning.Store(false)
	began := time.Now()
	near := func(e int) bool {
		at := int64(from) + int64(e)
		return e >= 0 && at >= int64(end)-pryonEarliest && at <= int64(end)+wakealign.After
	}
	e, adapted := -1, false
	if ad != nil && ad.a.Have() {
		e = m.End(win, ad.a, nil)
		adapted = near(e)
	}
	if !adapted {
		e = m.End(win, nil, nil)
	}
	at := int64(-1)
	if near(e) {
		at = int64(from) + int64(e)
	}
	slog.Info("Amazon's engine: the word aligned", "end_from_amazons_ms", func() any {
		if at < 0 {
			return "none near"
		}
		return (at - int64(end)) * 1000 / pryonRate
	}(), "adapted", adapted, "took_ms", time.Since(began).Milliseconds())
	done <- at
	if ad != nil && at >= 0 {
		var use *wakealign.Adapt
		if adapted {
			use = ad.a
		}
		m.End(win, use, ad.a)
		had := ad.a.Have()
		ad.a.Estimate()
		if ad.a.Have() && !had {
			slog.Info("wake word aligner: speaker adaptation in use", "requests", ad.a.Requests())
		}
		if time.Since(ad.saved) > adaptSaveEvery || ad.a.Requests() == wakealign.AdaptMin {
			b.saveAdapt(m.Space(), ad)
		}
	}
}

// report says the wake (a score of 1) with where its request starts: at, on the backend's count, or without one
// pryonFallback before Amazon's end.
func (b *pryonBackend) report(id string, d *pryonDecoder, at int64, why string) {
	w := d.pending
	d.pending = nil
	if at < 0 {
		at = int64(w.end) - pryonFallback
		slog.Info("Amazon's engine: the request starts just before Amazon's end", "id", id, "why", why)
	}
	ago := time.Duration(int64(b.total)-at) * time.Second / pryonRate
	setSpeechFrom(id, time.Now().Add(-ago))
	b.scores[id] = 1
}

// adaptFor is the household's adaptation for space, read from the state folder the first time.
func (b *pryonBackend) adaptFor(space uint64) *adaptState {
	if space == 0 {
		return nil
	}
	if s, ok := b.adapts[space]; ok {
		return s
	}
	s := &adaptState{a: wakealign.NewAdapt(space), saved: time.Now()}
	if s.a.Load(adaptPath(space)) == nil {
		slog.Info("wake word aligner: speaker adaptation read", "requests", s.a.Requests())
	}
	s.at = s.a.Requests()
	b.adapts[space] = s
	return s
}

func adaptPath(space uint64) string {
	return filepath.Join(layout.StateDir, fmt.Sprintf("wakealign-%016x.adapt", space))
}

func (b *pryonBackend) saveAdapt(space uint64, s *adaptState) {
	if s.a.Requests() == s.at {
		return
	}
	if err := s.a.Save(adaptPath(space)); err != nil {
		slog.Warn("wake word aligner: speaker adaptation not saved", "err", err)
		return
	}
	s.saved, s.at = time.Now(), s.a.Requests()
}

func (b *pryonBackend) failed() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	gone := b.gone
	b.gone = nil
	return gone
}

func (b *pryonBackend) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id := range b.decs {
		b.unloadLocked(id)
	}
}
