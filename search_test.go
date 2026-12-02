package oldreddit

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

// fakeTransport is an in-process Transport for tests.
type fakeTransport struct {
	do   func(context.Context, Request) (Response, error)
	last Request
}

func (f *fakeTransport) Do(ctx context.Context, req Request) (Response, error) {
	f.last = req
	if f.do != nil {
		return f.do(ctx, req)
	}
	return Response{Status: http.StatusOK}, nil
}

// searchFixture mirrors old.reddit.com's search result markup: the post
// identity is data-fullname only, and title/link/author/subreddit/time/
// destination live in anchors and a <time> element.
const searchFixture = `<!doctype html><html><body>
<div class=" search-result search-result-link has-thumbnail has-linkflair " data-fullname="t3_abc123">
  <a href="/r/golang/comments/abc123/some_title/" class="may-blank thumbnail "><img src="//preview.redd.it/abc123.jpeg?width=140&amp;height=140&amp;crop=1:1,smart&amp;auto=webp&amp;s=sig" width="70" height="70" alt=""></a>
  <div>
    <header class="search-result-header"><a href="https://old.reddit.com/r/golang/comments/abc123/some_title/" class="search-title may-blank">Some &amp; Title</a></header>
    <div class="search-result-meta"><span class="search-time">submitted <time title="x" datetime="2023-11-14T22:13:20+00:00">then</time></span> <span class="search-author">by <a href="https://old.reddit.com/user/example-poster" class="author may-blank id-t2_x">example-poster</a><span class="userattrs"></span></span> <span>to <a href="https://www.reddit.com/r/golang/" class="search-subreddit-link may-blank"><span>r/<span class="highlightwords">golang</span></span></a></span></div>
    <div class="search-result-footer"><span class="search-result-icon search-result-icon-external"></span><a href="https://i.redd.it/abc123.jpeg" class="search-link may-blank">https://i.redd.it/abc123.jpeg</a></div>
  </div>
</div>
<div class=" search-result search-result-link " data-fullname="t3_def456">
  <a href="/r/rust/comments/def456/other/" class="may-blank thumbnail "><img src="//preview.redd.it/def456.jpg?s=x" width="70" height="70" alt=""></a>
  <div>
    <header class="search-result-header"><a href="https://www.reddit.com/r/rust/comments/def456/other/" class="search-title may-blank">Other</a></header>
    <div class="search-result-meta"><span class="search-time">submitted <time datetime="2023-11-14T22:15:00+00:00">then</time></span> <span class="search-author">by <a href="/user/someoneelse" class="author">someoneelse</a></span> <span>to <a href="/r/rust/" class="search-subreddit-link">r/rust</a></span></div>
    <div class="search-result-footer"><span class="search-result-icon"></span><a href="https://example.com/article" class="search-link may-blank">https://example.com/article</a></div>
  </div>
</div>
<span class="next-button"><a href="https://old.reddit.com/search?q=foo&amp;sort=new&amp;t=all&amp;after=t3_def456&amp;count=25" rel="nofollow next">next</a></span>
</body></html>`

// oldSearchFixture is the older markup, where the fields are data-* attributes
// and the image is only reddit's preview thumbnail.
const oldSearchFixture = `<div class="search-result search-result-link" data-fullname="t3_old1" data-author="alice" data-subreddit="cats" data-permalink="/r/cats/comments/old1/hello/" data-timestamp="1700000000000"><a class="search-title may-blank" href="/r/cats/comments/old1/hello/">Hello</a></div>`

func TestParseSearch(t *testing.T) {
	posts := ParseSearch([]byte(searchFixture))
	if len(posts) != 2 {
		t.Fatalf("posts = %d, want 2", len(posts))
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
	if first.Destination != "https://i.redd.it/abc123.jpeg" {
		t.Errorf("Destination = %q", first.Destination)
	}
	if first.Author != "example-poster" || first.Subreddit != "golang" {
		t.Errorf("author/sub = %q/%q", first.Author, first.Subreddit)
	}
	if want := time.Date(2023, 11, 14, 22, 13, 20, 0, time.UTC); !first.PublishedAt.Equal(want) {
		t.Errorf("PublishedAt = %v, want %v", first.PublishedAt, want)
	}
	if first.Kind() != KindImage {
		t.Errorf("Kind = %v, want image", first.Kind())
	}

	second := posts[1]
	if want := time.Date(2023, 11, 14, 22, 15, 0, 0, time.UTC); !second.PublishedAt.Equal(want) {
		t.Errorf("second PublishedAt = %v, want %v", second.PublishedAt, want)
	}
	if second.Destination != "https://example.com/article" {
		t.Errorf("second Destination = %q", second.Destination)
	}
	if second.Kind() != KindLink {
		t.Errorf("second Kind = %v, want link", second.Kind())
	}
	if second.Subreddit != "rust" || second.Author != "someoneelse" {
		t.Errorf("second author/sub = %q/%q", second.Author, second.Subreddit)
	}
}

func TestParseSearchOldMarkup(t *testing.T) {
	posts := ParseSearch([]byte(oldSearchFixture))
	if len(posts) != 1 {
		t.Fatalf("posts = %d", len(posts))
	}
	p := posts[0]
	if p.Title != "Hello" || p.Permalink != "https://www.reddit.com/r/cats/comments/old1/hello/" {
		t.Errorf("post = %+v", p)
	}
	if p.Subreddit != "cats" || p.Author != "alice" {
		t.Errorf("author/sub = %q/%q", p.Author, p.Subreddit)
	}
	if want := time.Date(2023, 11, 14, 22, 13, 20, 0, time.UTC); !p.PublishedAt.Equal(want) {
		t.Errorf("PublishedAt = %v, want %v", p.PublishedAt, want)
	}
}

func TestNextPageURL(t *testing.T) {
	got := NextPageURL([]byte(searchFixture))
	want := "https://old.reddit.com/search?after=t3_def456&count=25&q=foo&sort=new&t=all"
	if got != want {
		t.Fatalf("NextPageURL = %q, want %q", got, want)
	}
	if NextPageURL([]byte("<html></html>")) != "" {
		t.Fatal("expected empty next page url")
	}
}

func TestSearch(t *testing.T) {
	tr := &fakeTransport{do: func(context.Context, Request) (Response, error) {
		return Response{Status: http.StatusOK, Body: []byte(searchFixture)}, nil
	}}
	c := New(Config{Transport: tr})
	c.SetAuth(Auth{Session: "abc"})
	c.SetOptions(Options{IncludeNSFW: true})

	res, err := c.Search(context.Background(), "https://old.reddit.com/r/golang/search?q=generics")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(res.Posts) != 2 {
		t.Fatalf("posts = %d", len(res.Posts))
	}
	if !strings.Contains(tr.last.URL, "include_over_18=on") {
		t.Errorf("NSFW toggle not applied: %q", tr.last.URL)
	}
	if !strings.Contains(tr.last.URL, "q=subreddit%3Agolang+generics") {
		t.Errorf("fetch URL not canonical: %q", tr.last.URL)
	}
	if got := tr.last.Header.Get("Cookie"); got != "reddit_session=abc" {
		t.Errorf("Cookie = %q", got)
	}
	if res.NextPageURL == "" {
		t.Error("expected a next page URL")
	}
}

func TestSearchUnconfigured(t *testing.T) {
	c := New(Config{})
	if _, err := c.Search(context.Background(), "https://old.reddit.com/search?q=x"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
}

func TestSearchLoginWall(t *testing.T) {
	tr := &fakeTransport{do: func(context.Context, Request) (Response, error) {
		return Response{Status: http.StatusOK, Body: []byte(`<html><div id="login-form">login</div></html>`)}, nil
	}}
	c := New(Config{Transport: tr})
	c.SetAuth(Auth{Session: "expired"})
	_, err := c.Search(context.Background(), "https://old.reddit.com/search?q=x")
	if !errors.Is(err, ErrLoginRequired) {
		t.Fatalf("err = %v, want ErrLoginRequired", err)
	}
}

func TestSearchStatusError(t *testing.T) {
	tr := &fakeTransport{do: func(context.Context, Request) (Response, error) {
		return Response{Status: http.StatusTooManyRequests, Header: http.Header{"Retry-After": []string{"120"}}}, nil
	}}
	c := New(Config{Transport: tr})
	c.SetAuth(Auth{Session: "abc"})
	_, err := c.Search(context.Background(), "https://old.reddit.com/search?q=x")
	var he *HTTPError
	if !errors.As(err, &he) {
		t.Fatalf("err = %v, want *HTTPError", err)
	}
	if he.StatusCode != 429 || he.RetryAfter != 2*time.Minute {
		t.Fatalf("error = %+v", he)
	}
}

func TestSearchNotSearchURL(t *testing.T) {
	c := New(Config{})
	if _, err := c.Search(context.Background(), "https://old.reddit.com/r/cats"); !errors.Is(err, ErrNotSearchURL) {
		t.Fatalf("err = %v, want ErrNotSearchURL", err)
	}
}

func TestIsLoginWall(t *testing.T) {
	if !IsLoginWall([]byte(`<div class="login-form">`)) {
		t.Error("login form should be detected")
	}
	if !IsLoginWall([]byte(`<title>blocked</title>`)) {
		t.Error("block page should be detected")
	}
	if IsLoginWall([]byte(`<div id="siteTable"></div>`)) {
		t.Error("listing should not be a login wall")
	}
}
