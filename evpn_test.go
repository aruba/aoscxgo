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

type evpnRequest struct {
	method string
	path   string
	body   map[string]interface{}
}

func evpnTestClient(t *testing.T, handler func(w http.ResponseWriter, r *http.Request), requests *[]evpnRequest) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		req := evpnRequest{method: r.Method, path: r.URL.EscapedPath()}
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

func TestEvpnUpdatePatchesSettings(t *testing.T) {
	var requests []evpnRequest
	c := evpnTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}, &requests)

	count, mac := 6, true
	e := Evpn{MacMoveCount: &count, RedistributeLocalMac: &mac}
	if err := e.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	if requests[1].method != http.MethodPatch || requests[1].path != "/rest/v10.09/system/evpn" || requests[1].body["mac_move_count"] != float64(6) {
		t.Errorf("unexpected request: %+v", requests[1])
	}
	if redistribute := requests[1].body["redistribute"].(map[string]interface{}); len(redistribute) != 1 || redistribute["local-mac"] != true {
		t.Errorf("only the given redistribution must be sent: %v", redistribute)
	}
}

func TestEvpnUpdateCreatesMissingConfiguration(t *testing.T) {
	var requests []evpnRequest
	c := evpnTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.WriteHeader(http.StatusNotFound)
		case http.MethodPost:
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}, &requests)

	enabled := true
	e := Evpn{ArpSuppression: &enabled}
	if err := e.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(requests) != 3 || requests[1].method != http.MethodPost || requests[1].path != "/rest/v10.09/system/evpn" || len(requests[1].body) != 0 || requests[2].method != http.MethodPatch {
		t.Errorf("the missing configuration must be created before the PATCH: %+v", requests)
	}
}

func TestEvpnVlanCreateReplacesListsWithPut(t *testing.T) {
	var requests []evpnRequest
	c := evpnTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			w.Write([]byte(`{"vlan":"999","rd":null,"import_route_targets":["65001:1"],"redistribute":{"host-route":false,"type-5":false}}`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}, &requests)

	rd, host, mode := "65001:999", true, "global"
	v := EvpnVlan{Vlan: 999, Rd: &rd, ImportRouteTargets: []string{"65001:7"}, RedistributeHost: &host, ArpSuppression: &mode}
	if err := v.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}
	if requests[1].body["vlan"] != "/rest/v10.09/system/vlans/999" {
		t.Errorf("unexpected create body: %v", requests[1].body)
	}
	put := requests[3]
	if put.method != http.MethodPut || put.path != "/rest/v10.09/system/evpn/evpn_vlans/999" {
		t.Fatalf("unexpected request: %+v", put)
	}
	if _, ok := put.body["vlan"]; ok {
		t.Errorf("the key must not be sent: %v", put.body)
	}
	if targets := put.body["import_route_targets"].([]interface{}); len(targets) != 1 || targets[0] != "65001:7" {
		t.Errorf("route targets must be replaced: %v", put.body)
	}
	if redistribute := put.body["redistribute"].(map[string]interface{}); redistribute["host-route"] != true || redistribute["type-5"] != false {
		t.Errorf("redistribution must be merged: %v", redistribute)
	}
	if value, ok := put.body["arp_suppression_config"]; !ok || value != nil {
		t.Errorf("global must remove the override: %v", put.body)
	}
}

func TestEvpnVlanWithoutListsUsesPatch(t *testing.T) {
	var requests []evpnRequest
	c := evpnTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}, &requests)

	mode := "enable"
	v := EvpnVlan{Vlan: 10, NdSuppression: &mode}
	if err := v.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	if requests[0].method != http.MethodPatch || requests[0].body["nd_suppression_config"] != "enable" {
		t.Errorf("unexpected request: %+v", requests[0])
	}

	bad := "maybe"
	v = EvpnVlan{Vlan: 10, NdSuppression: &bad}
	if err := v.Update(c); err == nil {
		t.Error("an invalid suppression mode must be rejected")
	}
}

func TestEvpnVlanAwareBundleGetAndTags(t *testing.T) {
	var requests []evpnRequest
	c := evpnTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Write([]byte(`{"bundle_name":"B","rd":"65001:5","disable":false,"import_route_targets":[],"export_route_targets":["auto"],"redistribute":{"host-route":true,"type-5":false},"vlan_ethernet_tags":{"/rest/v10.09/system/vlans/998":6}}`))
		case http.MethodPost:
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}, &requests)

	b := EvpnVlanAwareBundle{BundleName: "B"}
	if err := b.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if b.VlanEthernetTags[998] != 6 || *b.Rd != "65001:5" || !*b.RedistributeHost {
		t.Errorf("unexpected bundle: %+v", b)
	}

	requests = nil
	b = EvpnVlanAwareBundle{BundleName: "B", VlanEthernetTags: map[int]int{999: 5}}
	if err := b.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	put := requests[1]
	if put.method != http.MethodPut {
		t.Fatalf("tags must be replaced with PUT: %+v", requests)
	}
	if _, ok := put.body["bundle_name"]; ok {
		t.Errorf("the key must not be sent: %v", put.body)
	}
	if tags := put.body["vlan_ethernet_tags"].(map[string]interface{}); len(tags) != 1 || tags["/rest/v10.09/system/vlans/999"] != float64(5) {
		t.Errorf("unexpected tags: %v", tags)
	}
}
