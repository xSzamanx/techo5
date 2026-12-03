//go:build linux && !android

package detect

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// TestPryonHelper: a stand-in for tools/pryon/pryon_stream reports STOP, then the word, then a near miss. Only the word
// wakes, once; the near miss is one; what plays reaches the helper's control fd; a helper that ends is started again.
func TestPryonHelper(t *testing.T) {
	dir := t.TempDir()
	script := `cat > /dev/null & cat <&3 >> "$CTL" & echo READY; sleep 0.2
echo "KW STOP 2 100 200"; echo "KW ALEXA 2 300 8000"; sleep 0.2; echo "KW ALEXA 0 9000 9500"; sleep "${HOLD:-30}"`
	was, wasNow, wasAgain := pryonHelperCmd, pryonPropsNow, pryonHelperAgain
	defer func() { pryonHelperCmd, pryonPropsNow, pryonHelperAgain = was, wasNow, wasAgain }()
	hold := "30"
	pryonHelperCmd = func(manifest string, _ []string) *exec.Cmd {
		cmd := exec.Command("/bin/sh", "-c", script)
		cmd.Env = []string{"CTL=" + filepath.Join(dir, "ctl"), "HOLD=" + hold, "PATH=/usr/bin:/bin"}
		return cmd
	}
	playing := false
	pryonPropsNow = func() pryonProps { return pryonProps{music: playing} }

	be, _ := newPryonBackend()
	b := be.(*pryonBackend)
	defer b.close()
	if err := b.load(wake.Model{ID: "amazon_alexa", Phrase: "Alexa (Amazon)", Path: "/r/system/local/models/keyword/en-US/ALEXA/pryon.manifest"}); err != nil {
		t.Fatal(err)
	}
	wakes, near := 0, 0
	frame := make([]int16, 320)
	feed := func(d time.Duration) {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			s, _ := b.feed(frame)
			switch s["amazon_alexa"] {
			case 1:
				wakes++
			case NearMiss:
				near++
			}
		}
	}
	feed(time.Second)
	if wakes != 1 || near != 1 {
		t.Fatalf("%d wakes and %d near misses, want 1 and 1 (STOP is no wake)", wakes, near)
	}
	playing = true
	feed(500 * time.Millisecond)
	ctl, _ := os.ReadFile(filepath.Join(dir, "ctl"))
	if !strings.Contains(string(ctl), "AudioPlayerState=1\naudio_playback=1\nAlarmState=0\n") {
		t.Fatalf("what plays did not reach the helper: %q", ctl)
	}

	// a helper that ends is started again, and wakes again
	hold, pryonHelperAgain = "0", 300*time.Millisecond
	b.unload("amazon_alexa")
	if err := b.load(wake.Model{ID: "amazon_alexa", Phrase: "Alexa (Amazon)", Path: "/r/system/local/models/keyword/en-US/ALEXA/pryon.manifest"}); err != nil {
		t.Fatal(err)
	}
	wakes = 0
	feed(2 * time.Second)
	if wakes < 2 {
		t.Fatalf("%d wakes over two runs of an ending helper, want at least 2", wakes)
	}
}

// TestPryonHelperReal: the real helper and the firmware's libpryon (a sandbox on a PC, or the Echo itself) on a
// recording with the word in it, fed at the pace audio comes: it wakes. Runs only where given:
//
//	TECHO5_PRYON_ROOT    the folder with the firmware's /system (and /pryon_stream)
//	TECHO5_PRYON_HELPER  how to run the helper there, when not "chroot <root> /pryon_stream" (bwrap + qemu-arm on a PC)
//	TECHO5_PRYON_WORD_WAV a 16 kHz mono 16-bit recording with the word in it once
func TestPryonHelperReal(t *testing.T) {
	wav := os.Getenv("TECHO5_PRYON_WORD_WAV")
	if wav == "" || os.Getenv("TECHO5_PRYON_ROOT") == "" {
		t.Skip("TECHO5_PRYON_ROOT and TECHO5_PRYON_WORD_WAV not given")
	}
	raw, err := os.ReadFile(wav)
	if err != nil || len(raw) < 44 {
		t.Fatal("no recording", err)
	}
	pcm := raw[44:]
	samples := make([]int16, len(pcm)/2)
	for i := range samples {
		samples[i] = int16(uint16(pcm[2*i]) | uint16(pcm[2*i+1])<<8)
	}
	was := pryonPropsNow
	defer func() { pryonPropsNow = was }()
	pryonPropsNow = func() pryonProps { return pryonProps{} }
	be, _ := newPryonBackend()
	b := be.(*pryonBackend)
	defer b.close()
	manifest := filepath.Join(wake.PryonRoot(), "system/local/models/keyword/en-US/ALEXA/pryon.manifest")
	if err := b.load(wake.Model{ID: "amazon_alexa", Phrase: "Alexa (Amazon)", Path: manifest}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second) // the model set loads before audio counts
	wakes := 0
	start := time.Now()
	for at := 0; at+320 <= len(samples)+2*pryonRate; at += 320 {
		if d := time.Until(start.Add(time.Duration(at) * time.Second / pryonRate)); d > 0 {
			time.Sleep(d)
		}
		in := make([]int16, 320)
		if at+320 <= len(samples) {
			in = samples[at : at+320]
		}
		if s, _ := b.feed(in); s["amazon_alexa"] == 1 {
			wakes++
		}
	}
	t.Logf("%d wakes", wakes)
	if wakes != 1 {
		t.Fatalf("%d wakes, want 1", wakes)
	}
}

// TestPryonHelperStopAfterWake: "Alexa, stop" (the word, then the set's STOP a quarter second after it) wakes once,
// and the STOP is handed on only while something sounds; a STOP long after the word is neither.
func TestPryonHelperStopAfterWake(t *testing.T) {
	script := `cat > /dev/null & cat <&3 > /dev/null & echo READY; sleep 0.3
echo "KW ALEXA 2 300 8000"; echo "KW STOP 2 12000 18000"; echo "KW STOP 2 90000 96000"; sleep 30`
	was, wasNow, wasStop := pryonHelperCmd, pryonPropsNow, pryonStop
	defer func() { pryonHelperCmd, pryonPropsNow, pryonStop = was, wasNow, wasStop }()
	pryonHelperCmd = func(string, []string) *exec.Cmd {
		cmd := exec.Command("/bin/sh", "-c", script)
		cmd.Env = []string{"PATH=/usr/bin:/bin"}
		return cmd
	}
	stops := make(chan struct{}, 4)
	pryonStop = func() { stops <- struct{}{} }
	for _, c := range []struct {
		name  string
		props pryonProps
		want  int
	}{{"over music", pryonProps{music: true}, 1}, {"over a ring", pryonProps{alarm: true}, 1}, {"nothing sounding", pryonProps{}, 0}} {
		t.Run(c.name, func(t *testing.T) {
			pryonPropsNow = func() pryonProps { return c.props }
			be, _ := newPryonBackend()
			b := be.(*pryonBackend)
			defer b.close()
			if err := b.load(wake.Model{ID: "amazon_alexa", Phrase: "Alexa (Amazon)", Path: "/r/system/local/models/keyword/en-US/ALEXA/pryon.manifest"}); err != nil {
				t.Fatal(err)
			}
			frame, wakes := make([]int16, 320), 0
			for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
				if s, _ := b.feed(frame); s["amazon_alexa"] == 1 {
					wakes++
				}
			}
			time.Sleep(100 * time.Millisecond)
			if got := len(stops); wakes != 1 || got != c.want {
				t.Fatalf("%d wakes and %d stops, want 1 and %d", wakes, got, c.want)
			}
			for len(stops) > 0 {
				<-stops
			}
		})
	}
}

// TestPryonHelperStopReal: the real helper and libpryon on "Alexa ... stop." said TECHO5_PRYON_STOP_TIMES times
// (TECHO5_PRYON_STOP_WAV), with music playing: one wake and one stop each. Runs only where given, as
// TestPryonHelperReal.
func TestPryonHelperStopReal(t *testing.T) {
	wav := os.Getenv("TECHO5_PRYON_STOP_WAV")
	if wav == "" || os.Getenv("TECHO5_PRYON_ROOT") == "" {
		t.Skip("TECHO5_PRYON_ROOT and TECHO5_PRYON_STOP_WAV not given")
	}
	times := 1
	if s := os.Getenv("TECHO5_PRYON_STOP_TIMES"); s != "" {
		times = int(s[0] - '0')
	}
	raw, err := os.ReadFile(wav)
	if err != nil || len(raw) < 44 {
		t.Fatal("no recording", err)
	}
	pcm := raw[44:]
	samples := make([]int16, len(pcm)/2)
	for i := range samples {
		samples[i] = int16(uint16(pcm[2*i]) | uint16(pcm[2*i+1])<<8)
	}
	was, wasStop := pryonPropsNow, pryonStop
	defer func() { pryonPropsNow, pryonStop = was, wasStop }()
	pryonPropsNow = func() pryonProps { return pryonProps{music: true} }
	stops := make(chan struct{}, 16)
	pryonStop = func() { stops <- struct{}{} }
	be, _ := newPryonBackend()
	b := be.(*pryonBackend)
	defer b.close()
	manifest := filepath.Join(wake.PryonRoot(), "system/local/models/keyword/en-US/ALEXA/pryon.manifest")
	if err := b.load(wake.Model{ID: "amazon_alexa", Phrase: "Alexa (Amazon)", Path: manifest}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	wakes := 0
	start := time.Now()
	for at := 0; at+320 <= len(samples)+2*pryonRate; at += 320 {
		if d := time.Until(start.Add(time.Duration(at) * time.Second / pryonRate)); d > 0 {
			time.Sleep(d)
		}
		in := make([]int16, 320)
		if at+320 <= len(samples) {
			in = samples[at : at+320]
		}
		if s, _ := b.feed(in); s["amazon_alexa"] == 1 {
			wakes++
		}
	}
	time.Sleep(100 * time.Millisecond)
	t.Logf("%d wakes and %d stops for %d \"Alexa, stop\"", wakes, len(stops), times)
	if wakes != times || len(stops) != times {
		t.Fatalf("%d wakes and %d stops, want %d each", wakes, len(stops), times)
	}
}

// TestPryonHelperAligned: with an aligner, an accept is held until the helper says where its request starts, and the
// wake is reported with that start; with no answer it is reported 1.5 s past Amazon's end with the fallback; "Alexa,
// stop" over music while it is held opens no turn.
func TestPryonHelperAligned(t *testing.T) {
	was, wasNow, wasStop, wasAlign := pryonHelperCmd, pryonPropsNow, pryonStop, pryonAlignArgs
	defer func() { pryonHelperCmd, pryonPropsNow, pryonStop, pryonAlignArgs = was, wasNow, wasStop, wasAlign }()
	pryonAlignArgs = func(string) []string { return []string{"-a", "/wakealign/alexa-en-US.wa"} }
	stops := make(chan struct{}, 4)
	pryonStop = func() { stops <- struct{}{} }
	pryonPropsNow = func() pryonProps { return pryonProps{music: true} }
	for _, c := range []struct {
		name, lines      string
		wakes            int
		earliest, latest time.Duration // when the wake may come
		start            int64         // the request's start on the helper's count, as reported
	}{
		{"aligned", `echo "KW ALEXA 2 300 8000"; sleep 0.5; echo "AL 8000 10400 1 140"`, 1, 850 * time.Millisecond, 1500 * time.Millisecond, 10400},
		{"no answer", `echo "KW ALEXA 2 300 8000"`, 1, 1700 * time.Millisecond, 2600 * time.Millisecond, 8000 - pryonFallback},
		{"stop takes it", `echo "KW ALEXA 2 300 8000"; echo "KW STOP 2 12000 18000"; sleep 0.5; echo "AL 8000 10400 1 140"`, 0, 0, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			script := `cat > /dev/null & cat <&3 > /dev/null & echo READY; sleep 0.4; ` + c.lines + `; sleep 30`
			pryonHelperCmd = func(string, []string) *exec.Cmd {
				cmd := exec.Command("/bin/sh", "-c", script)
				cmd.Env = []string{"PATH=/usr/bin:/bin"}
				return cmd
			}
			be, _ := newPryonBackend()
			b := be.(*pryonBackend)
			defer b.close()
			if err := b.load(wake.Model{ID: "amazon_alexa", Phrase: "Alexa (Amazon)", Path: "/r/system/local/models/keyword/en-US/ALEXA/pryon.manifest"}); err != nil {
				t.Fatal(err)
			}
			frame, wakes, began := make([]int16, 320), 0, time.Now()
			for end := began.Add(3 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
				s, _ := b.feed(frame)
				if s["amazon_alexa"] != 1 {
					continue
				}
				wakes++
				if at := time.Since(began); at < c.earliest || at > c.latest {
					t.Errorf("woke after %v, want between %v and %v", at, c.earliest, c.latest)
				}
				want := time.Now().Add(-time.Duration(int64(b.total)-c.start) * time.Second / pryonRate)
				if got, ok := takeSpeechFrom("amazon_alexa"); !ok || got.Sub(want).Abs() > 50*time.Millisecond {
					t.Errorf("request starts %v off the reported start", got.Sub(want))
				}
			}
			if wakes != c.wakes {
				t.Fatalf("%d wakes, want %d", wakes, c.wakes)
			}
			for len(stops) > 0 {
				<-stops
			}
		})
	}
}
