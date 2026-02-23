package buildinfo

import (
	"runtime/debug"
)

func Version() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		if info.Main.Version != "" {
			return info.Main.Version
		}
	}
	return "devel"
}
