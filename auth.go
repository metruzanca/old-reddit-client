package oldreddit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// loginURL is reddit's legacy form-login endpoint, which returns a session
// cookie for accounts without 2FA. A var so tests can point it at a mock host.
var loginURL = "https://www.reddit.com/api/login"

// accountURL returns the signed-in account for a session. A var so tests can
// point it at a mock host.
var accountURL = "https://old.reddit.com/api/me.json"

// cookie returns the Cookie header for a content request. A configured session
// cookie is used directly; otherwise a cached login is reused, and a login is
// attempted when neither is present.
func (c *Client) cookie(ctx context.Context) (string, error) {
	auth := c.authSnapshot()
	if strings.TrimSpace(auth.Session) != "" {
		return "reddit_session=" + strings.TrimSpace(auth.Session), nil
	}
	if session := c.cachedSession(); session != "" {
		return session, nil
	}
	if !c.Configured() {
		return "", ErrNotConfigured
	}
	session, err := c.login(ctx, auth)
	if err != nil {
		return "", err
	}
	c.setSession(session)
	return session, nil
}

// login performs reddit's legacy form login and returns the resulting cookie
// header. It uses its own client with redirects disabled so the session cookies
// can be read from the response. A 2FA- or captcha-protected account will not
// complete here, which is why a pasted session cookie is preferred.
func (c *Client) login(ctx context.Context, auth Auth) (string, error) {
	form := url.Values{
		"user":     {auth.Username},
		"passwd":   {auth.Password},
		"api_type": {"json"},
		"rem":      {"true"},
	}
	lctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(lctx, http.MethodPost, loginURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpReq.Header.Set("User-Agent", c.userAgent)

	client := *c.httpClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var parts []string
	for _, cookie := range resp.Cookies() {
		if cookie.Name != "" && cookie.Value != "" {
			parts = append(parts, cookie.Name+"="+cookie.Value)
		}
	}
	if !hasCookie(parts, "reddit_session") {
		return "", errors.New("reddit login did not return a session: the account may need 2FA or a captcha; use a reddit_session cookie instead")
	}
	return strings.Join(parts, "; "), nil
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

// hasCookie reports whether a Cookie header's "name=value" parts include name.
func hasCookie(parts []string, name string) bool {
	for _, p := range parts {
		if strings.HasPrefix(p, name+"=") {
			return true
		}
	}
	return false
}
