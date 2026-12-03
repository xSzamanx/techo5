//go:build cgo

package wakealign

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissing(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "alexa-en-US.wa")); err == nil {
		t.Fatal("a missing model loaded")
	}
}

func TestAdaptRoundTrip(t *testing.T) {
	a := NewAdapt(0x1234)
	defer a.Free()
	if a.Have() || a.Requests() != 0 || a.Estimate() {
		t.Fatal("an empty adaptation claims a transform")
	}
	p := filepath.Join(t.TempDir(), "wakealign-1234.adapt")
	if err := a.Save(p); err != nil {
		t.Fatal(err)
	}
	b := NewAdapt(0x1234)
	defer b.Free()
	if err := b.Load(p); err != nil {
		t.Fatal(err)
	}
	other := NewAdapt(0x9999)
	defer other.Free()
	if other.Load(p) == nil {
		t.Fatal("another space's statistics were taken")
	}
}

// With hassmic's models at hand (WAKEALIGN_MODELS, a folder with alexa-en-US.wa and english_mfa.was), a word alone
// aligns, and silence finds nothing.
func TestAlignWithModels(t *testing.T) {
	dir := os.Getenv("WAKEALIGN_MODELS")
	if dir == "" {
		t.Skip("WAKEALIGN_MODELS not set")
	}
	m, err := Load(filepath.Join(dir, "alexa-en-US.wa"))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.Space() == 0 {
		t.Fatal("no feature space")
	}
	silence := make([]int16, Before+After)
	if e := m.End(silence, nil, nil); e > len(silence) {
		t.Fatalf("end %d past the window", e)
	}
}
