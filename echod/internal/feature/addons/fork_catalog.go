//go:build !spot && !panel

package addons

// This fork (xSzamanx/techo5) publishes its own add-on catalog: upstream's, as HuskerMinion signed and
// published it, with the fork's add-ons added (techo5-aww, Amazon's wake words), signed with the fork's
// key at upstream's serial (.github/workflows/fork-addons.yml). Its Show and Dot builds read it from the
// rolling release aww-addons, and believe it signed by the fork's key or the upstream one
// (update.VerifyCatalog). Spot and panel builds keep upstream's catalog.

// forkCatalogs is where the fork's catalog is published.
const forkCatalogs = "https://github.com/xSzamanx/techo5/releases/download/aww-addons/"

func init() {
	catalogURL = forkCatalogs + "catalog.json"
	catalogV2URL = forkCatalogs + "catalog-v2.json"
}
