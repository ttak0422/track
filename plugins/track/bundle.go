// Package trackplugin ships the same agent skills in plain Go builds and the plugin.
package trackplugin

import (
	"embed"
	"io/fs"
)

//go:embed skills
var files embed.FS

// Skills exposes the skill directories without plugin or marketplace metadata.
func Skills() fs.FS {
	bundle, err := fs.Sub(files, "skills")
	if err != nil {
		panic(err) // constant, valid embed path
	}
	return bundle
}
