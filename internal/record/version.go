package record

import (
	"regexp"
	"strings"
)

var fullVersion = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+$`)

// FullVersion is the X.Y.Z a record's version names, without any leading v, and whether it
// names one. Only a full version is compared with the running program.
func FullVersion(version string) (string, bool) {
	if !fullVersion.MatchString(version) {
		return "", false
	}

	return strings.TrimPrefix(version, "v"), true
}
