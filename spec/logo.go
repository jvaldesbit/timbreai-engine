package spec

import (
	"regexp"
)

// ownLogo is an icon uploaded in the panel, or one that comes with the website.
var ownLogo = regexp.MustCompile(`^(/v1/logos/[0-9a-f]{64}\.png|/logos/[a-z0-9.-]+\.webp)$`)

func IsLogoPath(path string) bool { return ownLogo.MatchString(path) }
