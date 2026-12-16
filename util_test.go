package aoscxgo

import (
	"bytes"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A switch that cannot be reached must produce a reportable response, never a
// crash or a process exit.
func TestRequestHelpersSurviveTransportErrors(t *testing.T) {
	srv := httptest.NewTLSServer(http.NewServeMux())
	url := srv.URL + "/rest/v10.09/system/vlans"
	srv.Close()

	c := &Client{
		Cookie:    &http.Cookie{Name: "id", Value: "abc"},
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
	body := func() *bytes.Buffer { return bytes.NewBufferString("{}") }

	responses := map[string]*http.Response{
		"delete": delete(c, url),
		"post":   post(c, url, body()),
		"put":    put(c, url, body()),
		"patch":  patch(c, url, body()),
	}
	res, data := get(c, url)
	responses["get"], _ = res, data
	responses["get_accept_text"], _ = get_accept_text(c, url)

	for name, res := range responses {
		if res == nil || !strings.HasPrefix(res.Status, "request failed:") {
			t.Errorf("%s: expected an error response, got %+v", name, res)
		}
	}
	if len(data) != 0 {
		t.Errorf("get: expected an empty body map, got %v", data)
	}
}
