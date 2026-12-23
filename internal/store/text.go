package store

import (
	"strings"

	"golang.org/x/net/html"
)

// StripHTML returns the plain text of an HTML fragment — the single
// definition of an entry's searchable text. Matching or indexing the
// raw HTML would also hit tag and attribute names, so a term like
// "class" or "table" would match every entry. The content filter
// (called from fetch) and the search index strip the same
// content_html string, so their notions of "the content" cannot
// drift apart.
func StripHTML(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	z := html.NewTokenizer(strings.NewReader(s))
	for {
		switch z.Next() {
		case html.TextToken:
			b.Write(z.Text())
		case html.ErrorToken:
			// io.EOF ends the loop; a malformed tail yields what
			// was read so far, which is all a match needs.
			return b.String()
		}
	}
}
