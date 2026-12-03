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

// TestPryonHelper: a stand-in for tools/pryon_stream reports STOP, then the word, then a near miss. Only the word
// wakes, once; the near miss is one; what plays reaches the helper's control fd; a helper that ends is started again.
func TestPryonHelper(t *testing.T) {
	dir := t.TempDir()
	script := `cat > /dev/null & cat <&3 >> "$CTL" & echo READY; sleep 0.2
echo "KW STOP 2 100 200"; echo "KW ALEXA 2 300 8000"; sleep 0.2; echo "KW ALEXA 0 9000 9500"; sleep "${HOLD:-30}"`
	was, wasNow, wasAgain := pryonHelperCmd, pryonPropsNow, pryonHelperAgain
	defer func() { pryonHelperCmd, pryonPropsNow, pryonHelperAgain = was, wasNow, wasAgain }()
	hold := "30"
	pryonHelperCmd = func(manifest string) *exec.Cmd {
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
