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
	pthread_mutex_lock(&queue_mu);
	if (queued < PRYON_QUEUE) {
		pryon_event *e = &queue[queued++];
		snprintf(e->decoder, sizeof e->decoder, "%s", decoder);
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

static int pryon_open(const char *set, const char *decoder, const char *manifest) {
	pryon_format f;
	int rc = p_set_new(set, manifest, "");
	if (rc) return 100 + rc;
	p_format_default(&f);
	rc = p_decoder_new(decoder, set, "pryon", f, "{}");
	if (rc) { p_set_delete(set); return 200 + rc; }
	return 0;
}

static void pryon_close(const char *set, const char *decoder) {
	p_decoder_delete(decoder);
	p_set_delete(set);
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
	"sync"
	"unsafe"

	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

const (
	pryonNearMiss = 0
	pryonAccept   = 2
)

var (
	pryonOnce sync.Once
	pryonErr  error
)

// pryonDecoder is one wake word's model set and decoder in the library, under ids of its own.
type pryonDecoder struct {
	set, dec *C.char
	at       uint64 // samples pushed: the decoder's clock
}

type pryonBackend struct {
	mu     sync.Mutex
	decs   map[string]*pryonDecoder // by model id
	byDec  map[string]string        // decoder id -> model id
	scores map[string]float64
	gone   []string
	events [32]C.pryon_event
	serial int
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
	return &pryonBackend{decs: map[string]*pryonDecoder{}, byDec: map[string]string{}, scores: map[string]float64{}}, nil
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
	d := &pryonDecoder{set: C.CString(setID), dec: C.CString(decID)}
	manifest := C.CString(m.Path)
	defer C.free(unsafe.Pointer(manifest))
	if rc := C.pryon_open(d.set, d.dec, manifest); rc != 0 {
		C.free(unsafe.Pointer(d.set))
		C.free(unsafe.Pointer(d.dec))
		return fmt.Errorf("wake: Amazon's engine refused %s (%d)", m.Path, int(rc))
	}
	b.decs[m.ID] = d
	b.byDec[decID] = m.ID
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
	C.pryon_close(d.set, d.dec)
	delete(b.byDec, C.GoString(d.dec))
	C.free(unsafe.Pointer(d.set))
	C.free(unsafe.Pointer(d.dec))
	delete(b.decs, id)
	delete(b.scores, id)
}

func (b *pryonBackend) feed(frame []int16) (map[string]float64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(frame) > 0 {
		for id, d := range b.decs {
			if rc := C.pryon_push(d.dec, C.uint64_t(d.at), (*C.int16_t)(unsafe.Pointer(&frame[0])), C.uint32_t(len(frame))); rc != 0 {
				slog.Error("wake word dropped: Amazon's engine refused audio", "id", id, "rc", int(rc))
				b.unloadLocked(id)
				b.gone = append(b.gone, id)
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
		switch int(e._type) {
		case pryonAccept:
			b.scores[id] = 1
			slog.Info("Amazon's engine: accept", "id", id, "word_ms", float64(uint64(e.end)-uint64(e.begin))/16, "reported_after_ms", lag)
		case pryonNearMiss:
			b.scores[id] = max(b.scores[id], NearMiss)
			slog.Info("Amazon's engine: near miss", "id", id, "reported_after_ms", lag)
		}
	}
	return b.scores, true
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
