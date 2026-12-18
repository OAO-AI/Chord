package main

import (
	"embed"
	"io/fs"
)

//go:embed web/* assets/icon.ico assets/icon.svg
var embeddedFS embed.FS

func mustAsset(name string) []byte {
	b, err := fs.ReadFile(embeddedFS, name)
	if err != nil {
		panic("missing embedded asset " + name + ": " + err.Error())
	}
	return b
}

var (
	iconICOData = mustAsset("assets/icon.ico")
	iconSVGData = mustAsset("assets/icon.svg")
)

func webSubFS() fs.FS {
	sub, err := fs.Sub(embeddedFS, "web")
	if err != nil {
		panic(err)
	}
	return sub
}
