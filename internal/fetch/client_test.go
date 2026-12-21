package fetch_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lupuscoding/mfr/internal/fetch"
)

// serveFile serves a testdata fixture over a local HTTP server.
func serveFile(t *testing.T, name string) *httptest.Server {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestClientFetch_RSSFixture(t *testing.T) {
	srv := serveFile(t, "rss.xml")

	got, err := fetch.NewClient().Fetch(context.Background(), srv.URL)
	require.NoError(t, err)
	assert.Equal(t, "Example News", got.Title)
	assert.Equal(t, "https://example.com/", got.SiteURL)
	require.Len(t, got.Entries, 3)

	first := got.Entries[0]
	assert.Equal(t, "First article", first.Title)
	assert.Equal(t, "https://example.com/1", first.Link)
	assert.Equal(t, "https://example.com/1?guid=1", first.GUID)
	assert.Equal(t, "Ada Lovelace", first.Author)
	assert.True(t, first.PublishedAt.Equal(time.Date(2024, 4, 1, 10, 0, 0, 0, time.UTC)))
	assert.Equal(t, "<p>Summary text</p>", first.ContentHTML)
	assert.False(t, first.IsRead)

	// No guid: falls back to the link.
	second := got.Entries[1]
	assert.Equal(t, "https://example.com/2", second.GUID)
	assert.Equal(t, "Plain summary", second.ContentHTML)

	// No guid, no link, no date: stable hash of title+date, zero time.
	third := got.Entries[2]
	assert.Equal(t, "Third article", third.Title)
	assert.NotEmpty(t, third.GUID)
	assert.NotEqual(t, first.GUID, third.GUID)
	assert.NotEqual(t, second.GUID, third.GUID)
	assert.True(t, third.PublishedAt.IsZero())
}

func TestClientFetch_AtomFixture(t *testing.T) {
	srv := serveFile(t, "atom.xml")

	got, err := fetch.NewClient().Fetch(context.Background(), srv.URL)
	require.NoError(t, err)
	assert.Equal(t, "Atom Example", got.Title)
	assert.Equal(t, "https://example.org/", got.SiteURL)
	require.Len(t, got.Entries, 2)

	first := got.Entries[0]
	assert.Equal(t, "urn:atom:1", first.GUID)
	assert.Equal(t, "Atom entry one", first.Title)
	assert.Equal(t, "https://example.org/1", first.Link)
	assert.Equal(t, "Alan Turing", first.Author)
	assert.Equal(t, "<p>Atom body</p>", first.ContentHTML)
	// published wins over updated.
	assert.True(t, first.PublishedAt.Equal(time.Date(2024, 4, 3, 12, 0, 0, 0, time.UTC)))

	second := got.Entries[1]
	assert.Equal(t, "urn:atom:2", second.GUID)
	assert.Equal(t, "Only a summary", second.ContentHTML, "summary used when no content element")
	// updated used when published is absent.
	assert.True(t, second.PublishedAt.Equal(time.Date(2024, 4, 2, 9, 0, 0, 0, time.UTC)))
}

func TestClientFetch_MalformedBody_Errors(t *testing.T) {
	srv := serveFile(t, "malformed.xml")

	_, err := fetch.NewClient().Fetch(context.Background(), srv.URL)
	require.Error(t, err)
	assert.Contains(t, err.Error(), srv.URL, "error identifies the feed")
}

func TestClientFetch_NonOKStatus_Errors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	_, err := fetch.NewClient().Fetch(context.Background(), srv.URL)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "404")
	assert.NotContains(t, err.Error(), "Cloudflare", "a plain error is not blamed on Cloudflare")
}

func TestClientFetch_CloudflareMitigation_ReportsBlockedByCloudflare(t *testing.T) {
	// Cloudflare serves either value depending on its configuration;
	// both mean the response was a bot challenge, not a missing page.
	tests := map[string]string{"challenge": "challenge", "block": "block"}
	for name, mitigation := range tests {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("cf-mitigated", mitigation)
				http.Error(w, "Just a moment...", http.StatusForbidden)
			}))
			t.Cleanup(srv.Close)

			_, err := fetch.NewClient().Fetch(context.Background(), srv.URL)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "blocked by Cloudflare bot protection")
			assert.Contains(t, err.Error(), srv.URL, "error identifies the feed")
		})
	}
}

func TestClientFetch_UnreachableServer_Errors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	_, err := fetch.NewClient().Fetch(context.Background(), url)
	require.Error(t, err)
	assert.Contains(t, err.Error(), url)
}
