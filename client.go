// Package oldreddit reads old.reddit.com's HTML: subreddit and user listings,
// search results, post metadata, galleries and embeddable media. Reddit's
// listing and search pages are login-gated, so a Client needs a session cookie.
//
// The package has no dependency on a feed reader or any particular host. It
// performs HTTP through a Transport you can replace, returns plain Go values,
// and uses its own error types.
package oldreddit

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
)

// DefaultUserAgent is a desktop browser identity. Reddit rejects an empty or
// generic User-Agent.
const DefaultUserAgent = "Mozilla/5.0 (X11; Linux x86_64; rv:128.0) Gecko/20100101 Firefox/128.0"

// Auth is the reddit session the client reads pages with. Session is the value
// of the reddit_session cookie from a logged-in browser session.
type Auth struct {
	Session string
}

// Options changes what the client asks for.
type Options struct {
	// IncludeNSFW adds reddit's include_over_18=on and, for user listings, the
	// over18 cookie. A URL that already carries the parameter keeps it.
	IncludeNSFW bool
}

// Config configures a Client. Every field is optional.
type Config struct {
	// Transport performs content requests (searches, listings, galleries,
	// embeds). Nil uses HTTPTransport with net/http.
	Transport Transport
	// HTTPClient performs account lookups, which need direct response and
	// cookie access. Nil uses a client with a 20 second timeout.
	HTTPClient *http.Client
	// UserAgent overrides DefaultUserAgent.
	UserAgent string
	// Logger receives diagnostic messages. Nil discards them.
	Logger func(format string, args ...any)
}

// Client reads reddit pages. It is safe for concurrent use.
type Client struct {
	transport  Transport
	httpClient *http.Client
	userAgent  string
	logf       func(format string, args ...any)

	mu      sync.Mutex
	auth    Auth
	options Options
	gallery map[string]galleryEntry
}

// New returns a Client with the given configuration.
func New(cfg Config) *Client {
	transport := cfg.Transport
	if transport == nil {
		transport = HTTPTransport{}
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	ua := cfg.UserAgent
	if ua == "" {
		ua = DefaultUserAgent
	}
	logf := cfg.Logger
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Client{
		transport:  transport,
		httpClient: httpClient,
		userAgent:  ua,
		logf:       logf,
	}
}

// SetAuth replaces the session cookie. The gallery cache is kept.
func (c *Client) SetAuth(a Auth) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.auth = a
}

// SetOptions replaces the request options.
func (c *Client) SetOptions(o Options) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.options = o
}

// Configured reports whether a session cookie is set.
func (c *Client) Configured() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.configured()
}

func (c *Client) configured() bool {
	return strings.TrimSpace(c.auth.Session) != ""
}

func (c *Client) authSnapshot() Auth {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.auth
}

func (c *Client) optionsSnapshot() Options {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.options
}

// getPage performs one content request with the given Cookie header.
func (c *Client) getPage(ctx context.Context, endpoint, cookie string) (Response, error) {
	header := http.Header{}
	header.Set("Accept", "text/html,application/xhtml+xml")
	if cookie != "" {
		header.Set("Cookie", cookie)
	}
	if c.userAgent != "" {
		header.Set("User-Agent", c.userAgent)
	}
	return c.transport.Do(ctx, Request{Method: http.MethodGet, URL: endpoint, Header: header})
}

// getRaw performs a content request with no Cookie or Accept header, for pages
// reddit serves anonymously (embeds and galleries).
func (c *Client) getRaw(ctx context.Context, endpoint string) (Response, error) {
	header := http.Header{}
	if c.userAgent != "" {
		header.Set("User-Agent", c.userAgent)
	}
	return c.transport.Do(ctx, Request{Method: http.MethodGet, URL: endpoint, Header: header})
}
