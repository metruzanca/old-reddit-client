# old-reddit-client

A Go client for reading `old.reddit.com`. It fetches subreddit and user
listings, search results, galleries and embeddable media from reddit's HTML.

Reddit's listing and search pages are login-gated, so a client needs a
`reddit_session` cookie or an account it can sign in with.

The package is self-contained: no feed-reader types, no host interfaces, no
opinions about how you store or display a post. It performs HTTP through a
replaceable `Transport` and returns plain Go values.

## Install

```bash
go get github.com/metruzanca/old-reddit-client
```

## Read a subreddit

```go
client := oldreddit.New(oldreddit.Config{})
client.SetAuth(oldreddit.Auth{Session: "your reddit_session cookie"})

page, err := client.Subreddit(context.Background(), "golang")
if err != nil {
    log.Fatal(err)
}
for _, post := range page.Posts {
    fmt.Println(post.Fullname, post.Title, post.Permalink)
}
```

A user's submitted posts:

```go
page, err := client.UserPosts(ctx, "some-user")
```

## Search

Pass any reddit search URL. The client normalizes it to
`old.reddit.com/search` with `sort=new` and `t=all`; an `/r/{sub}/search` path
becomes a `subreddit:` term.

```go
page, err := client.Search(ctx, "https://old.reddit.com/r/golang/search?q=generics")
```

The same page of results is also reachable from a stored URL with
`oldreddit.CanonicalSearchURL`. Paging:

```go
for page != nil {
    for _, post := range page.Posts {
        fmt.Println(post.Title)
    }
    if page.NextPageURL == "" {
        break
    }
    page, err = client.Search(ctx, page.NextPageURL)
}
```

## Posts

`oldreddit.Post` carries the fields reddit exposes: `Fullname` (`t3_<id>`),
`Title`, `Permalink`, `Destination`, `Author`, `Subreddit`, `BodyHTML`,
`PreviewImage`, `IsSelf` and `PublishedAt`.

Helpers:

- `post.Kind()` classifies the post as text, image, gallery, link or video.
- `post.GalleryID()` returns the gallery id for a gallery post.
- `oldreddit.FullImageURL(preview)` rewrites a signed preview URL to the
  full-resolution `i.redd.it` original.

## Media

```go
media := client.Media(ctx, oldreddit.MediaRequest{
    Link:        post.Permalink,
    Destination: post.Destination,
})
// media.Images for a gallery or image post,
// media.EmbedURL for an embeddable player,
// media.ExternalURL for anything else.
```

## Auth

Two ways to sign in:

- **Session cookie (recommended).** The `reddit_session` value from a logged-in
  `old.reddit.com` browser session.
- **Username and password.** The client attempts reddit's legacy form login.
  Reddit protects login with a captcha and 2FA, so this is best-effort; use the
  cookie when the account needs either.

If you pass a session, no login is attempted.

## Transport

By default requests use `net/http`. Replace the transport to route through an
existing HTTP stack, add tracing, or obey a shared rate limiter:

```go
type Transport interface {
    Do(ctx context.Context, req oldreddit.Request) (oldreddit.Response, error)
}

client := oldreddit.New(oldreddit.Config{
    Transport: myTransport{},
})
```

Sign-in and account lookups use `Config.HTTPClient` instead, because they need
direct response and cookie access. Both default to `net/http`.

## Errors

The package has its own error values:

- `oldreddit.ErrNotConfigured` when no session or credentials are set.
- `oldreddit.ErrLoginRequired` when reddit answers with its login wall or a
  block page.
- `*oldreddit.HTTPError` for an error status, with `RetryAfter` set on a 429.
- `*oldreddit.GoneError` when a community or profile is banned, deleted or
  suspended.
- `oldreddit.ErrNotRedditURL`, `ErrNotSearchURL`, `ErrNotListingURL` for URL
  shape mismatches.

Use `errors.Is` and `errors.As`.

## Notes

- A result's image is taken from the post's external destination when it is an
  image, not from reddit's signed preview thumbnail.
- A post's identity is its reddit fullname (`t3_<id>`), the same in every
  listing and search result.
- `IncludeNSFW` adds reddit's `include_over_18=on` and, for user listings, the
  `over18` cookie. A URL that already sets the parameter keeps it.
- Gallery images are read from reddit's embed page and cached briefly.
