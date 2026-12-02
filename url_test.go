package oldreddit

import (
	"testing"
)

func TestCanonicalSearchURL(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "global search forces sort and time",
			in:   "https://old.reddit.com/search?q=author%3Aexample-poster+&include_over_18=on&sort=hot&t=week",
			want: "https://old.reddit.com/search?include_over_18=on&q=author%3Aexample-poster&sort=new&t=all",
		},
		{
			name: "subreddit search folds into a subreddit term",
			in:   "https://old.reddit.com/r/golang/search?q=generics&restrict_sr=on",
			want: "https://old.reddit.com/search?q=subreddit%3Agolang+generics&sort=new&t=all",
		},
		{
			name: "bare subreddit search",
			in:   "https://www.reddit.com/r/golang/search",
			want: "https://old.reddit.com/search?q=subreddit%3Agolang&sort=new&t=all",
		},
		{
			name: "existing subreddit token is not duplicated",
			in:   "https://old.reddit.com/r/golang/search?q=subreddit%3Agolang+generics",
			want: "https://old.reddit.com/search?q=subreddit%3Agolang+generics&sort=new&t=all",
		},
		{
			name: "any reddit host normalizes to old",
			in:   "https://www.reddit.com/search?q=foo",
			want: "https://old.reddit.com/search?q=foo&sort=new&t=all",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CanonicalSearchURL(tc.in)
			if got != tc.want {
				t.Fatalf("CanonicalSearchURL(%q) =\n  %q\nwant\n  %q", tc.in, got, tc.want)
			}
			if again := CanonicalSearchURL(got); again != got {
				t.Fatalf("not idempotent: %q -> %q", got, again)
			}
		})
	}

	for _, in := range []string{
		"https://old.reddit.com/r/golang",
		"https://old.reddit.com/r/golang/comments/abc/x/",
		"https://example.com/search?q=foo",
		"https://old.reddit.com/search",
	} {
		if got := CanonicalSearchURL(in); got != "" {
			t.Errorf("CanonicalSearchURL(%q) = %q, want empty", in, got)
		}
	}
}

func TestListingTarget(t *testing.T) {
	cases := []struct {
		in     string
		ok     bool
		kind   string
		name   string
		fetch string
		title  string
		home   string
	}{
		{"https://www.reddit.com/r/golang/.rss", true, "r", "golang", "https://old.reddit.com/r/golang/new/", "r/golang", "https://www.reddit.com/r/golang"},
		{"https://www.reddit.com/r/golang.rss", true, "r", "golang", "https://old.reddit.com/r/golang/new/", "r/golang", "https://www.reddit.com/r/golang"},
		{"https://old.reddit.com/r/golang/new/", true, "r", "golang", "https://old.reddit.com/r/golang/new/", "r/golang", "https://www.reddit.com/r/golang"},
		{"https://old.reddit.com/r/golang/new/.rss", true, "r", "golang", "https://old.reddit.com/r/golang/new/", "r/golang", "https://www.reddit.com/r/golang"},
		{"https://www.reddit.com/r/golang/top/.rss", true, "r", "golang", "https://old.reddit.com/r/golang/new/", "r/golang", "https://www.reddit.com/r/golang"},
		{"https://old.reddit.com/r/golang/new/?count=25&after=t3_x", true, "r", "golang", "https://old.reddit.com/r/golang/new/?after=t3_x&count=25", "r/golang", "https://www.reddit.com/r/golang"},
		{"https://www.reddit.com/user/sampleuser.rss", true, "u", "sampleuser", "https://old.reddit.com/user/sampleuser/submitted/?sort=new", "u/sampleuser", "https://www.reddit.com/user/sampleuser"},
		{"https://www.reddit.com/u/sampleuser/submitted.rss", true, "u", "sampleuser", "https://old.reddit.com/user/sampleuser/submitted/?sort=new", "u/sampleuser", "https://www.reddit.com/user/sampleuser"},
		{"https://old.reddit.com/user/sampleuser/submitted/?sort=new", true, "u", "sampleuser", "https://old.reddit.com/user/sampleuser/submitted/?sort=new", "u/sampleuser", "https://www.reddit.com/user/sampleuser"},
		{"https://www.reddit.com/r/golang/comments/1abc/x/", false, "", "", "", "", ""},
		{"https://www.reddit.com/r/golang/search?q=x", false, "", "", "", "", ""},
		{"https://example.com/r/golang/.rss", false, "", "", "", "", ""},
	}
	for _, tc := range cases {
		got, ok := ListingTarget(tc.in)
		if ok != tc.ok {
			t.Errorf("ListingTarget(%q) ok = %v, want %v", tc.in, ok, tc.ok)
			continue
		}
		if !ok {
			continue
		}
		if got.Kind != tc.kind || got.Name != tc.name || got.URL != tc.fetch || got.DisplayName() != tc.title || got.HomeURL() != tc.home {
			t.Errorf("ListingTarget(%q) = %+v", tc.in, got)
		}
	}
}

func TestTargetToken(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://www.reddit.com/r/cats.rss", "r/cats"},
		{"https://www.reddit.com/r/cats/.rss", "r/cats"},
		{"https://old.reddit.com/r/GoLang.rss", "r/golang"},
		{"https://www.reddit.com/user/sam/submitted.rss", "u/sam"},
		{"https://www.reddit.com/user/Sam.rss", "u/sam"},
		{"https://old.reddit.com/user/sam/submitted/?sort=new", "u/sam"},
		{"https://old.reddit.com/search?q=x", ""},
		{"https://www.reddit.com/r/cats/comments/1abc/", ""},
		{"https://example.com/r/cats.rss", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := TargetToken(c.in); got != c.want {
			t.Errorf("TargetToken(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCanonicalizeFeedURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://www.reddit.com/r/golang/.rss", "https://old.reddit.com/r/golang/new/"},
		{"https://www.reddit.com/r/golang.rss", "https://old.reddit.com/r/golang/new/"},
		{"https://m.reddit.com/r/golang/top/.rss", "https://old.reddit.com/r/golang/new/"},
		{"https://www.reddit.com/user/foo/submitted.rss", "https://old.reddit.com/user/foo/submitted/?sort=new"},
		{"https://old.reddit.com/u/foo.rss", "https://old.reddit.com/user/foo/submitted/?sort=new"},
		{"https://old.reddit.com/search?q=x", "https://old.reddit.com/search?q=x&sort=new&t=all"},
		{"https://example.com/feed.xml", "https://example.com/feed.xml"},
		{"not a url", "not a url"},
	}
	for _, c := range cases {
		if got := CanonicalizeFeedURL(c.in); got != c.want {
			t.Errorf("CanonicalizeFeedURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPermalink(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/r/cats/comments/abc/x/", "https://www.reddit.com/r/cats/comments/abc/x/"},
		{"https://old.reddit.com/r/cats/comments/abc/x/?utm=1#y", "https://www.reddit.com/r/cats/comments/abc/x/"},
		{"https://example.com/r/cats/comments/abc/", ""},
		{"/r/cats/", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := Permalink(c.in); got != c.want {
			t.Errorf("Permalink(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
