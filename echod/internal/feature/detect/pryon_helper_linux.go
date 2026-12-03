//go:build linux && !android

package detect

// Amazon's Pryon on TECHO5 Linux. The engine is an Echo's own firmware library (bionic, for Fire OS), which a musl
// build without cgo cannot load, so each wake word runs it in a helper process: technolexa's tools/pryon_stream, in a
// chroot holding the firmware's /system (wake.PryonRoot; /proc, /sys and /dev bound in by whoever made it). The audio
// goes to the helper's stdin, its results come back one line each:
//
//	KW <keyword> <type> <begin> <end>   type 2 an accept, 0 a near miss; samples from the helper's start
//	RESTART <n> ok|failed               the engine ended its decoder after a burst of wakes, and the helper made it again
//	READY, END <n>
//
// It is the Android backend (pryon_android.go) without the aligner (a cgo library): the request starts pryonFallback
// before Amazon's end. Only the word's own keyword wakes ("Alexa, stop" is one wake, as patch 0007 there), and the engine
// is told what plays (AudioPlayerState, audio_playback, AlarmState) over the helper's control fd, as patch 0005 there.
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

	pryonHelperName = "/pryon_stream" // in the chroot
	pryonAccept     = 2
	pryonNearMissKW = 0
)

// pryonHelperAgain: a helper that ended is started again at most this often. A var, for tests.
var pryonHelperAgain = 10 * time.Second

// pryonHelperCmd is the helper for a model set (its manifest's path inside the chroot), its control fd being 3. A var,
// for tests; TECHO5_PRYON_HELPER replaces "chroot <root> /pryon_stream" with a command of its own (a sandbox on a PC).
var pryonHelperCmd = func(manifest string) *exec.Cmd {
	args := []string{"/usr/sbin/chroot", wake.PryonRoot(), pryonHelperName}
	if h := os.Getenv("TECHO5_PRYON_HELPER"); h != "" {
		args = strings.Fields(h)
	}
	args = append(args, "-m", manifest, "-c", "3")
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = []string{"LD_LIBRARY_PATH=/system/lib:/vendor/lib", "ANDROID_ROOT=/system", "ANDROID_DATA=/data", "PATH=/system/bin"}
	return cmd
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
	kind       int
	begin, end uint64
}

// pryonHelper is one wake word's helper process.
type pryonHelper struct {
	id, keyword, manifest string
	cmd                   *exec.Cmd
	ctl                   *os.File
	frames                chan []int16
	base                  uint64 // the backend's count when the helper started: its sample 0
	ownEnd                uint64 // where the word's own last accept ended, on the helper's count (pryon_stopafter.go)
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
	h := &pryonHelper{id: m.ID, keyword: pryonKeyword(m.Path), manifest: manifest}
	if err := b.start(h); err != nil {
		return fmt.Errorf("wake: Amazon's engine (helper) for %s: %w", m.ID, err)
	}
	b.words[m.ID] = h
	slog.Info("wake word on Amazon's engine", "id", m.ID, "phrase", m.Phrase, "model", manifest, "helper", true)
	return nil
}

// start runs the helper, with what plays as last asked.
func (b *pryonBackend) start(h *pryonHelper) error {
	cmd := pryonHelperCmd(h.manifest)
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
	h.ownEnd = 0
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
			h.events = append(h.events, pryonEvent{f[1], kind, begin, end})
			h.mu.Unlock()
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
			if !pryonOwnKeyword(h.keyword, e.kw) {
				if e.kind == pryonAccept {
					if pryonIsStopAfter(e.kw, e.begin, h.ownEnd) {
						pryonStopNow(id, b.props.sounding()) // "Alexa, stop" over something sounding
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
				at := int64(end) - pryonFallback
				ago := time.Duration(int64(b.total)-at) * time.Second / pryonRate
				setSpeechFrom(id, time.Now().Add(-ago))
				b.scores[id] = 1
			case pryonNearMissKW:
				b.scores[id] = max(b.scores[id], NearMiss)
				slog.Info("Amazon's engine: near miss", "id", id, "reported_after_ms", lag)
			}
		}
	}
	return b.scores, true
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
