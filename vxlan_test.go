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

type vxlanRequest struct {
	method string
	path   string
	body   map[string]interface{}
}

func vxlanTestClient(t *testing.T, handler func(w http.ResponseWriter, r *http.Request), requests *[]vxlanRequest) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		req := vxlanRequest{method: r.Method, path: r.URL.EscapedPath()}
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

func TestVxlanInterfaceSettings(t *testing.T) {
	var requests []vxlanRequest
	c := vxlanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}, &requests)

	ip, port, up, bridging := "192.0.2.4", 4790, false, "static-evpn"
	v := VxlanInterface{Name: "vxlan1", SourceIP: &ip, DestUDPPort: &port, Enabled: &up, InterVxlanBridging: &bridging}
	if err := v.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	body := requests[0].body
	options := body["options"].(map[string]interface{})
	if options["local_ip"] != "192.0.2.4" || options["vxlan_dest_udp_port"] != "4790" {
		t.Errorf("the port must be sent as a string: %v", options)
	}
	if body["admin"] != "down" || body["inter_vxlan_bridging_mode"] != "static-evpn" {
		t.Errorf("unexpected body: %v", body)
	}

	empty := ""
	v = VxlanInterface{Name: "vxlan1", SourceIP: &empty}
	if err := v.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	if value, ok := requests[1].body["options"].(map[string]interface{})["local_ip"]; !ok || value != nil {
		t.Errorf("an empty source must be removed: %v", requests[1].body)
	}

	nothing := VxlanInterface{Name: "vxlan1"}
	if err := nothing.Update(c); err != nil || len(requests) != 2 {
		t.Errorf("an empty update must not send a request: %v %d", err, len(requests))
	}
}

func TestVniLayer2AndLayer3(t *testing.T) {
	var requests []vxlanRequest
	c := vxlanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}, &requests)

	routing := true
	l2 := Vni{VniID: 10100, Interface: "vxlan1", Vlan: 100, Routing: &routing}
	if err := l2.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}
	if requests[0].body["vlan"] != "/rest/v10.09/system/vlans/100" || requests[0].body["type"] != "vxlan_vni" {
		t.Errorf("unexpected L2 body: %v", requests[0].body)
	}
	if _, ok := requests[0].body["vrf"]; ok {
		t.Errorf("an L2 VNI must not have a VRF: %v", requests[0].body)
	}
	if requests[1].method != http.MethodPatch || requests[1].path != "/rest/v10.09/system/virtual_network_ids/vxlan_vni,10100" {
		t.Errorf("unexpected patch: %+v", requests[1])
	}

	l3 := Vni{VniID: 12000, Interface: "vxlan1", Vrf: "red"}
	if err := l3.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}
	if requests[2].body["vrf"] != "/rest/v10.09/system/vrfs/red" {
		t.Errorf("unexpected L3 body: %v", requests[2].body)
	}

	both := Vni{VniID: 1, Interface: "vxlan1", Vlan: 1, Vrf: "red"}
	if err := both.Create(c); err == nil {
		t.Error("a VNI with a VLAN and a VRF must be rejected")
	}
}

func TestVtepPeerCreateAndGet(t *testing.T) {
	var requests []vxlanRequest
	c := vxlanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			w.Write([]byte(`{"destination":"192.0.2.9","origin":"static","network_id":{"vxlan_vni,20":"x","vxlan_vni,10":"y"}}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}, &requests)

	p := VtepPeer{Interface: "vxlan1", Destination: "192.0.2.9", VniIDs: []int{10, 20}}
	if err := p.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}
	body := requests[0].body
	if body["origin"] != "static" || body["vrf"] != "/rest/v10.09/system/vrfs/default" {
		t.Errorf("unexpected body: %v", body)
	}
	if ids := body["network_id"].(map[string]interface{}); len(ids) != 2 {
		t.Errorf("unexpected network ids: %v", ids)
	}

	read := VtepPeer{Interface: "vxlan1", Destination: "192.0.2.9"}
	if err := read.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(read.VniIDs) != 2 || read.VniIDs[0] != 10 || read.VniIDs[1] != 20 {
		t.Errorf("unexpected VNIs: %v", read.VniIDs)
	}
	if requests[1].path != "/rest/v10.09/system/interfaces/vxlan1/tunnel_endpoints/default,static,192.0.2.9" {
		t.Errorf("unexpected path: %s", requests[1].path)
	}
}
