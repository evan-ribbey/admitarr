// Package admitarr embeds distribution notices in the single executable.
package admitarr

import _ "embed"

//go:embed LICENSE
var License string
