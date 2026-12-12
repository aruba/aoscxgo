package aoscxgo

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	// Connection properties.
	Hostname string `json:"hostname"`
	Username string `json:"username"`
	Password string `json:"password"`
	// Version is the REST API version, for example "v10.13". Connect sets
	// it to "v10.09" when it is empty.
	Version string `json:"version"`
	// Generated after Connect
	Cookie *http.Cookie `json:"cookie"`
	Csrf   string       `json:"Csrf"`
	// HTTP transport options.  Note that the VerifyCertificate setting is
	// only used if you do not specify a HTTP transport yourself.
	VerifyCertificate bool            `json:"verify_certificate"`
	Transport         *http.Transport `json:"-"`
}

// Connect creates connection to given Client object.
func Connect(c *Client) (*Client, error) {
	var err error

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: !c.VerifyCertificate},
	}

	if c.Version == "" {
		c.Version = "v10.09"
	}

	if c.Transport == nil {
		c.Transport = tr
	}

	cookie, csrf, err := loginWithRetry(c.Transport, c.Hostname, c.Version, c.Username, c.Password)

	if err != nil {
		return nil, err
	}
	c.Cookie = cookie
	c.Csrf = csrf
	return c, err
}

// Logout calls the logout endpoint to clear the session.
func (c *Client) Logout() error {
	if c == nil {
		return errors.New("nil value to Logout")
	}
	if c.Cookie == nil {
		return errors.New("no active session to Logout")
	}
	url := fmt.Sprintf("https://%s/rest/%s/logout", c.Hostname, c.Version)
	if err := logout(c.Transport, c.Cookie, c.Csrf, url); err != nil {
		return err
	}
	c.Cookie = nil
	c.Csrf = ""
	return nil
}

// loginRetryDelay is the wait before the first login retry, doubled for each
// further retry.
var loginRetryDelay = 2 * time.Second

const loginRetries = 3

// errLoginRejected marks a login refused with 401. The switch can refuse a
// valid login transiently, for instance when it is busy with other sessions,
// so it is retried a few times before it is reported.
var errLoginRejected = errors.New("login rejected")

func loginWithRetry(http_transport *http.Transport, ip string, rest_version string, username string, password string) (*http.Cookie, string, error) {
	delay := loginRetryDelay
	for attempt := 0; ; attempt++ {
		cookie, csrf, err := login(http_transport, ip, rest_version, username, password)
		if err == nil || !errors.Is(err, errLoginRejected) || attempt >= loginRetries {
			return cookie, csrf, err
		}
		time.Sleep(delay)
		delay *= 2
	}
}

// login performs POST to create a cookie for authentication to the given IP with the provided credentials.
// Credentials are sent in the request body so they never appear in the URL.
func login(http_transport *http.Transport, ip string, rest_version string, username string, password string) (*http.Cookie, string, error) {
	loginURL := fmt.Sprintf("https://%s/rest/%s/login", ip, rest_version)
	form := url.Values{"username": {username}, "password": {password}}
	req, err := http.NewRequest("POST", loginURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("accept", "*/*")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("x-use-csrf-token", "true")
	req.Close = false

	res, err := http_transport.RoundTrip(req)
	if err != nil {
		return nil, "", fmt.Errorf("unable to connect to switch %s: %w", ip, err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		err := responseError("login to switch "+ip, res)
		if res.StatusCode == http.StatusUnauthorized {
			err = fmt.Errorf("%w: %s", errLoginRejected, err)
		}
		return nil, "", err
	}

	cookies := res.Cookies()
	if len(cookies) == 0 {
		return nil, "", fmt.Errorf("login to switch %s succeeded but no session cookie was returned", ip)
	}

	return cookies[0], res.Header.Get("X-Csrf-Token"), nil
}

// logout performs POST to logout using a cookie from the given URL.
func logout(http_transport *http.Transport, cookie *http.Cookie, csrf string, url string) error {
	req, err := http.NewRequest("POST", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("accept", "*/*")
	req.Header.Set("x-csrf-token", csrf)
	req.Close = false

	req.AddCookie(cookie)
	res, err := http_transport.RoundTrip(req)
	if err != nil {
		return fmt.Errorf("unable to log out of switch: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return responseError("log out of switch", res)
	}

	return nil
}

// responseError builds an error from a failed response, including the switch message when present.
func responseError(action string, res *http.Response) error {
	msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
	if text := strings.TrimSpace(string(msg)); text != "" {
		return fmt.Errorf("failed to %s: %s: %s", action, res.Status, text)
	}
	return fmt.Errorf("failed to %s: %s", action, res.Status)
}
