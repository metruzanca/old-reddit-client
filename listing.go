package oldreddit

import (
	"bytes"
	"context"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
)

// Listing fetches a subreddit or user posts page. raw may be a listing URL or
// the legacy .rss shape; anything else is ErrNotListingURL.
func (c *Client) Listing(ctx context.Context, raw string) (*Results, error) {
	target, ok := ListingTarget(raw)
	if !ok {
		return nil, ErrNotListingURL
	}
	return c.FetchListing(ctx, target)
}

// Subreddit fetches a subreddit's newest posts.
func (c *Client) Subreddit(ctx context.Context, name string) (*Results, error) {
	return c.FetchListing(ctx, SubredditTarget(name))
}

// UserPosts fetches a user's submitted posts, newest first.
func (c *Client) UserPosts(ctx context.Context, name string) (*Results, error) {
	return c.FetchListing(ctx, UserTarget(name))
}

// FetchListing fetches the newest posts of a resolved target.
//
// A page that is reddit's login wall or block page clears the cached login
// session and returns ErrLoginRequired. A community or profile reddit reports as
// banned, deleted or suspended returns a *GoneError; any other 404/410 is an
// *HTTPError. An empty listing returns Results with no posts and a nil error.
func (c *Client) FetchListing(ctx context.Context, target Target) (*Results, error) {
	if target.Kind != "r" && target.Kind != "u" {
		return nil, ErrNotListingURL
	}
	cookie, err := c.cookie(ctx)
	if err != nil {
		return nil, err
	}
	opts := c.optionsSnapshot()
	if opts.IncludeNSFW {
		cookie += "; over18=1"
	}
	endpoint := target.URL
	if opts.IncludeNSFW && target.Kind == "u" {
		endpoint = addQueryParam(endpoint, "include_over_18", "on")
	}

	resp, err := c.getPage(ctx, endpoint, cookie)
	if err != nil {
		return nil, err
	}
	switch {
	case resp.Status == http.StatusUnauthorized || resp.Status == http.StatusForbidden:
		c.clearSession()
		return nil, newHTTPError(resp, endpoint)
	case resp.Status == http.StatusNotFound || resp.Status == http.StatusGone:
		if gone, ok := goneError(target, resp); ok {
			return nil, gone
		}
		return nil, newHTTPError(resp, endpoint)
	case resp.Status >= 400:
		return nil, newHTTPError(resp, endpoint)
	}
	if IsLoginWall(resp.Body) || !IsListingPage(resp.Body) {
		c.clearSession()
		return nil, ErrLoginRequired
	}
	return &Results{
		CanonicalURL: target.URL,
		Posts:        ParseListing(resp.Body),
		NextPageURL:  listingNextPage(resp.Body),
	}, nil
}

// goneError recognizes a community or profile reddit says is banned, deleted
// or suspended. A generic 404 stays transient: an ordinary missing page or a
// typo is not proof the target is gone.
func goneError(target Target, resp Response) (*GoneError, bool) {
	if resp.Status != http.StatusNotFound && resp.Status != http.StatusGone {
		return nil, false
	}
	title := strings.ToLower(pageTitle(resp.Body))
	text := strings.ToLower(string(resp.Body))
	for _, state := range []string{"banned", "deleted", "suspended"} {
		if strings.HasSuffix(title, ": "+state) || mentionState(text, state, target.Kind) {
			kind := "target"
			switch target.Kind {
			case "r":
				kind = "community"
			case "u":
				kind = "profile"
			}
			return &GoneError{StatusCode: resp.Status, Kind: kind, State: state}, true
		}
	}
	return nil, false
}

// mentionState matches the body phrases reddit uses for a gone community or
// profile. The phrase set is scoped to the target kind so a user 404 cannot
// pause because some community link says it was banned.
func mentionState(text, state, kind string) bool {
	switch kind {
	case "r":
		switch state {
		case "banned":
			return strings.Contains(text, "community has been banned") ||
				strings.Contains(text, "this community has been banned")
		case "deleted":
			return strings.Contains(text, "community has been deleted")
		case "suspended":
			return strings.Contains(text, "community has been suspended")
		}
	case "u":
		switch state {
		case "banned":
			return strings.Contains(text, "user has been banned") ||
				strings.Contains(text, "account has been banned")
		case "deleted":
			return strings.Contains(text, "user has been deleted") ||
				strings.Contains(text, "account has been deleted")
		case "suspended":
			return strings.Contains(text, "user has been suspended") ||
				strings.Contains(text, "account has been suspended")
		}
	}
	return false
}

// pageTitle returns a page's <title> text, or "".
func pageTitle(body []byte) string {
	doc, err := xhtml.Parse(bytes.NewReader(body))
	if err != nil {
		return ""
	}
	if t := firstDescendant(doc, func(n *xhtml.Node) bool {
		return n.Type == xhtml.ElementNode && n.Data == "title"
	}); t != nil {
		return cleanText(nodeText(t))
	}
	return ""
}

// IsListingPage reports whether body is an old.reddit listing page rather than
// a login, block or error page.
func IsListingPage(body []byte) bool {
	s := strings.ToLower(string(body))
	return strings.Contains(s, `id="sitetable"`) ||
		strings.Contains(s, `class="thing`) ||
		strings.Contains(s, `class=" thing`)
}

// ParseListing extracts post items from an old.reddit listing page, in page
// order. It walks div.thing nodes and ignores everything that is not a t3_
// post.
func ParseListing(body []byte) []Post {
	doc, err := xhtml.Parse(bytes.NewReader(body))
	if err != nil {
		return nil
	}
	var out []Post
	seen := map[string]bool{}
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && n.Data == "div" && hasClass(n, "thing") {
			if p, ok := listingPost(n); ok && !seen[p.Fullname] {
				seen[p.Fullname] = true
				out = append(out, p)
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}

// listingPost builds one post from a div.thing block.
func listingPost(n *xhtml.Node) (Post, bool) {
	fullname := attrValue(n, "data-fullname")
	if !strings.HasPrefix(fullname, "t3_") {
		return Post{}, false
	}
	id := strings.TrimPrefix(fullname, "t3_")
	if id == "" {
		return Post{}, false
	}

	title := ""
	if a := firstDescendant(n, func(x *xhtml.Node) bool {
		return x.Data == "a" && hasClass(x, "title")
	}); a != nil {
		title = cleanText(nodeText(a))
	}

	link := Permalink(attrValue(n, "data-permalink"))
	if link == "" {
		link = webBase + "/comments/" + id
	}
	dest := strings.TrimSpace(attrValue(n, "data-url"))
	if dest == "" {
		dest = link
	}

	p := Post{
		ID:           id,
		Fullname:     fullname,
		Title:        nonEmpty(title, "Post "+id),
		Permalink:    link,
		Destination:  dest,
		Author:       strings.TrimSpace(attrValue(n, "data-author")),
		Subreddit:    strings.TrimSpace(attrValue(n, "data-subreddit")),
		PreviewImage: listingThumbnail(n),
		IsSelf:       strings.EqualFold(attrValue(n, "data-type"), "self"),
		PublishedAt:  listingPublishedAt(n),
	}
	if div := firstDescendant(n, func(x *xhtml.Node) bool {
		return x.Data == "div" && hasClass(x, "usertext-body")
	}); div != nil {
		p.BodyHTML = strings.TrimSpace(innerHTML(div))
	}
	return p, true
}

// listingThumbnail returns reddit's preview image for a listing post, or "".
// Only reddit's preview hosts are accepted: the listing also carries generic
// icons and default thumbnails that are not content previews.
func listingThumbnail(n *xhtml.Node) string {
	var raw string
	if a := firstDescendant(n, func(x *xhtml.Node) bool {
		return x.Type == xhtml.ElementNode && x.Data == "a" && hasClass(x, "thumbnail")
	}); a != nil {
		if img := firstDescendant(a, func(x *xhtml.Node) bool {
			return x.Type == xhtml.ElementNode && x.Data == "img"
		}); img != nil {
			raw = attrValue(img, "src")
		}
	}
	if raw == "" {
		raw = attrValue(n, "data-thumbnail")
	}
	raw = strings.TrimSpace(html.UnescapeString(raw))
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	switch strings.ToLower(u.Hostname()) {
	case "external-preview.redd.it", "preview.redd.it":
		return u.String()
	}
	return ""
}

// listingPublishedAt reads a post's time from the listing tagline's <time>
// element, falling back to data-timestamp. Old reddit has used both seconds and
// milliseconds, so the magnitude decides.
func listingPublishedAt(n *xhtml.Node) time.Time {
	if t := firstDescendant(n, func(x *xhtml.Node) bool { return x.Data == "time" }); t != nil {
		if d := strings.TrimSpace(attrValue(t, "datetime")); d != "" {
			if pt, err := time.Parse(time.RFC3339, d); err == nil {
				return pt.UTC()
			}
		}
	}
	raw := strings.TrimSpace(attrValue(n, "data-timestamp"))
	if raw == "" {
		return time.Time{}
	}
	sec, err := parseInt64(raw)
	if err != nil || sec <= 0 {
		return time.Time{}
	}
	if sec > 1_000_000_000_000 {
		return time.UnixMilli(sec).UTC()
	}
	return time.Unix(sec, 0).UTC()
}

// listingNextPage extracts the "next" pagination link from a listing page.
func listingNextPage(body []byte) string {
	doc, err := xhtml.Parse(bytes.NewReader(body))
	if err != nil {
		return ""
	}
	var next *xhtml.Node
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if next != nil {
			return
		}
		if n.Type == xhtml.ElementNode && n.Data == "span" && hasClass(n, "next-button") {
			next = firstDescendant(n, func(x *xhtml.Node) bool { return x.Data == "a" })
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if next == nil {
		return ""
	}
	href := strings.TrimSpace(html.UnescapeString(attrValue(next, "href")))
	if href == "" {
		return ""
	}
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if !u.IsAbs() {
		base, _ := url.Parse(listingBase)
		u = base.ResolveReference(u)
	}
	if !IsRedditHost(u.Hostname()) {
		return ""
	}
	return u.String()
}
