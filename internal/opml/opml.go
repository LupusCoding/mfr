// Package opml reads and writes OPML 2.0 feed subscription lists.
package opml

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// Subscription is one feed entry from an OPML document.
type Subscription struct {
	Title   string
	XMLURL  string
	HTMLURL string
	// Folder is the top-level folder outline the feed sits under,
	// Subfolder the nested one; both empty mean the document root.
	// OPML nesting deeper than two levels is clamped to the two
	// outermost, matching MFR's one-level-below-root folders.
	Folder    string
	Subfolder string
}

// Parse reads an OPML document and returns every subscription it
// contains, with its folder path filled in. Folder outlines are
// followed recursively; a folder heading without feeds contributes
// nothing (there is nothing to subscribe to).
func Parse(r io.Reader) ([]Subscription, error) {
	dec := xml.NewDecoder(r)
	var subs []Subscription
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return subs, nil
		}
		if err != nil {
			return nil, fmt.Errorf("opml: parse: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok || !strings.EqualFold(start.Name.Local, "outline") {
			continue
		}
		// Walk the element's subtree so nested outlines (folders)
		// are visited with their ancestry intact.
		node, err := parseOutline(dec, start)
		if err != nil {
			return nil, err
		}
		flattenOutline(node, nil, &subs)
	}
}

// outlineNode is one parsed outline element: a feed subscription or
// a folder heading with its children.
type outlineNode struct {
	sub      *Subscription
	name     string // folder heading name
	children []outlineNode
}

// parseOutline reads one outline element and everything nested
// inside it, down to its matching end tag.
func parseOutline(dec *xml.Decoder, start xml.StartElement) (outlineNode, error) {
	var node outlineNode
	if sub, ok := subscriptionOf(start); ok {
		node.sub = &sub
	} else {
		node.name = folderNameOf(start)
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			return node, fmt.Errorf("opml: parse: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if strings.EqualFold(t.Name.Local, "outline") {
				child, err := parseOutline(dec, t)
				if err != nil {
					return node, err
				}
				node.children = append(node.children, child)
			}
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, "outline") {
				return node, nil
			}
		}
	}
}

// flattenOutline appends the feeds below node to out. path carries
// the folder names from the document root and is capped at two
// levels, so a feed under A/B/C keeps Folder=A, Subfolder=B.
func flattenOutline(node outlineNode, path []string, out *[]Subscription) {
	if node.sub != nil {
		sub := *node.sub
		if len(path) > 0 {
			sub.Folder = path[0]
		}
		if len(path) > 1 {
			sub.Subfolder = path[1]
		}
		*out = append(*out, sub)
		return
	}
	if len(node.children) == 0 || node.name == "" {
		return // folder heading with nothing in it
	}
	next := path
	if len(path) < 2 {
		next = append(append([]string{}, path...), node.name)
	}
	for _, child := range node.children {
		flattenOutline(child, next, out)
	}
}

// folderNameOf extracts a folder heading's name from an outline
// start tag: the text attribute wins, title is the fallback — the
// same precedence subscriptionOf uses for feed titles.
func folderNameOf(start xml.StartElement) string {
	var name string
	for _, attr := range start.Attr {
		switch {
		case strings.EqualFold(attr.Name.Local, "text"):
			name = strings.TrimSpace(attr.Value)
		case strings.EqualFold(attr.Name.Local, "title") && name == "":
			name = strings.TrimSpace(attr.Value)
		}
	}
	return name
}

// subscriptionOf extracts a subscription from an outline start tag.
// Real-world files vary the attribute casing (xmlUrl vs XMLURL), so
// matching is case-insensitive.
func subscriptionOf(start xml.StartElement) (Subscription, bool) {
	var sub Subscription
	for _, attr := range start.Attr {
		switch {
		case strings.EqualFold(attr.Name.Local, "xmlurl"):
			sub.XMLURL = strings.TrimSpace(attr.Value)
		case strings.EqualFold(attr.Name.Local, "htmlurl"):
			sub.HTMLURL = strings.TrimSpace(attr.Value)
		case strings.EqualFold(attr.Name.Local, "text"):
			sub.Title = strings.TrimSpace(attr.Value)
		case strings.EqualFold(attr.Name.Local, "title") && sub.Title == "":
			sub.Title = strings.TrimSpace(attr.Value)
		}
	}
	if sub.XMLURL == "" {
		return Subscription{}, false // folder heading, not a feed
	}
	return sub, true
}

// opmlDoc mirrors the OPML 2.0 document structure for encoding.
type opmlDoc struct {
	XMLName xml.Name `xml:"opml"`
	Version string   `xml:"version,attr"`
	Head    opmlHead `xml:"head"`
	Body    opmlBody `xml:"body"`
}

type opmlHead struct {
	Title string `xml:"title"`
}

type opmlBody struct {
	Outlines []opmlOutline `xml:"outline"`
}

type opmlOutline struct {
	Text    string `xml:"text,attr"`
	Type    string `xml:"type,attr,omitempty"`
	XMLURL  string `xml:"xmlUrl,attr,omitempty"`
	HTMLURL string `xml:"htmlUrl,attr,omitempty"`
	// Children hold the outlines nested below a folder heading;
	// empty for feed outlines.
	Children []opmlOutline `xml:"outline"`
}

// Export writes subs to w as an indented OPML 2.0 document. Feeds
// carrying a folder become nested outlines — folder heading first,
// then its feeds and its subfolder outlines — mirroring the
// sidebar's grouping. Folder order follows first appearance in subs.
func Export(w io.Writer, subs []Subscription) error {
	doc := opmlDoc{
		Version: "2.0",
		Head:    opmlHead{Title: "MFR subscriptions"},
		Body:    opmlBody{Outlines: groupOutlines(subs)},
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return fmt.Errorf("opml: export: %w", err)
	}
	return enc.Flush()
}

// groupOutlines splits subs into root feeds and folder outlines,
// preserving the input's first-appearance order at every level.
// Within a folder, direct feeds come before subfolder outlines — the
// same grouping the sidebar uses.
func groupOutlines(subs []Subscription) []opmlOutline {
	var out []opmlOutline
	var groups []*folderGroup
	groupOf := map[string]*folderGroup{}
	subOf := map[string]*folderGroup{} // keyed folder\x00subfolder

	for _, s := range subs {
		if s.Folder == "" {
			out = append(out, feedOutline(s))
			continue
		}
		g := groupOf[s.Folder]
		if g == nil {
			g = &folderGroup{name: s.Folder}
			groupOf[s.Folder] = g
			groups = append(groups, g)
		}
		if s.Subfolder == "" {
			g.feeds = append(g.feeds, s)
			continue
		}
		key := s.Folder + "\x00" + s.Subfolder
		sg := subOf[key]
		if sg == nil {
			sg = &folderGroup{name: s.Subfolder}
			subOf[key] = sg
			g.subs = append(g.subs, sg)
		}
		sg.feeds = append(sg.feeds, s)
	}
	for _, g := range groups {
		out = append(out, g.outline())
	}
	return out
}

// folderGroup collects the feeds of one folder or subfolder in
// first-appearance order.
type folderGroup struct {
	name  string
	feeds []Subscription
	subs  []*folderGroup
}

func (g *folderGroup) outline() opmlOutline {
	outline := opmlOutline{Text: g.name}
	for _, s := range g.feeds {
		outline.Children = append(outline.Children, feedOutline(s))
	}
	for _, sub := range g.subs {
		outline.Children = append(outline.Children, sub.outline())
	}
	return outline
}

func feedOutline(s Subscription) opmlOutline {
	return opmlOutline{
		Text:    s.Title,
		Type:    "rss",
		XMLURL:  s.XMLURL,
		HTMLURL: s.HTMLURL,
	}
}
