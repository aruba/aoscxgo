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

type recordedRequest struct {
	method string
	path   string
	body   map[string]interface{}
}

func staticRouteTestClient(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, req recordedRequest), requests *[]recordedRequest) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		req := recordedRequest{method: r.Method, path: r.URL.EscapedPath()}
		json.Unmarshal(raw, &req.body)
		*requests = append(*requests, req)
		handler(w, r, req)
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

func TestStaticRouteCreatePostsRouteAndNexthop(t *testing.T) {
	var requests []recordedRequest
	c := staticRouteTestClient(t, func(w http.ResponseWriter, r *http.Request, req recordedRequest) {
		w.WriteHeader(http.StatusCreated)
	}, &requests)

	s := StaticRoute{Prefix: "10.1.0.0/24", NextHopIP: "10.2.0.1", NextHopInterface: "1/1/2"}
	if err := s.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}

	if len(requests) != 2 {
		t.Fatalf("expected 2 requests, got %v", requests)
	}
	if requests[0].path != "/rest/v10.09/system/vrfs/default/static_routes" || requests[0].body["prefix"] != "10.1.0.0/24" ||
		requests[0].body["vrf"] != "/rest/v10.09/system/vrfs/default" {
		t.Errorf("unexpected route request: %+v", requests[0])
	}
	nexthop := requests[1]
	if nexthop.path != "/rest/v10.09/system/vrfs/default/static_routes/10.1.0.0%2F24/static_nexthops" {
		t.Errorf("unexpected next hop path: %s", nexthop.path)
	}
	// The switch refuses an ID sent as a string.
	if nexthop.body["id"] != float64(0) || nexthop.body["type"] != "forward" || nexthop.body["distance"] != float64(1) ||
		nexthop.body["ip_address"] != "10.2.0.1" || nexthop.body["port"] != "/rest/v10.09/system/interfaces/1%2F1%2F2" {
		t.Errorf("unexpected next hop: %v", nexthop.body)
	}
}

func TestStaticRouteCreateRetriesBlackholeAsNullroute(t *testing.T) {
	var requests []recordedRequest
	c := staticRouteTestClient(t, func(w http.ResponseWriter, r *http.Request, req recordedRequest) {
		if req.body["type"] == "blackhole" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}, &requests)

	s := StaticRoute{Vrf: "red", Prefix: "10.1.0.0/24", Type: "blackhole", Distance: 5}
	if err := s.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}
	last := requests[len(requests)-1]
	if last.body["type"] != "nullroute" || last.body["distance"] != float64(5) {
		t.Errorf("unexpected last request: %+v", last)
	}
}

func TestStaticRouteCreateRemovesRouteWhenNexthopFails(t *testing.T) {
	var requests []recordedRequest
	c := staticRouteTestClient(t, func(w http.ResponseWriter, r *http.Request, req recordedRequest) {
		switch {
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(r.URL.Path, "static_nexthops"):
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusCreated)
		}
	}, &requests)

	s := StaticRoute{Prefix: "10.1.0.0/24", NextHopIP: "10.2.0.1"}
	if err := s.Create(c); err == nil {
		t.Fatal("a failing next hop must be an error")
	}
	if last := requests[len(requests)-1]; last.method != http.MethodDelete || s.GetStatus() {
		t.Errorf("the route must be removed, got %+v", last)
	}
}

func TestStaticRouteValidation(t *testing.T) {
	for name, s := range map[string]StaticRoute{
		"prefix":       {NextHopIP: "10.2.0.1"},
		"type":         {Prefix: "10.1.0.0/24", Type: "drop"},
		"distance":     {Prefix: "10.1.0.0/24", Type: "reject", Distance: 300},
		"no next hop":  {Prefix: "10.1.0.0/24"},
		"forward only": {Prefix: "10.1.0.0/24", Type: "forward"},
	} {
		if err := s.Create(&Client{}); err == nil {
			t.Errorf("%s: an invalid static route must be rejected", name)
		}
	}
}

func TestStaticRouteUpdateReplacesNexthop(t *testing.T) {
	var requests []recordedRequest
	c := staticRouteTestClient(t, func(w http.ResponseWriter, r *http.Request, req recordedRequest) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}, &requests)

	s := StaticRoute{Prefix: "10.1.0.0/24", NextHopIP: "10.2.0.9", Distance: 3}
	if err := s.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(requests) != 2 || requests[0].method != http.MethodDelete ||
		!strings.HasSuffix(requests[0].path, "/static_routes/10.1.0.0%2F24/static_nexthops/0") ||
		requests[1].method != http.MethodPost || requests[1].body["ip_address"] != "10.2.0.9" {
		t.Errorf("the next hop must be deleted and created again, got %+v", requests)
	}
}

func TestStaticRouteGetReadsNexthop(t *testing.T) {
	var requests []recordedRequest
	c := staticRouteTestClient(t, func(w http.ResponseWriter, r *http.Request, req recordedRequest) {
		if strings.HasSuffix(r.URL.Path, "/0") {
			w.Write([]byte(`{"id": 0, "type": "nullroute", "distance": 7, "ip_address": null, "port": {"1/1/3": "x"}}`))
			return
		}
		w.Write([]byte(`{"prefix": "10.1.0.0/24"}`))
	}, &requests)

	s := StaticRoute{Prefix: "10.1.0.0/24"}
	if err := s.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if s.Type != "blackhole" || s.Distance != 7 || s.NextHopIP != "" || s.NextHopInterface != "1/1/3" || !s.GetStatus() {
		t.Errorf("unexpected values: %+v", s)
	}
}

func TestStaticRouteGetWithoutNexthop(t *testing.T) {
	var requests []recordedRequest
	c := staticRouteTestClient(t, func(w http.ResponseWriter, r *http.Request, req recordedRequest) {
		if strings.HasSuffix(r.URL.Path, "/0") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(`{"prefix": "10.1.0.0/24"}`))
	}, &requests)

	s := StaticRoute{Prefix: "10.1.0.0/24", Type: "reject"}
	if err := s.Get(c); err != nil || !s.GetStatus() || s.Type != "" {
		t.Errorf("a route without next hop must be read with empty values, got %v %+v", err, s)
	}
}

func TestStaticRouteGetMissingRoute(t *testing.T) {
	var requests []recordedRequest
	c := staticRouteTestClient(t, func(w http.ResponseWriter, r *http.Request, req recordedRequest) {
		w.WriteHeader(http.StatusNotFound)
	}, &requests)

	s := StaticRoute{Prefix: "10.1.0.0/24"}
	if err := s.Get(c); err == nil || s.GetStatus() {
		t.Error("a missing route must be an error")
	}
}
