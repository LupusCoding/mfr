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
}

// Parse reads an OPML document and returns every subscription it
// contains. Nested folder outlines are flattened; outlines without a
// xmlUrl attribute (folder headings) are skipped.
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
		// Read the start tag's attributes and keep walking tokens so
		// nested outlines (folders) are visited too.
		if sub, ok := subscriptionOf(start); ok {
			subs = append(subs, sub)
		}
	}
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
}

// Export writes subs to w as an indented OPML 2.0 document.
func Export(w io.Writer, subs []Subscription) error {
	doc := opmlDoc{
		Version: "2.0",
		Head:    opmlHead{Title: "MFR subscriptions"},
		Body:    opmlBody{Outlines: make([]opmlOutline, 0, len(subs))},
	}
	for _, s := range subs {
		doc.Body.Outlines = append(doc.Body.Outlines, opmlOutline{
			Text:    s.Title,
			Type:    "rss",
			XMLURL:  s.XMLURL,
			HTMLURL: s.HTMLURL,
		})
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return fmt.Errorf("opml: export: %w", err)
	}
	return enc.Flush()
}
