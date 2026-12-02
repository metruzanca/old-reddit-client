package oldreddit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAccount(t *testing.T) {
	var gotCookie, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"kind":"t2","data":{"name":"ExampleUser"}}`))
	}))
	defer srv.Close()

	old := accountURL
	accountURL = srv.URL
	t.Cleanup(func() { accountURL = old })

	c := New(Config{})
	c.SetAuth(Auth{Session: "abc"})
	name, err := c.Account(context.Background())
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if name != "ExampleUser" {
		t.Fatalf("name = %q", name)
	}
	if gotCookie != "reddit_session=abc" {
		t.Errorf("Cookie = %q", gotCookie)
	}
	if gotUA != DefaultUserAgent {
		t.Errorf("User-Agent = %q", gotUA)
	}
}

func TestAccountError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer srv.Close()

	old := accountURL
	accountURL = srv.URL
	t.Cleanup(func() { accountURL = old })

	c := New(Config{})
	c.SetAuth(Auth{Session: "expired"})
	if _, err := c.Account(context.Background()); err == nil {
		t.Fatal("expected an error for a rejected session")
	}
}

func TestAccountNeedsSession(t *testing.T) {
	c := New(Config{})
	if _, err := c.Account(context.Background()); err == nil {
		t.Fatal("expected ErrNotConfigured")
	}
}
