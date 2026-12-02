package oldreddit

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

// listingFixture mirrors old.reddit.com's /new listing markup: each post is a
// div.thing with data-* attributes, a title anchor, a tagline time, and an
// optional usertext-body for self posts.
const listingFixture = `<!doctype html><html><body>
<div class=" thing id-t3_abc123 odd link " data-fullname="t3_abc123" data-type="link" data-author="alice" data-subreddit="golang" data-permalink="/r/golang/comments/abc123/some_title/" data-url="https://example.com/article" data-timestamp="1700000000">
  <a class="thumbnail may-blank" href="https://example.com/article"><img src="//external-preview.redd.it/example123.jpeg?width=140&amp;height=140&amp;crop=1:1,smart&amp;auto=webp&amp;s=sig" width="70" height="70" alt=""></a>
  <div class="entry unvoted">
    <div class="top-matter">
      <p class="title"><a class="title may-blank" href="https://example.com/article">Some &amp; Title</a> <span class="domain">(<span>example.com</span>)</span></p>
      <p class="tagline">submitted <time datetime="2023-11-14T22:13:20+00:00">then</time> by <a class="author" href="/user/alice">alice</a> to <a class="subreddit" href="/r/golang/">r/golang</a></p>
    </div>
  </div>
</div>
<div class=" thing id-t3_self1 even link self" data-fullname="t3_self1" data-type="self" data-author="bob" data-subreddit="lounge" data-permalink="/r/lounge/comments/self1/hello/" data-url="https://www.reddit.com/r/lounge/comments/self1/hello/" data-timestamp="1700000001000">
  <div class="entry">
    <p class="title"><a class="title" href="https://www.reddit.com/r/lounge/comments/self1/hello/">Hello</a></p>
    <div class="expando"><div class="usertext-body may-blank-within md-container"><div class="md"><p>Self text</p></div></div></div>
  </div>
</div>
<div class=" thing id-t3_img1 odd link" data-fullname="t3_img1" data-author="carol" data-subreddit="pics" data-permalink="/r/pics/comments/img1/pic/" data-url="https://i.redd.it/img1.jpeg" data-timestamp="1700000002000">
  <div class="entry"><p class="title"><a class="title" href="https://i.redd.it/img1.jpeg">Pic</a></p></div>
</div>
<span class="next-button"><a href="/r/golang/new/?count=25&amp;after=t3_abc123">next</a></span>
</body></html>`

const (
	bannedListing = `<html><head><title>examplecommunity: banned</title></head><body><p>This community has been banned</p></body></html>`
	deletedUser   = `<html><head><title>sampleuser: deleted</title></head><body></body></html>`
	suspendedUser = `<html><head><title>sampleuser: suspended</title></head><body></body></html>`
	notFoundPage  = `<html><head><title>reddit.com: page not found</title></head><body><h1>page not found</h1></body></html>`
)

func TestParseListing(t *testing.T) {
	posts := ParseListing([]byte(listingFixture))
	if len(posts) != 3 {
		t.Fatalf("posts = %d, want 3", len(posts))
	}

	first := posts[0]
	if first.Fullname != "t3_abc123" || first.ID != "abc123" {
		t.Errorf("identity = %q/%q", first.Fullname, first.ID)
	}
	if first.Title != "Some & Title" {
		t.Errorf("Title = %q", first.Title)
	}
	if first.Permalink != "https://www.reddit.com/r/golang/comments/abc123/some_title/" {
		t.Errorf("Permalink = %q", first.Permalink)
	}
	if first.Destination != "https://example.com/article" {
		t.Errorf("Destination = %q", first.Destination)
	}
	if first.PreviewImage != "https://external-preview.redd.it/example123.jpeg?width=140&height=140&crop=1:1,smart&auto=webp&s=sig" {
		t.Errorf("PreviewImage = %q", first.PreviewImage)
	}
	if first.Subreddit != "golang" || first.Author != "alice" {
		t.Errorf("author/sub = %q/%q", first.Author, first.Subreddit)
	}
	if want := time.Date(2023, 11, 14, 22, 13, 20, 0, time.UTC); !first.PublishedAt.Equal(want) {
		t.Errorf("PublishedAt = %v, want %v", first.PublishedAt, want)
	}
	if first.Kind() != KindLink {
		t.Errorf("Kind = %v, want link", first.Kind())
	}

	self := posts[1]
	if !strings.Contains(self.BodyHTML, "Self text") {
		t.Errorf("BodyHTML = %q", self.BodyHTML)
	}
	if !self.IsSelf {
		t.Error("self post should be marked self")
	}
	if self.PreviewImage != "" {
		t.Errorf("self should not have a preview: %q", self.PreviewImage)
	}
	if self.Subreddit != "lounge" || self.Author != "bob" {
		t.Errorf("self author/sub = %q/%q", self.Author, self.Subreddit)
	}
	if self.Kind() != KindText {
		t.Errorf("self Kind = %v, want text", self.Kind())
	}

	img := posts[2]
	if img.Destination != "https://i.redd.it/img1.jpeg" {
		t.Errorf("Destination = %q", img.Destination)
	}
	if img.Kind() != KindImage {
		t.Errorf("img Kind = %v, want image", img.Kind())
	}
}

func TestListingThumbnailPreviewHost(t *testing.T) {
	body := `<div class="thing" data-fullname="t3_v1" data-type="link" data-author="a" data-subreddit="s" data-permalink="/r/s/comments/v1/t/" data-url="https://v.redd.it/abc">
  <a class="thumbnail"><img src="//preview.redd.it/vid1.jpeg?width=140&amp;height=140&amp;crop=1:1,smart&amp;s=sig"></a>
  <p class="title"><a class="title">V</a></p>
</div>`
	posts := ParseListing([]byte(body))
	if len(posts) != 1 {
		t.Fatalf("posts = %d", len(posts))
	}
	if posts[0].PreviewImage != "https://preview.redd.it/vid1.jpeg?width=140&height=140&crop=1:1,smart&s=sig" {
		t.Fatalf("PreviewImage = %q", posts[0].PreviewImage)
	}
}

func TestListingThumbnailRejectsDefaultIcon(t *testing.T) {
	body := `<div class="thing" data-fullname="t3_d1" data-type="link" data-author="a" data-subreddit="s" data-permalink="/r/s/comments/d1/t/" data-url="https://example.com/article">
  <a class="thumbnail default"><img src="https://www.redditstatic.com/icon.png"></a>
  <p class="title"><a class="title">T</a></p>
</div>`
	posts := ParseListing([]byte(body))
	if len(posts) != 1 {
		t.Fatalf("posts = %d", len(posts))
	}
	if posts[0].PreviewImage != "" {
		t.Fatalf("default icon should not become a preview: %q", posts[0].PreviewImage)
	}
}

func TestListingNextPage(t *testing.T) {
	got := listingNextPage([]byte(listingFixture))
	if got != "https://old.reddit.com/r/golang/new/?count=25&after=t3_abc123" {
		t.Fatalf("next = %q", got)
	}
	if listingNextPage([]byte("<html></html>")) != "" {
		t.Fatal("expected empty next page")
	}
}

func TestGoneError(t *testing.T) {
	cases := []struct {
		name   string
		target Target
		status int
		body   string
		kind   string
		state  string
		ok     bool
	}{
		{"banned community", Target{Kind: "r", Name: "examplecommunity"}, 404, bannedListing, "community", "banned", true},
		{"deleted community", Target{Kind: "r", Name: "gone"}, 404, `<html><head><title>gone: deleted</title></head></html>`, "community", "deleted", true},
		{"deleted profile", Target{Kind: "u", Name: "gone"}, 404, deletedUser, "profile", "deleted", true},
		{"suspended profile", Target{Kind: "u", Name: "gone"}, 404, suspendedUser, "profile", "suspended", true},
		{"generic 404", Target{Kind: "u", Name: "typo"}, 404, notFoundPage, "", "", false},
		{"generic 404 community", Target{Kind: "r", Name: "typo"}, 404, notFoundPage, "", "", false},
		{"not eligible status", Target{Kind: "r", Name: "x"}, 500, bannedListing, "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := goneError(tc.target, Response{Status: tc.status, Body: []byte(tc.body)})
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
			if !ok {
				return
			}
			if got.Kind != tc.kind || got.State != tc.state || got.StatusCode != tc.status {
				t.Fatalf("gone = %+v", got)
			}
		})
	}
}

func TestFetchListing(t *testing.T) {
	tr := &fakeTransport{do: func(context.Context, Request) (Response, error) {
		return Response{Status: http.StatusOK, Body: []byte(listingFixture)}, nil
	}}
	c := New(Config{Transport: tr})
	c.SetAuth(Auth{Session: "abc"})
	c.SetOptions(Options{IncludeNSFW: true})

	res, err := c.FetchListing(context.Background(), SubredditTarget("golang"))
	if err != nil {
		t.Fatalf("FetchListing: %v", err)
	}
	if len(res.Posts) != 3 {
		t.Fatalf("posts = %d", len(res.Posts))
	}
	if !strings.Contains(tr.last.URL, "old.reddit.com/r/golang/new/") {
		t.Errorf("listing URL = %q", tr.last.URL)
	}
	if cookie := tr.last.Header.Get("Cookie"); !strings.Contains(cookie, "reddit_session=abc") || !strings.Contains(cookie, "over18=1") {
		t.Errorf("Cookie = %q", cookie)
	}
	if res.NextPageURL == "" {
		t.Error("expected next page URL")
	}
}

func TestFetchListingUnconfigured(t *testing.T) {
	calls := 0
	tr := &fakeTransport{do: func(context.Context, Request) (Response, error) {
		calls++
		return Response{Status: http.StatusOK}, nil
	}}
	c := New(Config{Transport: tr})
	_, err := c.FetchListing(context.Background(), SubredditTarget("golang"))
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
	if calls != 0 {
		t.Fatalf("calls = %d, want 0", calls)
	}
}

func TestFetchListingLoginWall(t *testing.T) {
	tr := &fakeTransport{do: func(context.Context, Request) (Response, error) {
		return Response{Status: http.StatusOK, Body: []byte(`<html><div id="login-form">login</div></html>`)}, nil
	}}
	c := New(Config{Transport: tr})
	c.SetAuth(Auth{Session: "expired"})
	_, err := c.FetchListing(context.Background(), SubredditTarget("golang"))
	if !errors.Is(err, ErrLoginRequired) {
		t.Fatalf("err = %v, want ErrLoginRequired", err)
	}
}

func TestFetchListingGone(t *testing.T) {
	tr := &fakeTransport{do: func(context.Context, Request) (Response, error) {
		return Response{Status: http.StatusNotFound, Body: []byte(bannedListing)}, nil
	}}
	c := New(Config{Transport: tr})
	c.SetAuth(Auth{Session: "abc"})
	_, err := c.FetchListing(context.Background(), SubredditTarget("examplecommunity"))
	var gone *GoneError
	if !errors.As(err, &gone) {
		t.Fatalf("err = %v, want *GoneError", err)
	}
	if gone.Kind != "community" || gone.State != "banned" || gone.StatusCode != 404 {
		t.Fatalf("gone = %+v", gone)
	}
}

func TestFetchListingGenericNotFound(t *testing.T) {
	tr := &fakeTransport{do: func(context.Context, Request) (Response, error) {
		return Response{Status: http.StatusNotFound, Body: []byte(notFoundPage)}, nil
	}}
	c := New(Config{Transport: tr})
	c.SetAuth(Auth{Session: "abc"})
	_, err := c.FetchListing(context.Background(), UserTarget("typo"))
	var he *HTTPError
	if !errors.As(err, &he) {
		t.Fatalf("err = %v, want *HTTPError", err)
	}
	var gone *GoneError
	if errors.As(err, &gone) {
		t.Fatalf("generic 404 should not be gone: %+v", gone)
	}
}

func TestIsListingPage(t *testing.T) {
	if !IsListingPage([]byte(`<div id="siteTable"></div>`)) {
		t.Error("site table should count as a listing")
	}
	if !IsListingPage([]byte(`<div class="thing link"></div>`)) {
		t.Error("thing block should count as a listing")
	}
	if IsListingPage([]byte(`<html><div id="login-form"></div></html>`)) {
		t.Error("login form is not a listing")
	}
}
