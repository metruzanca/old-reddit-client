package oldreddit

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	// resultMarkerRe locates the start of each post result block. old reddit
	// tags link results with search-result-link; comment/subreddit results use
	// other classes and are skipped.
	resultMarkerRe = regexp.MustCompile(`(?i)<div class="[^"]*search-result-link[^"]*"`)

	fullnameRe = regexp.MustCompile(`data-fullname="([^"]+)"`)

	// The current result markup carries the post identity only in data-fullname;
	// the title/permalink/author/subreddit/time live in anchors and a <time>
	// element. The data-* fallbacks cover an older markup.
	authorDataRe    = regexp.MustCompile(`data-author="([^"]+)"`)
	subredditDataRe = regexp.MustCompile(`data-subreddit="([^"]+)"`)
	permalinkDataRe = regexp.MustCompile(`data-permalink="([^"]+)"`)
	timestampDataRe = regexp.MustCompile(`data-timestamp="(\d+)"`)

	titleAnchorRe     = regexp.MustCompile(`(?is)<a[^>]*class="[^"]*search-title[^"]*"[^>]*>(.*?)</a>`)
	hrefAttrRe        = regexp.MustCompile(`(?i)href="([^"]+)"`)
	authorAnchorRe    = regexp.MustCompile(`(?is)<span class="search-author">.*?<a[^>]*>(.*?)</a>`)
	subredditAnchorRe = regexp.MustCompile(`(?is)<a[^>]*class="[^"]*search-subreddit-link[^"]*"[^>]*>(.*?)</a>`)
	footerRe          = regexp.MustCompile(`(?is)<div class="search-result-footer">(.*?)</div>`)
	timeRe            = regexp.MustCompile(`(?is)<time[^>]*datetime="([^"]+)"`)
	nextRe            = regexp.MustCompile(`(?is)<span class="next-button">\s*<a[^>]*href="([^"]+)"`)
)

// Search fetches one page of reddit search results, newest first. The URL is
// canonicalized first (old.reddit.com, sort=new, t=all); a /r/{sub}/search path
// becomes a subreddit: query term. A canonical URL with no query is
// ErrNotSearchURL.
//
// A page that is reddit's login wall clears the cached login session and
// returns ErrLoginRequired. An empty but genuine result set returns Results with
// no posts and a nil error.
func (c *Client) Search(ctx context.Context, rawURL string) (*Results, error) {
	canonical := CanonicalSearchURL(rawURL)
	if canonical == "" {
		return nil, ErrNotSearchURL
	}
	if c.optionsSnapshot().IncludeNSFW {
		canonical = applyNSFW(canonical)
	}
	cookie, err := c.cookie(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := c.getPage(ctx, canonical, cookie)
	if err != nil {
		return nil, err
	}
	switch {
	case resp.Status == http.StatusUnauthorized || resp.Status == http.StatusForbidden:
		c.clearSession()
		return nil, newHTTPError(resp, canonical)
	case resp.Status >= 400:
		return nil, newHTTPError(resp, canonical)
	}
	posts := ParseSearch(resp.Body)
	if len(posts) == 0 && IsLoginWall(resp.Body) {
		c.clearSession()
		return nil, ErrLoginRequired
	}
	return &Results{
		CanonicalURL: canonical,
		Posts:        posts,
		NextPageURL:  NextPageURL(resp.Body),
	}, nil
}

// applyNSFW adds include_over_18=on. A URL that already carries the parameter
// keeps it.
func applyNSFW(canonical string) string {
	u, err := url.Parse(canonical)
	if err != nil {
		return canonical
	}
	vals := u.Query()
	if vals.Get("include_over_18") == "" {
		vals.Set("include_over_18", "on")
		u.RawQuery = vals.Encode()
	}
	return u.String()
}

// ParseSearch extracts the post results from a search page, in page order,
// skipping any result without a post fullname.
func ParseSearch(body []byte) []Post {
	idx := resultMarkerRe.FindAllIndex(body, -1)
	out := make([]Post, 0, len(idx))
	seen := map[string]bool{}
	for i, m := range idx {
		end := len(body)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		p, ok := searchPost(body[m[0]:end])
		if !ok || seen[p.Fullname] {
			continue
		}
		seen[p.Fullname] = true
		out = append(out, p)
	}
	return out
}

// searchPost builds one post from a search result block.
func searchPost(block []byte) (Post, bool) {
	fullname := firstGroup(fullnameRe, block)
	if !strings.HasPrefix(fullname, "t3_") {
		return Post{}, false
	}
	id := strings.TrimPrefix(fullname, "t3_")

	title, link := searchTitleAndLink(block, id)
	p := Post{
		ID:          id,
		Fullname:    fullname,
		Title:       nonEmpty(title, "Post "+id),
		Permalink:   link,
		Destination: searchDestination(block),
		PublishedAt: searchPublishedAt(block),
	}
	p.Subreddit = subredditFromBlock(block)
	p.Author = authorFromBlock(block)
	return p, true
}

// searchTitleAndLink returns the result's title text and permalink, from the
// search-title anchor (falling back to data-permalink, then a constructed
// permalink).
func searchTitleAndLink(block []byte, id string) (title, link string) {
	if m := titleAnchorRe.FindSubmatch(block); len(m) >= 2 {
		title = cleanText(string(m[1]))
		if href := firstGroup(hrefAttrRe, m[0]); href != "" {
			link = Permalink(href)
		}
	}
	if link == "" {
		if pl := firstGroup(permalinkDataRe, block); pl != "" {
			link = Permalink(pl)
		}
	}
	if link == "" {
		link = webBase + "/comments/" + id
	}
	return title, link
}

// searchPublishedAt reads a result's post time: the <time datetime> (RFC3339)
// in the current markup, else the older data-timestamp (milliseconds).
func searchPublishedAt(block []byte) time.Time {
	if d := strings.TrimSpace(firstGroup(timeRe, block)); d != "" {
		if t, err := time.Parse(time.RFC3339, d); err == nil {
			return t.UTC()
		}
	}
	return timeFromMillis(firstGroup(timestampDataRe, block))
}

// subredditFromBlock extracts the result's subreddit name from the
// search-subreddit-link anchor's href (reliable even when the name is split by
// highlight spans), else its text, else data-subreddit.
func subredditFromBlock(block []byte) string {
	if href := firstGroup(hrefAttrRe, firstMatch(subredditAnchorRe, block)); href != "" {
		if sub := subredditFromHref(href); sub != "" {
			return sub
		}
	}
	// The text form can be split by highlight spans, so drop whitespace before
	// reading it.
	if s := cleanText(firstGroup(subredditAnchorRe, block)); s != "" {
		s = strings.ReplaceAll(s, " ", "")
		if s = strings.TrimPrefix(s, "r/"); s != "" {
			return s
		}
	}
	return strings.TrimSpace(firstGroup(subredditDataRe, block))
}

// subredditFromHref returns the subreddit in an /r/{sub}/... URL path, or "".
func subredditFromHref(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) >= 2 && strings.EqualFold(parts[0], "r") && parts[1] != "" {
		return parts[1]
	}
	return ""
}

// authorFromBlock extracts the result's author from the search-author anchor,
// else data-author.
func authorFromBlock(block []byte) string {
	if a := cleanText(firstGroup(authorAnchorRe, block)); a != "" {
		return a
	}
	return strings.TrimSpace(firstGroup(authorDataRe, block))
}

// searchDestination returns the external destination in a result's footer
// ("[link]" for a link post), or "".
func searchDestination(block []byte) string {
	m := footerRe.FindSubmatch(block)
	if len(m) < 2 {
		return ""
	}
	raw := html.UnescapeString(strings.TrimSpace(firstGroup(hrefAttrRe, m[1])))
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.String()
}

// NextPageURL extracts the "next" pagination link from a search page, as a
// canonical old.reddit.com URL.
func NextPageURL(body []byte) string {
	href := firstGroup(nextRe, body)
	if href == "" {
		return ""
	}
	href = html.UnescapeString(strings.TrimSpace(href))
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if !u.IsAbs() {
		base, _ := url.Parse(listingBase)
		u = base.ResolveReference(u)
	}
	if c := CanonicalSearchURL(u.String()); c != "" {
		return c
	}
	return u.String()
}

// IsLoginWall reports whether a page is reddit's login form or a block page
// rather than a result listing.
func IsLoginWall(body []byte) bool {
	s := strings.ToLower(string(body))
	return strings.Contains(s, "login-form") ||
		strings.Contains(s, "you must be logged in") ||
		strings.Contains(s, `id="login"`) ||
		strings.Contains(s, "<title>blocked</title>") ||
		strings.Contains(s, "whoa there, pardner")
}

func nonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func timeFromMillis(raw string) time.Time {
	ms, err := parseInt64(strings.TrimSpace(raw))
	if err != nil || ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}
