//go:build spot || panel

package update

// The fork publishes nothing for these builds: they keep the upstream channels and key.

func forkURL(Channel) string { return "" }

func verifyManifest(body, sig []byte) error { return verify(body, sig, releaseKey) }

func verifyCatalog(body, sig []byte) error { return verify(body, sig, releaseKey) }
