package oldreddit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestLogin(t *testing.T) {
	var gotForm url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotForm = r.PostForm
		http.SetCookie(w, &http.Cookie{Name: "reddit_session", Value: "sess123"})
		http.SetCookie(w, &http.Cookie{Name: "loid", Value: "abc"})
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"json":{"errors":[],"data":{}}}`))
	}))
	defer srv.Close()

	old := loginURL
	loginURL = srv.URL
	t.Cleanup(func() { loginURL = old })

	c := New(Config{})
	cookie, err := c.login(context.Background(), Auth{Username: "user", Password: "pass"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if !strings.Contains(cookie, "reddit_session=sess123") {
		t.Fatalf("cookie = %q", cookie)
	}
	if gotForm.Get("user") != "user" || gotForm.Get("passwd") != "pass" {
		t.Fatalf("login form = %v", gotForm)
	}
}

func TestLoginWithoutCookieFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"json":{"errors":[["WRONG_PASSWORD",{}]]}}`))
	}))
	defer srv.Close()
	old := loginURL
	loginURL = srv.URL
	t.Cleanup(func() { loginURL = old })

	c := New(Config{})
	if _, err := c.login(context.Background(), Auth{Username: "u", Password: "p"}); err == nil {
		t.Fatal("expected login to fail without a session cookie")
	}
}

func TestCookieCachesLogin(t *testing.T) {
	logins := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		logins++
		http.SetCookie(w, &http.Cookie{Name: "reddit_session", Value: "sess123"})
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	old := loginURL
	loginURL = srv.URL
	t.Cleanup(func() { loginURL = old })

	c := New(Config{})
	c.SetAuth(Auth{Username: "user", Password: "pass"})
	first, err := c.cookie(context.Background())
	if err != nil {
		t.Fatalf("cookie: %v", err)
	}
	second, err := c.cookie(context.Background())
	if err != nil {
		t.Fatalf("cookie: %v", err)
	}
	if first != second {
		t.Fatalf("cached cookie changed: %q -> %q", first, second)
	}
	if logins != 1 {
		t.Fatalf("logins = %d, want 1", logins)
	}
}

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
