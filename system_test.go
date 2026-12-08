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

func systemTestClient(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, body map[string]interface{})) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]interface{}
		json.Unmarshal(raw, &body)
		handler(w, r, body)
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

func TestSystemVirtualMac(t *testing.T) {
	var sent []map[string]interface{}
	c := systemTestClient(t, func(w http.ResponseWriter, r *http.Request, body map[string]interface{}) {
		if r.Method == http.MethodPatch {
			sent = append(sent, body)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Write([]byte(`{"virtual_mac":"02:00:00:00:00:04"}`))
	})

	mac := "02:00:00:00:00:AA"
	if err := (&System{VirtualMac: &mac}).Update(c); err != nil {
		t.Fatalf("set: %v", err)
	}
	none := ""
	if err := (&System{VirtualMac: &none}).Update(c); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if err := (&System{}).Update(c); err != nil {
		t.Fatalf("empty: %v", err)
	}
	if len(sent) != 2 || sent[0]["virtual_mac"] != "02:00:00:00:00:aa" {
		t.Fatalf("the MAC must be sent in lower case and an empty update must send nothing, got %v", sent)
	}
	if value, present := sent[1]["virtual_mac"]; !present || value != nil {
		t.Errorf("an empty MAC must send null, got %v", sent[1])
	}

	s := System{}
	if err := s.Get(c); err != nil || *s.VirtualMac != "02:00:00:00:00:04" {
		t.Errorf("unexpected system %v %v", s.VirtualMac, err)
	}
}

func TestSystemValidation(t *testing.T) {
	c := systemTestClient(t, func(w http.ResponseWriter, r *http.Request, body map[string]interface{}) {
		t.Errorf("no request is expected")
	})
	for _, mac := range []string{"02-00-00-00-00-01", "0200.0000.0001", "zz", "02:00:00:00:00"} {
		if err := (&System{VirtualMac: &mac}).Update(c); err == nil {
			t.Errorf("%q: expected an error", mac)
		}
	}
}

func TestSystemHostname(t *testing.T) {
	var sent []map[string]interface{}
	var query string
	c := systemTestClient(t, func(w http.ResponseWriter, r *http.Request, body map[string]interface{}) {
		if r.Method == http.MethodPatch {
			sent = append(sent, body)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		query = r.URL.RawQuery
		w.Write([]byte(`{"virtual_mac":null,"hostname":"core-1"}`))
	})

	name := "core-1"
	if err := (&System{Hostname: &name}).Update(c); err != nil {
		t.Fatalf("set: %v", err)
	}
	none := ""
	if err := (&System{Hostname: &none}).Update(c); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(sent) != 2 || sent[0]["hostname"] != "core-1" || len(sent[0]) != 1 {
		t.Fatalf("only the hostname must be sent, got %v", sent)
	}
	if value, present := sent[1]["hostname"]; !present || value != nil {
		t.Errorf("an empty hostname must send null, got %v", sent[1])
	}

	s := System{}
	if err := s.Get(c); err != nil || *s.Hostname != "core-1" || *s.VirtualMac != "" {
		t.Errorf("unexpected system %v %v %v", s.Hostname, s.VirtualMac, err)
	}
	if !strings.Contains(query, "hostname") {
		t.Errorf("the hostname must be requested, got %q", query)
	}
}

func TestSystemHostnameRefused(t *testing.T) {
	c := systemTestClient(t, func(w http.ResponseWriter, r *http.Request, body map[string]interface{}) {
		w.WriteHeader(http.StatusBadRequest)
	})
	name := "-bad"
	err := (&System{Hostname: &name}).Update(c)
	if reqErr, ok := err.(*RequestError); !ok || reqErr.StatusCode != "400 Bad Request" {
		t.Errorf("expected the switch answer, got %v", err)
	}
}
