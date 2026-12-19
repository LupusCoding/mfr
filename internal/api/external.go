package api

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// openExternalURL opens a URL in the user's default browser. The
// scheme is validated here because the URL may come from feed
// content: javascript: would execute code in the window and file:
// would read local files. Only http(s) with a host passes.
func (a *API) openExternalURL(raw string) (any, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("api: open external: parse %q: %w", raw, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("api: open external: only http and https URLs are allowed: %q", raw)
	}
	if a.openExternal == nil {
		return nil, errors.New("api: open external: no opener configured")
	}
	// Pass the original string: the scheme check above already vouched
	// for it, and the opener (a desktop helper) expects the link as
	// the reader clicked it.
	if err := a.openExternal(raw); err != nil {
		return nil, fmt.Errorf("api: open external: %w", err)
	}
	return nil, nil
}
