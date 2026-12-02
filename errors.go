package oldreddit

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Sentinel errors callers can match with errors.Is. A reddit page that needs a
// login is ErrLoginRequired; a client with no session or credentials is
// ErrNotConfigured. URL-shape errors come from the URL helpers.
var (
	ErrNotConfigured = errors.New("reddit session cookie not set")
	ErrLoginRequired = errors.New("reddit login required")
	ErrNotRedditURL  = errors.New("not a reddit URL")
	ErrNotSearchURL  = errors.New("not a reddit search URL")
	ErrNotListingURL = errors.New("not a reddit subreddit or user URL")
)

// HTTPError is a response reddit returned with an error status. RetryAfter is
// set when the response advertised one (usually a 429).
type HTTPError struct {
	StatusCode int
	URL        string
	RetryAfter time.Duration
}

func (e *HTTPError) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("reddit: %s: status %d (retry after %s)", e.URL, e.StatusCode, e.RetryAfter)
	}
	return fmt.Sprintf("reddit: %s: status %d", e.URL, e.StatusCode)
}

// GoneError reports a subreddit or user profile reddit says is banned, deleted
// or suspended. Kind is "community" or "profile"; State is "banned", "deleted"
// or "suspended". A generic 404 is an HTTPError instead: a missing page is not
// proof the target is gone for good.
type GoneError struct {
	StatusCode int
	Kind       string
	State      string
}

func (e *GoneError) Error() string {
	return fmt.Sprintf("reddit: %s was %s", e.Kind, e.State)
}

// newHTTPError builds an HTTPError from a response, reading Retry-After on a
// 429.
func newHTTPError(resp Response, endpoint string) *HTTPError {
	e := &HTTPError{StatusCode: resp.Status, URL: endpoint}
	if resp.Status == http.StatusTooManyRequests {
		e.RetryAfter = parseRetryAfter(resp.Header.Get("Retry-After"))
	}
	return e
}

// parseRetryAfter parses a Retry-After header, which may be seconds or an HTTP
// date. It returns zero when the value is missing or unusable.
func parseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if when, err := http.ParseTime(v); err == nil {
		if d := time.Until(when); d > 0 {
			return d
		}
	}
	return 0
}
