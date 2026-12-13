//go:build !spot && !panel

package update

// This fork (xSzamanx/techo5) publishes its own builds, with Amazon's wake words, and its devices
// update from there rather than from HuskerMinion's releases. The fork's release workflow
// (.github/workflows/fork-release.yml) takes each upstream release, swaps in its own daemon, and
// signs the manifest with the fork's key.
//
// Each device line has a rolling release of its own (forkChannel), holding only manifest.json and
// its signature, replaced on every fork release. GitHub's "latest" cannot be used: the Show and Dot
// lines share this one repository.

// forkReleases is where the fork's releases are published.
const forkReleases = "https://github.com/xSzamanx/techo5/releases"

// forkKey is the public half of the fork's release signing key.
const forkKey = "M5OrI/N0OLdOCVYfKhHsny7UhK9nEdczl7A3KNYi67M="

// forkURL is the fork's manifest for a channel: <forkChannel> for stable, <forkChannel>-dev for dev.
func forkURL(c Channel) string {
	tag := forkChannel
	if c == Dev {
		tag += "-dev"
	}
	return forkReleases + "/download/" + tag + "/manifest.json"
}

// verifyCatalog takes an add-on catalog (its domain and bytes) signed by the fork's key, as the fork
// publishes it (feature/addons/fork_catalog.go), or by the upstream release key.
func verifyCatalog(body, sig []byte) error {
	if err := verify(body, sig, forkKey); err == nil {
		return nil
	}
	return verify(body, sig, releaseKey)
}

// verifyManifest takes a manifest signed by the fork's key. One signed by the upstream release key
// is still believed, so a manifest the fork republishes unchanged needs no signature of its own.
func verifyManifest(body, sig []byte) error {
	if err := verify(body, sig, forkKey); err == nil {
		return nil
	}
	return verify(body, sig, releaseKey)
}
