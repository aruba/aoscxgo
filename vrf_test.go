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

func vrfTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	return &Client{
		Hostname:  strings.TrimPrefix(srv.URL, "https://"),
		Version:   "v10.09",
		Cookie:    &http.Cookie{Name: "id", Value: "abc"},
		Csrf:      "csrf",
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
}

func TestVrfCreateSendsRdOnlyWhenSet(t *testing.T) {
	var bodies []map[string]interface{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := map[string]interface{}{}
		json.Unmarshal(raw, &body)
		bodies = append(bodies, body)
		w.WriteHeader(http.StatusCreated)
	})

	for _, v := range []Vrf{{Name: "red", Rd: "65000:1"}, {Name: "blue"}} {
		if err := v.Create(c); err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	if bodies[0]["rd"] != "65000:1" || bodies[0]["name"] != "red" {
		t.Errorf("name and rd must be sent, got %v", bodies[0])
	}
	if _, present := bodies[1]["rd"]; present {
		t.Errorf("rd must not be sent when unset, got %v", bodies[1])
	}
}

func TestVrfCreateRequiresName(t *testing.T) {
	v := Vrf{}
	if err := v.Create(&Client{}); err == nil {
		t.Fatal("a VRF without name must be rejected")
	}
}

func TestVrfGetReadsNullRdAsEmpty(t *testing.T) {
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name": "red", "rd": null}`))
	})

	v := Vrf{Name: "red", Rd: "stale"}
	if err := v.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if v.Rd != "" || !v.GetStatus() {
		t.Fatalf("unexpected state: %+v", v)
	}
}
