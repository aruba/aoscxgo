package aoscxgo

import (
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type loopbackRequest struct {
	method string
	path   string
	body   map[string]interface{}
}

func loopbackTestClient(t *testing.T, requests *[]loopbackRequest) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		req := loopbackRequest{method: r.Method, path: r.URL.EscapedPath()}
		json.Unmarshal(raw, &req.body)
		*requests = append(*requests, req)
		switch r.Method {
		case http.MethodGet:
			w.WriteHeader(http.StatusNotFound)
		case http.MethodPost:
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(srv.Close)
	return &Client{
		Hostname:  strings.TrimPrefix(srv.URL, "https://"),
		Version:   "v10.09",
		Cookie:    &http.Cookie{Name: "id", Value: "abc"},
		Csrf:      "csrf",
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
}

func TestL3InterfaceCreatesMissingLoopback(t *testing.T) {
	var requests []loopbackRequest
	c := loopbackTestClient(t, &requests)

	l3 := L3Interface{Interface: Interface{Name: "loopback0", AdminState: "up"}, Ipv4: []interface{}{"10.0.0.1/32"}}
	if err := l3.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}

	if len(requests) != 3 || requests[1].method != http.MethodPost || requests[1].body["type"] != "loopback" || requests[1].body["name"] != "loopback0" {
		t.Fatalf("the loopback must be created with its type: %+v", requests)
	}
	if _, present := requests[1].body["user_config"]; present {
		t.Errorf("a loopback has no user_config: %v", requests[1].body)
	}
	if requests[2].method != http.MethodPatch || requests[2].body["ip4_address"] != "10.0.0.1/32" {
		t.Errorf("the address must be patched: %+v", requests[2])
	}
}

func TestLoopbackIsDeleted(t *testing.T) {
	var requests []loopbackRequest
	c := loopbackTestClient(t, &requests)

	l3 := L3Interface{Interface: Interface{Name: "loopback1"}}
	if err := l3.Delete(c); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(requests) != 1 || requests[0].method != http.MethodDelete || requests[0].path != "/rest/v10.09/system/interfaces/loopback1" {
		t.Errorf("a loopback must be removed with DELETE: %+v", requests)
	}
}

func TestMissingPhysicalInterfaceIsNotCreated(t *testing.T) {
	var requests []loopbackRequest
	c := loopbackTestClient(t, &requests)

	l3 := L3Interface{Interface: Interface{Name: "1/1/9", AdminState: "up"}}
	if err := l3.Create(c); err == nil {
		t.Error("a missing physical interface must be an error")
	}
	for _, request := range requests {
		if request.method == http.MethodPost {
			t.Errorf("no interface must be created: %+v", requests)
		}
	}
}
