// Package assets builds cache-busting URLs for files served from the static directory.
package assets

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Dir is the directory on disk served under URLPrefix.
var Dir = "web/static"

// URLPrefix is the URL path the static directory is served under.
const URLPrefix = "/static/"

// startupVersion is used when a file's modification time cannot be read.
var startupVersion = strconv.FormatInt(time.Now().Unix(), 36)

// URL returns the public URL of a static file with a version query string,
// e.g. URL("css/styles.css") → "/static/css/styles.css?v=lq3x9k2".
//
// The version is the file's modification time, so editing a file changes its
// URL and browsers fetch the new copy instead of a cached one.
func URL(name string) string {
	name = strings.TrimPrefix(name, "/")
	return URLPrefix + name + "?v=" + version(name)
}

func version(name string) string {
	info, err := os.Stat(filepath.Join(Dir, filepath.FromSlash(name)))
	if err != nil {
		return startupVersion
	}
	return strconv.FormatInt(info.ModTime().UnixNano(), 36)
}
