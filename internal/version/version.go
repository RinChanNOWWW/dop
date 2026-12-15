package version

import "fmt"

var (
	Version   = "0.1.0"
	Commit    = "none"
	BuildTime = "unknown"
)

func Full() string {
	return fmt.Sprintf("dop %s (commit: %s, built: %s)", Version, Commit, BuildTime)
}
