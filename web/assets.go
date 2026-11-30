package web

import (
	"path"
	"sort"
)

// assetTypes is the site's whole published file set. A name missing here is
// never served, so the route table cannot grow a path the build does not carry.
var assetTypes = map[string]string{
	"favicon.svg":           "image/svg+xml",
	"favicon.ico":           "image/vnd.microsoft.icon",
	"apple-touch-icon.png":  "image/png",
	"icon-192.png":          "image/png",
	"icon-512.png":          "image/png",
	"icon-maskable-512.png": "image/png",
	"site.webmanifest":      "application/manifest+json",
	"og.png":                "image/png",
	"robots.txt":            "text/plain; charset=utf-8",
	"sitemap.xml":           "application/xml; charset=utf-8",
}

// AssetNames lists the published assets in a stable order.
func AssetNames() []string {
	names := make([]string, 0, len(assetTypes))
	for name := range assetTypes {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Asset returns one published asset. ok is false for a name outside the set or
// a file the build did not embed.
func Asset(name string) (data []byte, contentType string, ok bool) {
	contentType, ok = assetTypes[name]
	if !ok {
		return nil, "", false
	}
	b, err := pageFS.ReadFile(path.Join("static", name))
	if err != nil {
		return nil, "", false
	}
	return b, contentType, true
}
