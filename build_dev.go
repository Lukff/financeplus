//go:build !production

package main

// devBuild is true for `wails3 dev`, `go run` and `go build` without the production tag, so such a
// build gets its own single-instance id and runs next to an installed copy.
const devBuild = true
