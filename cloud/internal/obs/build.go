package obs

import (
	"runtime"
	"runtime/debug"
	"sync"
)

// Version is the release, set at build time with
// -ldflags "-X github.com/nexiq/signage/cloud/internal/obs.Version=v1.2.3".
var Version = "dev"

// Build describes the running binary.
type Build struct {
	Version   string `json:"version"`
	Revision  string `json:"revision,omitempty"`
	Modified  bool   `json:"modified,omitempty"`
	GoVersion string `json:"go_version"`
}

// BuildInfo returns the version and the VCS revision the binary was built from.
var BuildInfo = sync.OnceValue(func() Build {
	b := Build{Version: Version, GoVersion: runtime.Version()}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				b.Revision = s.Value
			case "vcs.modified":
				b.Modified = s.Value == "true"
			}
		}
	}
	return b
})
