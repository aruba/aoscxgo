package aoscxgo

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func fakeSwitch(t *testing.T, loginStatus int, loginBody string, onLogout func()) (*httptest.Server, *Client) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			t.Errorf("credentials must not be sent in the URL, got query %q", r.URL.RawQuery)
		}
		if err := r.ParseForm(); err != nil || r.PostForm.Get("username") != "admin" || r.PostForm.Get("password") != "p&ss$word" {
			t.Errorf("unexpected login form: %v (err=%v)", r.PostForm, err)
		}
		if loginStatus == http.StatusOK {
			http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
			w.Header().Set("X-Csrf-Token", "csrf-token")
		}
		w.WriteHeader(loginStatus)
		w.Write([]byte(loginBody))
	})
	mux.HandleFunc("/rest/v10.09/logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("id"); err != nil || c.Value != "abc" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		onLogout()
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return srv, &Client{
		Hostname:  strings.TrimPrefix(srv.URL, "https://"),
		Username:  "admin",
		Password:  "p&ss$word",
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
}

func TestConnectAndLogout(t *testing.T) {
	loggedOut := false
	_, c := fakeSwitch(t, http.StatusOK, "", func() { loggedOut = true })

	sw, err := Connect(c)
	if err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	if sw.Cookie == nil || sw.Csrf != "csrf-token" {
		t.Fatalf("session not stored: cookie=%v csrf=%q", sw.Cookie, sw.Csrf)
	}
	if err := sw.Logout(); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	if !loggedOut || sw.Cookie != nil {
		t.Fatalf("logout not performed: loggedOut=%v cookie=%v", loggedOut, sw.Cookie)
	}
	if err := sw.Logout(); err == nil {
		t.Fatal("second Logout should return an error")
	}
}

func TestConnectUsesTheRequestedRestVersion(t *testing.T) {
	var paths []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
	}))
	t.Cleanup(srv.Close)

	for _, version := range []string{"", "v10.10", "v10.13"} {
		c := &Client{
			Hostname:  strings.TrimPrefix(srv.URL, "https://"),
			Version:   version,
			Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		}
		if _, err := Connect(c); err != nil {
			t.Fatalf("Connect %q failed: %v", version, err)
		}
	}
	expected := []string{"/rest/v10.09/login", "/rest/v10.10/login", "/rest/v10.13/login"}
	if strings.Join(paths, " ") != strings.Join(expected, " ") {
		t.Fatalf("expected logins %v, got %v", expected, paths)
	}
}

func TestConnectReturnsErrorOnRejectedLogin(t *testing.T) {
	loginRetryDelay = time.Millisecond
	_, c := fakeSwitch(t, http.StatusUnauthorized, "Login failed: session limit reached.", func() {})

	sw, err := Connect(c)
	if err == nil || sw != nil {
		t.Fatalf("expected an error and a nil client, got client=%v err=%v", sw, err)
	}
	if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "session limit reached") {
		t.Fatalf("error should carry status and switch message: %v", err)
	}
}

func TestConnectReturnsErrorWhenSwitchUnreachable(t *testing.T) {
	srv, c := fakeSwitch(t, http.StatusOK, "", func() {})
	srv.Close()

	sw, err := Connect(c)
	if err == nil || sw != nil {
		t.Fatalf("expected an error and a nil client, got client=%v err=%v", sw, err)
	}
}

func TestConnectRetriesTransientLoginRejection(t *testing.T) {
	loginRetryDelay = time.Millisecond
	attempts := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts <= 2 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
		w.Header().Set("X-Csrf-Token", "csrf-token")
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)

	sw, err := Connect(&Client{
		Hostname:  strings.TrimPrefix(srv.URL, "https://"),
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	})
	if err != nil || sw.Csrf != "csrf-token" {
		t.Fatalf("Connect should succeed after the retries: client=%v err=%v", sw, err)
	}
	if attempts != 3 {
		t.Fatalf("expected 3 login attempts, got %d", attempts)
	}
}
