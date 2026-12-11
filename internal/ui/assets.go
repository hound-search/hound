package ui

import (
	"embed"
	"io"
	"io/fs"
	"net/http"
	"os"
)

// content holds our static web server content.
//
//go:embed dist_v1
var assetsFS embed.FS

//go:embed dist_v2
var v2Assets embed.FS

func AssetsV2() (http.Handler, error) {
	s, err := fs.Sub(v2Assets, "dist_v2")
	if err != nil {
		return nil, err
	}
	return http.FileServer(http.FS(s)), nil
}

// AssetInfo loads and returns the asset info for the given name.
// It returns an error if the asset could not be found or
// could not be loaded.
func AssetInfo(name string) (os.FileInfo, error) {
	f, err := assetsFS.Open("dist_v1/" + name)
	if err != nil {
		return nil, err
	}
	return f.Stat()
}

// Asset loads and returns the asset for the given name.
// It returns an error if the asset could not be found or
// could not be loaded.
func Asset(name string) ([]byte, error) {
	f, err := assetsFS.Open("dist_v1/" + name)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(f)
}
