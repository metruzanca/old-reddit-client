package oldreddit

import (
	"net/url"
	"strings"
	"time"
)

// Post is one reddit submission, as read from a listing or a search result.
type Post struct {
	// ID is the base36 post id (without the t3_ prefix).
	ID string
	// Fullname is reddit's canonical post identity, "t3_{id}".
	Fullname string
	// Title is the post title.
	Title string
	// Permalink is the post's www.reddit.com permalink.
	Permalink string
	// Destination is the external content URL a post points at. For a self
	// post it is the permalink; for a gallery it is reddit's gallery page.
	Destination string
	// Author is the username, without the u/ prefix.
	Author string
	// Subreddit is the subreddit name, without the r/ prefix.
	Subreddit string
	// BodyHTML is the self-post body markup, when the page carries one.
	BodyHTML string
	// PreviewImage is reddit's own preview image for the post destination. It
	// is a signed URL and may expire.
	PreviewImage string
	// IsSelf reports whether the post is a text post.
	IsSelf bool
	// PublishedAt is the post time, or the zero time when the page has none.
	PublishedAt time.Time
}

// Results is one page of posts and the URL of the next page, if any.
type Results struct {
	// CanonicalURL is the URL that was fetched.
	CanonicalURL string
	Posts        []Post
	NextPageURL  string
}

// Kind classifies a post's primary content.
type Kind int

const (
	// KindText is a self post, or a post with no stronger signal.
	KindText Kind = iota
	// KindImage is a single-image post.
	KindImage
	// KindGallery is a reddit gallery.
	KindGallery
	// KindLink is a post whose content is an external site.
	KindLink
	// KindVideo is a reddit-hosted video.
	KindVideo
)

// Kind classifies the post from its destination first, then its preview image.
// The destination is the stronger signal: a preview alone can belong to a
// link, a gallery or a video.
func (p Post) Kind() Kind {
	if dest := strings.TrimSpace(p.Destination); dest != "" {
		if _, ok := GalleryID(dest); ok {
			return KindGallery
		}
		if IsImageDestination(dest) {
			return KindImage
		}
		host := strings.ToLower(HostOf(dest))
		if host == "v.redd.it" {
			return KindVideo
		}
		if !IsRedditHost(host) && !IsRedditMediaHost(host) {
			return KindLink
		}
	}
	if isExternalPreview(p.PreviewImage) {
		return KindLink
	}
	if isGalleryPreview(p.PreviewImage) {
		return KindGallery
	}
	return KindText
}

// GalleryID returns the post's gallery id when it is a gallery post.
func (p Post) GalleryID() (string, bool) {
	return GalleryID(p.Destination)
}

// isExternalPreview reports whether an image URL is reddit's thumbnail for an
// external destination, which marks a link post.
func isExternalPreview(imageURL string) bool {
	u, err := url.Parse(imageURL)
	return err == nil && u.Hostname() == "external-preview.redd.it"
}

// isGalleryPreview reports whether an image URL is a gallery's square cover.
// Galleries use crop=1:1,smart; image posts keep their natural aspect.
func isGalleryPreview(imageURL string) bool {
	u, err := url.Parse(imageURL)
	if err != nil || u.Hostname() != "preview.redd.it" {
		return false
	}
	return u.Query().Get("crop") == "1:1,smart"
}
