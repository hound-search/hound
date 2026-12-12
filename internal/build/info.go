package build

import (
	"runtime/debug"
	"time"

	"github.com/blang/semver/v4"
	"github.com/kellegous/buildname"
)

type Info struct {
	Version    semver.Version `json:"version"`
	CommitTime time.Time      `json:"commit_time"`
	SHA        string         `json:"sha"`
	Name       string         `json:"name"`
}

func ReadInfo() *Info {
	info := &Info{}
	build, ok := debug.ReadBuildInfo()
	if !ok {
		return info
	}

	info.Version, _ = semver.ParseTolerant(build.Main.Version)
	for _, setting := range build.Settings {
		switch setting.Key {
		case "vcs.revision":
			info.SHA = setting.Value
		case "vcs.time":
			info.CommitTime, _ = time.Parse(time.RFC3339, setting.Value)
		}
	}
	if info.SHA != "" {
		info.Name = buildname.FromVersion(info.SHA)
	}
	return info
}
