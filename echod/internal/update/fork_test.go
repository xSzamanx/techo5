//go:build !spot && !panel

package update

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"
)

func TestForkChannels(t *testing.T) {
	if got, want := Stable.URL(), forkReleases+"/download/"+forkChannel+"/manifest.json"; got != want {
		t.Errorf("stable: %s, want %s", got, want)
	}
	if got, want := Dev.URL(), forkReleases+"/download/"+forkChannel+"-dev/manifest.json"; got != want {
		t.Errorf("dev: %s, want %s", got, want)
	}
	if k, err := base64.StdEncoding.DecodeString(forkKey); err != nil || len(k) != ed25519.PublicKeySize {
		t.Errorf("forkKey is not an ed25519 public key: %v", err)
	}
}

func TestForkManifestKeys(t *testing.T) {
	body := []byte(`{"version":"v9.9.9"}`)
	seed, pub := testKey(t)
	sig, err := Sign(body, seed)
	if err != nil {
		t.Fatal(err)
	}
	restore := releaseKey
	t.Cleanup(func() { releaseKey = restore })
	releaseKey = pub
	if err := verifyManifest(body, []byte(sig)); err != nil {
		t.Errorf("a manifest signed by the upstream key was refused: %v", err)
	}
	_, other := testKey(t)
	releaseKey = other
	if err := verifyManifest(body, []byte(sig)); err == nil {
		t.Error("a manifest signed by neither key was taken")
	}
}
