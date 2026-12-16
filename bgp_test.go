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

type bgpRequest struct {
	method string
	path   string
	body   map[string]interface{}
}

func bgpTestClient(t *testing.T, handler func(w http.ResponseWriter, r *http.Request), requests *[]bgpRequest) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		req := bgpRequest{method: r.Method, path: r.URL.EscapedPath()}
		json.Unmarshal(raw, &req.body)
		*requests = append(*requests, req)
		handler(w, r)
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

func TestBgpRouterUpdatePutsConfigurationWithoutLinks(t *testing.T) {
	var requests []bgpRequest
	c := bgpTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write([]byte(`{"asn":65001,"vrf":"/rest/v10.09/system/vrfs/red","router_id":"1.1.1.1",` +
				`"timers":{"keepalive":60,"holdtime":180,"connect-retry":120},` +
				`"networks":{"ipv4-unicast":["10.0.0.0/24"]},"maximum_paths":4}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	}, &requests)

	keepalive := 30
	b := BgpRouter{
		Vrf: "red", Asn: 65001, KeepaliveTimer: &keepalive,
		Networks: map[string][]string{"ipv4-unicast": {"10.1.0.0/24"}},
	}
	if err := b.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}

	put := requests[len(requests)-1]
	if put.method != http.MethodPut || put.path != "/rest/v10.09/system/vrfs/red/bgp_routers/65001" {
		t.Fatalf("unexpected request: %+v", put)
	}
	if _, ok := put.body["vrf"]; ok {
		t.Error("link to the VRF must be removed")
	}
	if _, ok := put.body["asn"]; ok {
		t.Error("asn must not be modified")
	}
	timers := put.body["timers"].(map[string]interface{})
	if timers["keepalive"] != float64(30) || timers["holdtime"] != float64(180) {
		t.Errorf("only the keepalive must change: %v", timers)
	}
	if networks := put.body["networks"].(map[string]interface{})["ipv4-unicast"].([]interface{}); len(networks) != 1 || networks[0] != "10.1.0.0/24" {
		t.Errorf("networks must be replaced: %v", networks)
	}
	if put.body["maximum_paths"] != float64(4) {
		t.Errorf("unset values must be kept: %v", put.body["maximum_paths"])
	}
}

func TestBgpRouterGetReadsSettings(t *testing.T) {
	var requests []bgpRequest
	c := bgpTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"router_id":"2.2.2.2","maximum_paths":8,"log_neighbor_changes":true,` +
			`"timers":{"keepalive":10,"holdtime":30,"connect-retry":5},` +
			`"redistribute":{"ipv4-unicast":["connected"],"ipv6-unicast":[]}}`))
	}, &requests)

	b := BgpRouter{Asn: 65001}
	if err := b.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if !b.GetStatus() || b.RouterID != "2.2.2.2" || *b.MaximumPaths != 8 || !*b.LogNeighborChanges || *b.HoldtimeTimer != 30 {
		t.Errorf("unexpected router: %+v", b)
	}
	if len(b.Redistribute) != 1 || b.Redistribute["ipv4-unicast"][0] != "connected" {
		t.Errorf("empty families must be dropped: %v", b.Redistribute)
	}
	if requests[0].path != "/rest/v10.09/system/vrfs/default/bgp_routers/65001" {
		t.Errorf("unexpected path: %s", requests[0].path)
	}
}

func TestBgpRouterCreateDeletesRouterWhenUpdateFails(t *testing.T) {
	var requests []bgpRequest
	c := bgpTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}, &requests)

	b := BgpRouter{Asn: 65001, RouterID: "1.1.1.1"}
	if err := b.Create(c); err == nil {
		t.Fatal("expected an error")
	}
	if last := requests[len(requests)-1]; last.method != http.MethodDelete || b.GetStatus() {
		t.Errorf("router must be removed: %+v", requests)
	}
}

func TestBgpNeighborCreateThenPatchesSettings(t *testing.T) {
	var requests []bgpRequest
	c := bgpTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}, &requests)

	description, source, hops := "spine", "loopback0", 3
	n := BgpNeighbor{
		Asn: 65001, Address: "fe80::1", RemoteAs: 65100, Description: &description,
		UpdateSource: &source, EbgpMultihop: &hops, Activate: map[string]bool{"ipv4-unicast": true},
	}
	if err := n.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}

	if requests[0].path != "/rest/v10.09/system/vrfs/default/bgp_routers/65001/bgp_neighbors" ||
		requests[0].body["remote_as"] != float64(65100) {
		t.Errorf("unexpected create request: %+v", requests[0])
	}
	patch := requests[1]
	if patch.method != http.MethodPatch || patch.path != "/rest/v10.09/system/vrfs/default/bgp_routers/65001/bgp_neighbors/fe80::1" {
		t.Fatalf("unexpected patch request: %+v", patch)
	}
	if patch.body["local_interface"] != "/rest/v10.09/system/interfaces/loopback0" || patch.body["ebgp_hop_count"] != float64(3) {
		t.Errorf("unexpected settings: %v", patch.body)
	}
}

func TestBgpNeighborSendsAddressFamilySettings(t *testing.T) {
	var requests []bgpRequest
	c := bgpTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}, &requests)

	n := BgpNeighbor{
		Asn: 65001, Address: "10.0.0.1",
		SendCommunity:        map[string]string{"l2vpn-evpn": "both"},
		RouteReflectorClient: map[string]bool{"l2vpn-evpn": true, "ipv4-unicast": false},
	}
	if err := n.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	communities := requests[0].body["send_community"].(map[string]interface{})
	clients := requests[0].body["route_reflector_client"].(map[string]interface{})
	if communities["l2vpn-evpn"] != "both" || clients["l2vpn-evpn"] != true || clients["ipv4-unicast"] != false {
		t.Errorf("unexpected address family settings: %v", requests[0].body)
	}

	n.SendCommunity = map[string]string{"l2vpn-evpn": "all"}
	if err := n.Update(c); err == nil {
		t.Error("an invalid community must be rejected")
	}
}

func TestBgpNeighborRejectsInvalidMultihop(t *testing.T) {
	hops := 300
	n := BgpNeighbor{Asn: 65001, Address: "10.0.0.1", RemoteAs: 65100, EbgpMultihop: &hops}
	if err := n.Update(nil); err == nil {
		t.Fatal("expected a validation error")
	}
}
