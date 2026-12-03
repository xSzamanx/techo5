//go:build linux && !android

package detect

// Amazon's Pryon on TECHO5 Linux. The engine is an Echo's own firmware library (bionic, for Fire OS), which a musl
// build without cgo cannot load, so each wake word runs it in a helper process: tools/pryon/pryon_stream, in a
// chroot holding the firmware's /system (wake.PryonRoot; /proc, /sys and /dev bound in by whoever made it). The audio
// goes to the helper's stdin, its results come back one line each:
//
//	KW <keyword> <type> <begin> <end>   type 2 an accept, 0 a near miss; samples from the helper's start
//	RESTART <n> ok|failed               the engine ended its decoder after a burst of wakes, and the helper made it again
//	AL <end> <start|-1> <adapted> <ms>  where the request after the word ending at <end> starts (the aligner, below)
//	ADAPT <n>                           the household's speaker adaptation is in use from now on
//	READY, END <n>
//
// It is the Android backend (pryon_android.go), its aligner included: echo-dot-assist's wake word aligner
// (lib/wakealign, C) runs in the helper (pryon_stream -a), which holds the audio, so the daemon stays without cgo. A
// word whose aligner model is in the chroot (pryonAlignDir: <word>-en-US.wa and the .was it names, from
// echo-dot-assist's wakealign/) is held after its accept until the helper says where its request starts, aligned in
// the 2 s around Amazon's end once half a second past it is in, through the household's speaker adaptation (kept
// beside the model, <word>-en-US.adapt) where it has one; with no answer near Amazon's end, or none 1.5 s past it,
// the request starts pryonFallback before Amazon's end, as without a model. Only the word's own keyword wakes
// ("Alexa, stop" is one wake: pryon_keyword.go), and the engine is told what plays (AudioPlayerState, audio_playback,
// AlarmState) over the helper's control fd, as pryon_props_android.go tells it in process.
// Where it runs on TECHO5's External ASP output (Amazon's front end through FrankenASP), it decides as on the Echo's
// own Fire OS.

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/feature/ring"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

const (
	pryonRate        = 16000
	pryonFallback    = pryonRate / 10 // the request starts 100 ms before Amazon's end
	pryonPropsEvery  = pryonRate / 4  // what plays is asked every quarter second of audio
	pryonHelperQueue = 100            // frames waiting for the helper (2 s); more are dropped and counted

	pryonHelperName  = "/pryon_stream"             // in the chroot
	pryonAlignAfter  = pryonRate / 2               // the aligner's window ends half a second past Amazon's end
	pryonLate        = pryonAlignAfter + pryonRate // its answer is waited for until 1 s past that
	pryonAlignLocale = "en-US"                     // the spoken language's model, as on Fire OS
	pryonAligned     = -1                          // a pryonEvent: the helper's AL line
	pryonAccept      = 2
	pryonNearMissKW  = 0
)

// pryonHelperAgain: a helper that ended is started again at most this often. A var, for tests.
var pryonHelperAgain = 10 * time.Second

// pryonHelperCmd is the helper for a model set (its manifest's path inside the chroot), its control fd being 3, with
// extra arguments (the aligner's). A var, for tests; TECHO5_PRYON_HELPER replaces "chroot <root> /pryon_stream" with a
// command of its own (a sandbox on a PC).
var pryonHelperCmd = func(manifest string, extra []string) *exec.Cmd {
	args := []string{"/usr/sbin/chroot", wake.PryonRoot(), pryonHelperName}
	if h := os.Getenv("TECHO5_PRYON_HELPER"); h != "" {
		args = strings.Fields(h)
	}
	args = append(append(args, "-m", manifest, "-c", "3"), extra...)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = []string{"LD_LIBRARY_PATH=/system/lib:/vendor/lib", "ANDROID_ROOT=/system", "ANDROID_DATA=/data", "PATH=/system/bin"}
	return cmd
}

// pryonAlignDir is where the aligner models are, inside the chroot: TECHO5_PRYON_ALIGN_DIR, or /wakealign.
func pryonAlignDir() string {
	if d := os.Getenv("TECHO5_PRYON_ALIGN_DIR"); d != "" {
		return d
	}
	return "/wakealign"
}

// pryonAlignArgs are the helper's aligner arguments for a firmware word ("amazon_alexa": -a /wakealign/alexa-en-US.wa
// -s /wakealign/alexa-en-US.adapt), none where its model is not in the chroot. A var, for tests.
var pryonAlignArgs = func(id string) []string {
	wa := path.Join(pryonAlignDir(), strings.TrimPrefix(id, "amazon_")+"-"+pryonAlignLocale+".wa")
	if _, err := os.Stat(filepath.Join(wake.PryonRoot(), wa)); err != nil {
		return nil
	}
	return []string{"-a", wa, "-s", strings.TrimSuffix(wa, ".wa") + ".adapt"}
}

// pryonProps is what the Echo plays, as the engine's client properties name it.
type pryonProps struct{ music, speech, alarm bool }

// sounding is whether anything the room hears plays: music, a reply, a ring.
func (p pryonProps) sounding() bool { return p.music || p.speech || p.alarm }

// pryonPropsNow is what plays now. A var, for tests, which have no player.
var pryonPropsNow = func() pryonProps {
	p := media.Get()
	if p.Muted() {
		return pryonProps{alarm: ring.IsSounding()}
	}
	return pryonProps{music: p.Audible(), speech: p.Speaking(), alarm: ring.IsSounding()}
}

type propsPoll struct{ fed, last atomic.Uint64 }

func (q *propsPoll) due(n int) (pryonProps, bool) {
	fed := q.fed.Add(uint64(n))
	if fed-q.last.Load() < pryonPropsEvery {
		return pryonProps{}, false
	}
	q.last.Store(fed)
	return pryonPropsNow(), true
}

type pryonEvent struct {
	kw         string
	kind       int // pryonAccept, pryonNearMissKW, or pryonAligned
	begin, end uint64

	at      int64 // pryonAligned: where the request starts on the helper's count, -1 none
	adapted bool
	took    int64 // ms
}

// pryonHelper is one wake word's helper process.
type pryonHelper struct {
	id, keyword, manifest string
	cmd                   *exec.Cmd
	ctl                   *os.File
	frames                chan []int16
	base                  uint64   // the backend's count when the helper started: its sample 0
	ownEnd                uint64   // where the word's own last accept ended, on the helper's count (pryon_stopafter.go)
	align                 []string // the aligner's arguments; none: each accept is reported at once
	pending               *uint64  // an accept's end (the helper's count) waiting for its alignment
	dropped               atomic.Uint64
	ended                 atomic.Bool
	started               time.Time

	mu     sync.Mutex
	events []pryonEvent
}

type pryonBackend struct {
	mu     sync.Mutex
	words  map[string]*pryonHelper
	scores map[string]float64
	total  uint64
	props  pryonProps
	poll   propsPoll
}

func newPryonBackend() (backend, error) {
	return &pryonBackend{words: map[string]*pryonHelper{}, scores: map[string]float64{}}, nil
}

func (b *pryonBackend) load(m wake.Model) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if h, ok := b.words[m.ID]; ok {
		h.stop()
		delete(b.words, m.ID)
	}
	manifest := strings.TrimPrefix(m.Path, wake.PryonRoot())
	h := &pryonHelper{id: m.ID, keyword: pryonKeyword(m.Path), manifest: manifest, align: pryonAlignArgs(m.ID)}
	if len(h.align) > 0 {
		slog.Info("wake word aligned", "id", m.ID, "by", h.align[1], "helper", true)
	}
	if err := b.start(h); err != nil {
		return fmt.Errorf("wake: Amazon's engine (helper) for %s: %w", m.ID, err)
	}
	b.words[m.ID] = h
	slog.Info("wake word on Amazon's engine", "id", m.ID, "phrase", m.Phrase, "model", manifest, "helper", true)
	return nil
}

// start runs the helper, with what plays as last asked.
func (b *pryonBackend) start(h *pryonHelper) error {
	cmd := pryonHelperCmd(h.manifest, h.align)
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.ExtraFiles = []*os.File{r}
	in, err := cmd.StdinPipe()
	if err != nil {
		r.Close()
		w.Close()
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		r.Close()
		w.Close()
		return err
	}
	errp, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		r.Close()
		w.Close()
		return err
	}
	r.Close()
	h.cmd, h.ctl, h.frames, h.base, h.started = cmd, w, make(chan []int16, pryonHelperQueue), b.total, time.Now()
	h.ownEnd, h.pending = 0, nil
	h.ended.Store(false)
	h.dropped.Store(0)
	h.tell(b.props)
	go h.write(in, h.frames)
	go h.read(out)
	go func() {
		sc := bufio.NewScanner(errp)
		for sc.Scan() {
			if t := sc.Text(); !strings.Contains(t, "DT_FLAGS") && !strings.Contains(t, "tzdata") {
				slog.Warn("Amazon's engine (helper)", "id", h.id, "said", t)
			}
		}
	}()
	go func() {
		err := cmd.Wait()
		h.ended.Store(true)
		slog.Warn("Amazon's engine (helper) ended", "id", h.id, "err", fmt.Sprint(err))
	}()
	return nil
}

// write feeds the helper from frames, its own channel (a restart gives the helper a new one), until stop closes it.
func (h *pryonHelper) write(in io.WriteCloser, frames <-chan []int16) {
	defer in.Close()
	buf := make([]byte, 0, 2*pryonRate/50)
	for f := range frames {
		buf = buf[:0]
		for _, s := range f {
			buf = binary.LittleEndian.AppendUint16(buf, uint16(s))
		}
		if _, err := in.Write(buf); err != nil {
			for range frames { // the helper is gone: drain until stop
			}
			return
		}
	}
}

func (h *pryonHelper) read(out io.Reader) {
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		switch {
		case len(f) == 5 && f[0] == "KW":
			kind, _ := strconv.Atoi(f[2])
			begin, _ := strconv.ParseUint(f[3], 10, 64)
			end, _ := strconv.ParseUint(f[4], 10, 64)
			h.mu.Lock()
			h.events = append(h.events, pryonEvent{kw: f[1], kind: kind, begin: begin, end: end})
			h.mu.Unlock()
		case len(f) == 5 && f[0] == "AL":
			end, _ := strconv.ParseUint(f[1], 10, 64)
			at, _ := strconv.ParseInt(f[2], 10, 64)
			took, _ := strconv.ParseInt(f[4], 10, 64)
			h.mu.Lock()
			h.events = append(h.events, pryonEvent{kind: pryonAligned, end: end, at: at, adapted: f[3] == "1", took: took})
			h.mu.Unlock()
		case len(f) == 2 && f[0] == "ADAPT":
			slog.Info("wake word aligner: speaker adaptation in use", "id", h.id, "requests", f[1])
		case len(f) > 0 && f[0] == "RESTART":
			slog.Warn("Amazon's engine ended its decoder; the helper made it again", "id", h.id, "said", strings.Join(f[1:], " "))
		case len(f) > 0 && f[0] == "READY":
			slog.Info("Amazon's engine (helper) ready", "id", h.id, "after_ms", time.Since(h.started).Milliseconds())
		}
	}
}

// tell gives the helper what plays; a helper that is gone hears nothing.
func (h *pryonHelper) tell(p pryonProps) {
	if h.ctl == nil {
		return
	}
	b := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	fmt.Fprintf(h.ctl, "AudioPlayerState=%d\naudio_playback=%d\nAlarmState=%d\n", b(p.music), b(p.music || p.speech), b(p.alarm))
}

func (h *pryonHelper) stop() {
	if h.frames != nil {
		close(h.frames)
		h.frames = nil
	}
	if h.ctl != nil {
		h.ctl.Close()
		h.ctl = nil
	}
	if h.cmd != nil && h.cmd.Process != nil && !h.ended.Load() {
		h.cmd.Process.Kill()
	}
}

func (b *pryonBackend) unload(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if h, ok := b.words[id]; ok {
		h.stop()
		delete(b.words, id)
		delete(b.scores, id)
	}
}

func (b *pryonBackend) feed(frame []int16) (map[string]float64, bool) {
	want, ask := b.poll.due(len(frame)) // the player and the ring asked outside the lock
	b.mu.Lock()
	defer b.mu.Unlock()
	if ask && want != b.props {
		slog.Info("Amazon's engine: told what plays", "music", want.music, "reply", want.speech, "alarm", want.alarm)
		b.props = want
		for _, h := range b.words {
			h.tell(want)
		}
	}
	b.total += uint64(len(frame))
	for id, h := range b.words {
		b.scores[id] = 0
		if h.ended.Load() {
			if time.Since(h.started) >= pryonHelperAgain {
				h.stop()
				if err := b.start(h); err != nil {
					slog.Error("Amazon's engine (helper) could not start again", "id", id, "err", err)
					h.started = time.Now()
				}
			}
			continue
		}
		select {
		case h.frames <- append([]int16(nil), frame...):
		default:
			if h.dropped.Add(uint64(len(frame))) == uint64(len(frame)) {
				slog.Warn("Amazon's engine (helper) is behind: audio dropped", "id", id)
			}
		}
		h.mu.Lock()
		evs := h.events
		h.events = nil
		h.mu.Unlock()
		for _, e := range evs {
			if e.kind == pryonAligned {
				if h.pending == nil || *h.pending != e.end {
					continue // its wake was reported, or "stop" took it
				}
				near := any("none near")
				if e.at >= 0 {
					near = (e.at - int64(e.end)) * 1000 / pryonRate
				}
				slog.Info("Amazon's engine: the word aligned", "end_from_amazons_ms", near, "adapted", e.adapted, "took_ms", e.took, "helper", true)
				b.report(id, h, e.end, e.at, "nothing aligned near Amazon's end")
				continue
			}
			if !pryonOwnKeyword(h.keyword, e.kw) {
				if e.kind == pryonAccept {
					if pryonIsStopAfter(e.kw, e.begin, h.ownEnd) {
						// "Alexa, stop" over something sounding; a wake still waiting for its alignment opens no turn
						if pryonStopNow(id, b.props.sounding()) && h.pending != nil {
							h.pending = nil
							slog.Info("Amazon's engine: \"stop\" before the wake was reported: no turn", "id", id)
						}
					} else {
						slog.Info("Amazon's engine: another keyword of the set, not a wake", "id", id, "keyword", e.kw)
					}
				}
				continue
			}
			end := h.base + e.end + h.dropped.Load()
			lag := float64(int64(b.total)-int64(end)) / 16
			switch e.kind {
			case pryonAccept:
				h.ownEnd = e.end
				slog.Info("Amazon's engine: accept", "id", id, "word_ms", float64(e.end-e.begin)/16, "reported_after_ms", lag)
				switch {
				case len(h.align) == 0:
					b.report(id, h, e.end, -1, "no aligner for this word")
				case h.pending == nil:
					end := e.end
					h.pending = &end // the helper aligns it once its window is in
				}
			case pryonNearMissKW:
				b.scores[id] = max(b.scores[id], NearMiss)
				slog.Info("Amazon's engine: near miss", "id", id, "reported_after_ms", lag)
			}
		}
		if h.pending != nil && b.total >= h.base+*h.pending+h.dropped.Load()+pryonLate {
			b.report(id, h, *h.pending, -1, "the aligner took over a second")
		}
	}
	return b.scores, true
}

// report says the wake (a score of 1) of the accept that ended at end, with where its request starts: at, or without
// one (-1) pryonFallback before Amazon's end; both on the helper's count. Held with mu.
func (b *pryonBackend) report(id string, h *pryonHelper, end uint64, at int64, why string) {
	h.pending = nil
	start := int64(h.base+end+h.dropped.Load()) - pryonFallback
	if at >= 0 {
		start = int64(h.base+h.dropped.Load()) + at
	} else {
		slog.Info("Amazon's engine: the request starts just before Amazon's end", "id", id, "why", why)
	}
	ago := time.Duration(int64(b.total)-start) * time.Second / pryonRate
	setSpeechFrom(id, time.Now().Add(-ago))
	b.scores[id] = 1
}

func (b *pryonBackend) failed() []string { return nil }

func (b *pryonBackend) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, h := range b.words {
		h.stop()
		delete(b.words, id)
	}
}
