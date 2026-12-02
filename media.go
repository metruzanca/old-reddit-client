package oldreddit

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/metruzanca/old-reddit-client/oembed"
)

// EmbedBaseURL hosts reddit's embed pages, which render a post's full media
// (including every gallery image) and are served without a login. A var so
// tests can point it at a mock host.
var EmbedBaseURL = "https://embed.reddit.com"

// MediaRequest says which post's view-time media to resolve.
type MediaRequest struct {
	// Link is the post permalink, used to find its subreddit and post id.
	Link string
	// Destination is the post's content URL: the external destination, the
	// reddit gallery page, or a direct image URL.
	Destination string
}

// Media is a post's resolved view-time media. Images is a gallery of full-res
// images; EmbedURL is an embeddable player's iframe source; ExternalURL is a
// non-embeddable external destination.
type Media struct {
	ExternalURL string
	EmbedURL    string
	Images      []string
}

// Media resolves a post's media. A gallery is fetched from reddit's embed page
// (cached per post), an image URL is rewritten to its full-res original, and
// any other external page is checked for an oEmbed player. It never returns an
// error: an unresolvable destination is just an ExternalURL.
func (c *Client) Media(ctx context.Context, req MediaRequest) Media {
	dest := strings.TrimSpace(req.Destination)
	if dest == "" {
		return Media{}
	}
	if gid, ok := GalleryID(dest); ok {
		sub, _, _ := PostID(req.Link)
		return Media{Images: c.galleryImages(ctx, sub, gid)}
	}
	if IsImagePathURL(dest) {
		if full := FullImageURL(dest); full != "" {
			dest = full
		}
		return Media{Images: []string{dest}}
	}
	if e, err := c.embed(ctx, dest); err == nil && e.Src != "" {
		return Media{ExternalURL: dest, EmbedURL: e.Src}
	}
	return Media{ExternalURL: dest}
}

// embed discovers a page's oEmbed player through the client's Transport.
func (c *Client) embed(ctx context.Context, pageURL string) (oembed.Embed, error) {
	return oembed.DiscoverWith(ctx, func(ctx context.Context, rawurl string) (int, []byte, error) {
		resp, err := c.getRaw(ctx, rawurl)
		if err != nil {
			return 0, nil, err
		}
		return resp.Status, resp.Body, nil
	}, pageURL)
}

type galleryEntry struct {
	imgs []string
	at   time.Time
}

const (
	galleryTTL = 15 * time.Minute
	galleryCap = 1000
)

// galleryImages returns the full-res image URLs of a gallery post, fetched from
// its embed page. Results are cached per post id. A failed fetch is cached as an
// empty result for the same TTL.
func (c *Client) galleryImages(ctx context.Context, sub, id string) []string {
	if id == "" {
		return nil
	}
	if imgs, ok := c.galleryGet(id); ok {
		return imgs
	}
	var imgs []string
	if sub != "" {
		pageURL := EmbedBaseURL + "/r/" + sub + "/comments/" + id
		if resp, err := c.getRaw(ctx, pageURL); err == nil && resp.Status < 400 {
			imgs = galleryImagesFromHTML(resp.Body)
		}
	}
	c.gallerySet(id, imgs)
	return imgs
}

func (c *Client) galleryGet(id string) ([]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.gallery[id]
	if !ok || time.Since(e.at) > galleryTTL {
		return nil, false
	}
	return e.imgs, true
}

func (c *Client) gallerySet(id string, imgs []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gallery == nil {
		c.gallery = make(map[string]galleryEntry)
	}
	if len(c.gallery) >= galleryCap {
		for k := range c.gallery {
			delete(c.gallery, k)
			break
		}
	}
	c.gallery[id] = galleryEntry{imgs: imgs, at: time.Now()}
}

// FullImageURL rewrites a preview.redd.it/{id}.{ext} URL to the full-res
// i.redd.it/{id}.{ext} original. Reddit signs preview URLs per-size, but the
// i.redd.it original needs no signature and serves unauthenticated.
func FullImageURL(previewURL string) string {
	u, err := url.Parse(previewURL)
	if err != nil || u.Hostname() != "preview.redd.it" {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 1 {
		return ""
	}
	id, ext, ok := strings.Cut(parts[0], ".")
	if !ok || id == "" || ext == "" {
		return ""
	}
	if ext == "jpeg" {
		ext = "jpg"
	}
	return "https://i.redd.it/" + id + "." + ext
}

// galleryImgRe matches a preview.redd.it URL and captures the file id and
// extension (e.g. .../whiskers-v0-9z8x7c6v.jpg).
var galleryImgRe = regexp.MustCompile(`preview\.redd\.it/[^"'\s]*?([A-Za-z0-9_]{6,})\.(jpe?g|png|gif)`)

// galleryImagesFromHTML extracts the gallery's image file ids from an embed
// page and rewrites them to full-res i.redd.it URLs.
func galleryImagesFromHTML(body []byte) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range galleryImgRe.FindAllSubmatch(body, -1) {
		u := "https://i.redd.it/" + string(m[1]) + "." + string(m[2])
		if seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
		if len(out) >= 25 {
			break
		}
	}
	return out
}
