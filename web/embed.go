// Package web embeds the MFR user interface.
package web

import (
	"embed"
	"fmt"
	"strings"
)

//go:embed index.html style.css app.js i18n.js
var files embed.FS

// inlines lists the asset references in index.html and how to inline
// them. The window loads the page without a base URL (load_html with a
// null base), so relative references to local files cannot resolve.
var inlines = []struct {
	tag  string
	file string
	wrap func(string) string
}{
	{
		tag:  `<link rel="stylesheet" href="style.css">`,
		file: "style.css",
		wrap: func(css string) string { return "<style>\n" + css + "\n</style>" },
	},
	{
		tag:  `<script src="i18n.js"></script>`,
		file: "i18n.js",
		wrap: func(js string) string { return "<script>\n" + js + "\n</script>" },
	},
	{
		tag:  `<script src="app.js"></script>`,
		file: "app.js",
		wrap: func(js string) string { return "<script>\n" + js + "\n</script>" },
	},
}

// Page returns the complete HTML document with CSS and JS inlined.
func Page() (string, error) {
	raw, err := files.ReadFile("index.html")
	if err != nil {
		return "", fmt.Errorf("web: read index.html: %w", err)
	}
	page := string(raw)
	for _, in := range inlines {
		asset, err := files.ReadFile(in.file)
		if err != nil {
			return "", fmt.Errorf("web: read %s: %w", in.file, err)
		}
		if !strings.Contains(page, in.tag) {
			return "", fmt.Errorf("web: %s is not referenced by index.html", in.file)
		}
		page = strings.Replace(page, in.tag, in.wrap(string(asset)), 1)
	}
	return page, nil
}
