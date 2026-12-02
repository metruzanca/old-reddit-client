package oldreddit

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// accountURL returns the signed-in account for a session. A var so tests can
// point it at a mock host.
var accountURL = "https://old.reddit.com/api/me.json"

// cookie returns the Cookie header for a content request. A session cookie is
// required; the client never signs in with a username and password.
func (c *Client) cookie(context.Context) (string, error) {
	auth := c.authSnapshot()
	session := strings.TrimSpace(auth.Session)
	if session == "" {
		return "", ErrNotConfigured
	}
	return "reddit_session=" + session, nil
}

// Account returns the username the configured session cookie belongs to.
func (c *Client) Account(ctx context.Context) (string, error) {
	auth := c.authSnapshot()
	session := strings.TrimSpace(auth.Session)
	if session == "" {
		return "", ErrNotConfigured
	}
	actx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(actx, http.MethodGet, accountURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cookie", "reddit_session="+session)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("reddit account lookup: status %d", resp.StatusCode)
	}
	var doc struct {
		Data struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&doc); err != nil {
		return "", err
	}
	return strings.TrimSpace(doc.Data.Name), nil
}
