package spec

import (
	"strings"
)

// BareDomain drops a leading www.: both names count as the same site.
func BareDomain(d string) string { return strings.TrimPrefix(strings.ToLower(d), "www.") }
