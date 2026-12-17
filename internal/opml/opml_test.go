package opml_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lupuscoding/mfr/internal/opml"
)

func TestParse_FlattensNestedFolders(t *testing.T) {
	doc := `<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0">
  <head><title>My subs</title></head>
  <body>
    <outline text="Tech" title="Tech folder">
      <outline text="Heise" type="rss" xmlUrl="https://heise.example/atom.xml" htmlUrl="https://heise.example"/>
      <outline text="Nested">
        <outline text="Deep" xmlUrl="https://deep.example/feed"/>
      </outline>
    </outline>
    <outline text="Top level" xmlUrl="https://top.example/rss.xml"/>
    <outline text="No url here"/>
  </body>
</opml>`

	subs, err := opml.Parse(strings.NewReader(doc))
	require.NoError(t, err)
	assert.Equal(t, []opml.Subscription{
		{Title: "Heise", XMLURL: "https://heise.example/atom.xml", HTMLURL: "https://heise.example"},
		{Title: "Deep", XMLURL: "https://deep.example/feed"},
		{Title: "Top level", XMLURL: "https://top.example/rss.xml"},
	}, subs)
}

func TestParse_CaseInsensitiveAttributes(t *testing.T) {
	doc := `<opml version="1.1"><body>
		<outline TEXT="Mixed" XMLURL="https://x.example/feed" HTMLURL="https://x.example"/>
	</body></opml>`

	subs, err := opml.Parse(strings.NewReader(doc))
	require.NoError(t, err)
	require.Len(t, subs, 1)
	assert.Equal(t, opml.Subscription{
		Title: "Mixed", XMLURL: "https://x.example/feed", HTMLURL: "https://x.example",
	}, subs[0])
}

func TestParse_NoSubscriptions_ReturnsEmpty(t *testing.T) {
	subs, err := opml.Parse(strings.NewReader(`<opml version="2.0"><body></body></opml>`))
	require.NoError(t, err)
	assert.Empty(t, subs)
}

func TestParse_MalformedXML_Errors(t *testing.T) {
	_, err := opml.Parse(strings.NewReader(`<opml><body><outline`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "opml: parse")
}

func TestExport_RoundTrip(t *testing.T) {
	want := []opml.Subscription{
		{Title: "Heise & Friends", XMLURL: "https://heise.example/atom.xml?a=1&b=2", HTMLURL: "https://heise.example"},
		{Title: `Quotes "and" <tags>`, XMLURL: "https://plain.example/rss.xml"},
	}

	var buf strings.Builder
	require.NoError(t, opml.Export(&buf, want))
	out := buf.String()

	assert.Contains(t, out, `<opml version="2.0">`)
	assert.Contains(t, out, `type="rss"`)
	// Special characters must be escaped in the document.
	assert.Contains(t, out, `&amp;`)
	assert.NotContains(t, out, `Heise & Friends`)

	got, err := opml.Parse(strings.NewReader(out))
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestExport_EmptyList_WritesValidDocument(t *testing.T) {
	var buf strings.Builder
	require.NoError(t, opml.Export(&buf, nil))
	out := buf.String()

	assert.Contains(t, out, `<body></body>`)
	got, err := opml.Parse(strings.NewReader(out))
	require.NoError(t, err)
	assert.Empty(t, got)
}
