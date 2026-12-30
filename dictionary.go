package gorelease

import _ "embed"

//go:embed lang.json
var dictionary []byte

// Dictionary is this package's lang.json: the texts of the DEPLOY steps its CIs ask for. A terminal program that shows
// them loads it.
// Example: err := lang.Load(devtui.Dictionary(), gorelease.Dictionary())
func Dictionary() []byte { return dictionary }
