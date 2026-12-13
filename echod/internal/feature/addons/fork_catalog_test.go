//go:build !spot && !panel

package addons

import (
	"strings"
	"testing"
)

func TestForkCatalogURLs(t *testing.T) {
	for _, u := range []string{catalogURL, catalogV2URL} {
		if !strings.HasPrefix(u, forkCatalogs) {
			t.Errorf("%s is not the fork's catalog", u)
		}
	}
	if !strings.HasSuffix(catalogV2URL, "/catalog-v2.json") || !strings.HasSuffix(catalogURL, "/catalog.json") {
		t.Errorf("catalog URLs: %s, %s", catalogURL, catalogV2URL)
	}
}
