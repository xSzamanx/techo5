//go:build dot

package update

// forkChannel is the rolling release the fork's Echo Dot builds are announced in (fork.go). The Dot 2
// and Dot 3 read the same manifest: each takes its own entry from it.
const forkChannel = "aww-dot"
