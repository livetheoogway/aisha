// Package version identifies the running build.
package version

import (
	"fmt"
	"os"
	"runtime/debug"
	"sync"
)

// Version is set via -ldflags "-X github.com/livetheoogway/aisha/internal/version.Version=v1.2.3".
// Without ldflags (go install pkg@vX), the module version is used.
var Version = "dev"

func init() {
	if Version != "dev" {
		return
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		Version = bi.Main.Version
	}
}

var id = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return Version
	}
	st, err := os.Stat(exe)
	if err != nil {
		return Version
	}
	return fmt.Sprintf("%s+%d", Version, st.ModTime().UnixNano())
})

// ID changes whenever the binary changes; used to restart stale daemons.
func ID() string { return id() }
