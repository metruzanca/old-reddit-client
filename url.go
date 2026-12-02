package oldreddit

import (
	"net/url"
	"path"
	"strings"
)

const (
	// webBase is the origin used for item permalinks and human pages. Reddit
	// serves the same permalinks on every host; www is the one that answers
	// without a redirect.
	webBase = "https://www.reddit.com"
	// listingBase is the origin fetched. old.reddit.com's HTML is stable and
	// simple, unlike the new site's.
	listingBase = "https://old.reddit.com"
)

// redditHosts lists the hosts treated as reddit. A var so tests can inject a
// mock host.
var redditHosts = []string{"reddit.com", "www.reddit.com", "old.reddit.com", "np.reddit.com", "m.reddit.com"}

// redditMediaHosts are the CDNs reddit serves images from.
var redditMediaHosts = []string{"redd.it", "redditmedia.com", "redditstatic.com"}

// IsRedditHost reports whether host belongs to reddit's site.
func IsRedditHost(host string) bool {
	host = strings.ToLower(host)
	for _, h := range redditHosts {
		if host == h {
			return true
		}
	}
	return false
}

// IsRedditMediaHost reports whether host is one of reddit's image CDNs.
func IsRedditMediaHost(host string) bool {
	host = strings.ToLower(host)
	for _, h := range redditMediaHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// CanonicalSearchURL normalizes a reddit search URL to the shape the client
// fetches: the old.reddit.com origin, sort=new and t=all, and a /r/{sub}/search
// path folded into a subreddit: query term. It preserves the remaining query
// (paging cursors, include_over_18). It is idempotent and returns "" when raw
// is not a reddit search page.
func CanonicalSearchURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || !IsRedditHost(u.Hostname()) || !isSearchURL(u) {
		return ""
	}
	q := strings.TrimSpace(u.Query().Get("q"))
	if sub := subredditFromPath(u.Path); sub != "" && !hasSubredditToken(q, sub) {
		q = strings.TrimSpace("subreddit:" + sub + " " + q)
	}
	if q == "" {
		return ""
	}

	vals := u.Query()
	vals.Del("restrict_sr")
	vals.Del("sr")
	vals.Set("q", q)
	vals.Set("sort", "new")
	vals.Set("t", "all")

	canonical := &url.URL{Scheme: "https", Host: "old.reddit.com", Path: "/search", RawQuery: vals.Encode()}
	return canonical.String()
}

// SearchQuery returns the q parameter of a search URL, or "".
func SearchQuery(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(u.Query().Get("q"))
}

// isSearchURL reports whether a reddit URL is a search page (/search or
// /r/{sub}/search).
func isSearchURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	for _, seg := range strings.Split(strings.Trim(u.Path, "/"), "/") {
		if strings.EqualFold(seg, "search") {
			return true
		}
	}
	return false
}

// subredditFromPath returns the subreddit in an /r/{sub}/search path, or "".
func subredditFromPath(p string) string {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	if len(parts) >= 3 && strings.EqualFold(parts[0], "r") && strings.EqualFold(parts[2], "search") {
		return strings.TrimSpace(parts[1])
	}
	return ""
}

// hasSubredditToken reports whether q already scopes to sub.
func hasSubredditToken(q, sub string) bool {
	want := "subreddit:" + strings.ToLower(strings.TrimSpace(sub))
	for _, tok := range strings.Fields(q) {
		if strings.EqualFold(tok, want) {
			return true
		}
	}
	return false
}

// Target is a subreddit or user profile resolved to its posts listing.
type Target struct {
	// Kind is "r" for a subreddit or "u" for a user profile.
	Kind string
	// Name is the subreddit or username, without a prefix.
	Name string
	// URL is the old.reddit.com listing URL the client fetches.
	URL string
}

// DisplayName returns "r/{name}" or "u/{name}".
func (t Target) DisplayName() string {
	if t.Kind == "r" {
		return "r/" + t.Name
	}
	return "u/" + t.Name
}

// HomeURL returns the human page for the target on www.reddit.com.
func (t Target) HomeURL() string {
	if t.Kind == "r" {
		return webBase + "/r/" + t.Name
	}
	return webBase + "/user/" + t.Name
}

// SubredditTarget resolves a subreddit name to a listing target.
func SubredditTarget(name string) Target {
	name = strings.TrimPrefix(strings.TrimSpace(name), "r/")
	return Target{Kind: "r", Name: name, URL: listingBase + "/r/" + name + "/new/"}
}

// UserTarget resolves a username to a user posts listing target.
func UserTarget(name string) Target {
	name = strings.TrimPrefix(strings.TrimSpace(name), "u/")
	return Target{
		Kind: "u",
		Name: name,
		URL:  listingBase + "/user/" + name + "/submitted/?sort=new",
	}
}

// ListingTarget resolves a reddit subreddit or user posts URL to a Target. It
// accepts the legacy .rss shapes and the listing shapes, but rejects search
// URLs and non-post paths: only posts are in scope.
func ListingTarget(raw string) (Target, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || !IsRedditHost(u.Hostname()) || isSearchURL(u) {
		return Target{}, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		return Target{}, false
	}

	switch strings.ToLower(parts[0]) {
	case "r":
		sub := strings.TrimSuffix(parts[1], ".rss")
		if sub == "" || !subredditRestOK(parts[2:]) {
			return Target{}, false
		}
		listing := &url.URL{Scheme: "https", Host: "old.reddit.com", Path: "/r/" + sub + "/new/"}
		if q := paginationQuery(u); len(q) > 0 {
			listing.RawQuery = q.Encode()
		}
		return Target{Kind: "r", Name: sub, URL: listing.String()}, true
	case "user", "u":
		name := strings.TrimSuffix(parts[1], ".rss")
		if name == "" || !userRestOK(parts[2:]) {
			return Target{}, false
		}
		listing := &url.URL{Scheme: "https", Host: "old.reddit.com", Path: "/user/" + name + "/submitted/"}
		q := paginationQuery(u)
		q.Set("sort", "new")
		listing.RawQuery = q.Encode()
		return Target{Kind: "u", Name: name, URL: listing.String()}, true
	}
	return Target{}, false
}

// subredditRestOK reports whether the segments after /r/{sub} are a posts
// listing shape. Empty, .rss, new and new/.rss are accepted. Anything else
// (search, wiki, an explicit post permalink) is not a listing.
func subredditRestOK(rest []string) bool {
	rest = trimEmpty(rest)
	switch len(rest) {
	case 0:
		return true
	case 1:
		switch strings.ToLower(rest[0]) {
		case ".rss", "new", "new.rss", "hot", "hot.rss", "top", "top.rss",
			"rising", "rising.rss", "controversial", "controversial.rss":
			return true
		}
	case 2:
		switch strings.ToLower(rest[0]) {
		case "new", "hot", "top", "rising", "controversial":
			if strings.EqualFold(rest[1], ".rss") {
				return true
			}
		}
	}
	return false
}

// userRestOK reports whether the segments after /user/{name} are a submitted
// posts listing. Empty, .rss, submitted, submitted.rss and submitted/new are
// accepted. Other profile tabs are rejected.
func userRestOK(rest []string) bool {
	rest = trimEmpty(rest)
	switch len(rest) {
	case 0:
		return true
	case 1:
		switch strings.ToLower(rest[0]) {
		case ".rss", "submitted", "submitted.rss":
			return true
		}
	case 2:
		if strings.EqualFold(rest[0], "submitted") {
			switch strings.ToLower(rest[1]) {
			case ".rss", "new", "new.rss", "hot", "hot.rss", "top", "top.rss":
				return true
			}
		}
	}
	return false
}

// paginationQuery copies the listing cursor and NSFW params from a listing or
// next-page URL. The fetch target itself is always newest-first.
func paginationQuery(u *url.URL) url.Values {
	out := url.Values{}
	if u == nil {
		return out
	}
	in := u.Query()
	for _, key := range []string{"after", "before", "count", "include_over_18"} {
		if v := in.Get(key); v != "" {
			out.Set(key, v)
		}
	}
	return out
}

// trimEmpty drops empty segments created by a trailing slash.
func trimEmpty(in []string) []string {
	out := in[:0]
	for _, s := range in {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// TargetToken returns the "r/{sub}" or "u/{name}" token a posts URL represents,
// lowercased, or "" for a search URL. It lets a caller match a post's
// categories back to a subscription.
func TargetToken(raw string) string {
	if CanonicalSearchURL(raw) != "" {
		return ""
	}
	target, ok := ListingTarget(raw)
	if !ok {
		return ""
	}
	return target.Kind + "/" + strings.ToLower(target.Name)
}

// CanonicalizeURL normalizes a posts URL to its listing shape, or a search URL
// to its canonical one, and returns other URLs unchanged. It is idempotent.
func CanonicalizeURL(raw string) string {
	if c := CanonicalSearchURL(raw); c != "" {
		return c
	}
	if target, ok := ListingTarget(raw); ok {
		return target.URL
	}
	return raw
}

// Permalink normalizes a reddit post permalink (absolute or a host-relative
// path like /r/{sub}/comments/...) to the www host, or "" when raw is not a
// reddit post URL.
func Permalink(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.Host == "" {
		// A bare path only makes sense as a reddit permalink.
		if !strings.Contains(u.Path, "/comments/") {
			return ""
		}
		base, _ := url.Parse(webBase)
		u = base.ResolveReference(u)
	}
	if !IsRedditHost(u.Hostname()) || !strings.Contains(u.Path, "/comments/") {
		return ""
	}
	u.Scheme = "https"
	u.Host = "www.reddit.com"
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

// PostID extracts the subreddit and post id from a reddit post URL like
// /r/{sub}/comments/{id}/slug or /comments/{id}/slug.
func PostID(link string) (sub, id string, ok bool) {
	u, err := url.Parse(link)
	if err != nil || !IsRedditHost(u.Hostname()) {
		return "", "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) >= 4 && parts[0] == "r" && parts[2] == "comments" && parts[3] != "" {
		return parts[1], parts[3], true
	}
	if len(parts) >= 2 && parts[0] == "comments" && parts[1] != "" {
		return "", parts[1], true
	}
	return "", "", false
}

// GalleryID returns the gallery id when dest is reddit's own gallery page
// (https://www.reddit.com/gallery/{id}).
func GalleryID(dest string) (string, bool) {
	u, err := url.Parse(dest)
	if err != nil || !IsRedditHost(u.Hostname()) {
		return "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 2 && parts[0] == "gallery" && parts[1] != "" {
		return parts[1], true
	}
	return "", false
}

// imgExtensions are the file extensions treated as images.
var imgExtensions = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".avif": true, ".bmp": true,
}

// IsImagePathURL reports whether raw points directly at an image by its URL
// path extension. Signed URLs (photo.jpg?e=...) still match.
func IsImagePathURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Path == "" {
		return false
	}
	return imgExtensions[strings.ToLower(path.Ext(u.Path))]
}

// IsImageDestination reports whether raw points at an image, either by path
// extension or because it is served by a reddit/imgur image host.
func IsImageDestination(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	return IsImagePathURL(raw) || isImageHost(u.Hostname())
}

func isImageHost(host string) bool {
	switch strings.ToLower(host) {
	case "i.redd.it", "preview.redd.it", "i.imgur.com":
		return true
	}
	return false
}

// HostOf returns a URL's lowercase host, or "" when it cannot be parsed.
func HostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
