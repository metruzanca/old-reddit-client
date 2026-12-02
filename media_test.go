package oldreddit

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func TestMediaImage(t *testing.T) {
	c := New(Config{})
	m := c.Media(context.Background(), MediaRequest{Destination: "https://i.redd.it/x.jpeg"})
	if len(m.Images) != 1 || m.Images[0] != "https://i.redd.it/x.jpeg" {
		t.Fatalf("media = %+v", m)
	}
}

func TestMediaPreviewRewritesToFullImage(t *testing.T) {
	c := New(Config{})
	m := c.Media(context.Background(), MediaRequest{Destination: "https://preview.redd.it/abc123.jpeg?width=640"})
	if len(m.Images) != 1 || m.Images[0] != "https://i.redd.it/abc123.jpg" {
		t.Fatalf("media = %+v", m)
	}
}

func TestMediaGallery(t *testing.T) {
	old := EmbedBaseURL
	EmbedBaseURL = "https://embed.test"
	t.Cleanup(func() { EmbedBaseURL = old })

	tr := &fakeTransport{do: func(context.Context, Request) (Response, error) {
		return Response{Status: http.StatusOK, Body: []byte(`<img src="https://preview.redd.it/abc123def.jpg?width=1080">`)}, nil
	}}
	c := New(Config{Transport: tr})
	m := c.Media(context.Background(), MediaRequest{
		Link:        "https://www.reddit.com/r/pics/comments/1a/pic/",
		Destination: "https://www.reddit.com/gallery/abc",
	})
	if len(m.Images) != 1 || m.Images[0] != "https://i.redd.it/abc123def.jpg" {
		t.Fatalf("media = %+v", m)
	}
	if tr.last.URL != "https://embed.test/r/pics/comments/abc" {
		t.Fatalf("embed URL = %q", tr.last.URL)
	}
}

func TestMediaExternalNoEmbed(t *testing.T) {
	tr := &fakeTransport{do: func(context.Context, Request) (Response, error) {
		return Response{Status: http.StatusNotFound}, nil
	}}
	c := New(Config{Transport: tr})
	m := c.Media(context.Background(), MediaRequest{Destination: "https://example.com/article"})
	if m.ExternalURL != "https://example.com/article" || m.EmbedURL != "" || len(m.Images) != 0 {
		t.Fatalf("media = %+v", m)
	}
}

func TestMediaEmpty(t *testing.T) {
	c := New(Config{})
	if m := c.Media(context.Background(), MediaRequest{}); m.ExternalURL != "" || m.EmbedURL != "" || len(m.Images) != 0 {
		t.Fatalf("media = %+v", m)
	}
}

func TestPostKind(t *testing.T) {
	cases := []struct {
		name string
		post Post
		want Kind
	}{
		{"external link", Post{Destination: "https://example.com/x", PreviewImage: "https://external-preview.redd.it/x.jpeg"}, KindLink},
		{"gallery", Post{Destination: "https://www.reddit.com/gallery/abc", PreviewImage: "https://preview.redd.it/x.jpeg?crop=1:1,smart"}, KindGallery},
		{"video", Post{Destination: "https://v.redd.it/abc", PreviewImage: "https://preview.redd.it/x.jpeg?crop=1:1,smart"}, KindVideo},
		{"image", Post{Destination: "https://i.redd.it/x.jpeg"}, KindImage},
		{"self", Post{Destination: "https://www.reddit.com/r/s/comments/1a/t/", IsSelf: true}, KindText},
		{"link thumbnail only", Post{PreviewImage: "https://external-preview.redd.it/x.jpeg"}, KindLink},
		{"gallery thumbnail only", Post{PreviewImage: "https://preview.redd.it/x.jpeg?crop=1:1,smart"}, KindGallery},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.post.Kind(); got != tc.want {
				t.Fatalf("Kind = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFullImageURL(t *testing.T) {
	if got := FullImageURL("https://preview.redd.it/abc.jpeg?width=640"); got != "https://i.redd.it/abc.jpg" {
		t.Fatalf("FullImageURL = %q", got)
	}
	if got := FullImageURL("https://i.redd.it/abc.jpg"); got != "" {
		t.Fatalf("non-preview should not rewrite: %q", got)
	}
}

func ExampleClient_Subreddit() {
	tr := &fakeTransport{do: func(context.Context, Request) (Response, error) {
		return Response{Status: http.StatusOK, Body: []byte(`<div class="thing" data-fullname="t3_abc123" data-type="self" data-author="alice" data-subreddit="golang" data-permalink="/r/golang/comments/abc123/hello/" data-url="https://www.reddit.com/r/golang/comments/abc123/hello/" data-timestamp="1700000000"><p class="title"><a class="title">Hello</a></p></div>`)}, nil
	}}
	client := New(Config{Transport: tr})
	client.SetAuth(Auth{Session: "reddit_session_cookie_value"})

	results, err := client.Subreddit(context.Background(), "golang")
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, post := range results.Posts {
		fmt.Printf("%s %s\n", post.Fullname, post.Title)
	}
	// Output: t3_abc123 Hello
}
