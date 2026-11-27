package version

import "fmt"

var (
	Version   = "0.1.0-dev"
	Commit    = "none"
	BuildDate = "unknown"
)

func Summary(binary string) string {
	return fmt.Sprintf("%s %s (commit=%s, built=%s)", binary, Version, Commit, BuildDate)
}
