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

func activeGatewayTestClient(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, body map[string]interface{})) *Client {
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

func TestSetActiveGatewayReplacesTheConfiguration(t *testing.T) {
	var put map[string]interface{}
	c := activeGatewayTestClient(t, func(w http.ResponseWriter, r *http.Request, body map[string]interface{}) {
		if r.URL.Path != "/rest/v10.09/system/interfaces/vlan190" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		switch r.Method {
		case http.MethodGet:
			w.Write([]byte(`{"description":"svi","vsx_virtual_ip4":["10.0.0.1"],"vsx_virtual_gw_mac_v4":"12:01:00:00:01:00"}`))
		case http.MethodPut:
			put = body
			w.WriteHeader(http.StatusOK)
		}
	})

	v := VlanInterface{Vlan: Vlan{VlanId: 190}}
	if err := v.SetActiveGateway(c, "10.0.0.254", "AA:BB:CC:00:00:01"); err != nil {
		t.Fatalf("set: %v", err)
	}
	ips := put["vsx_virtual_ip4"].([]interface{})
	if len(ips) != 1 || ips[0] != "10.0.0.254" || put["vsx_virtual_gw_mac_v4"] != "aa:bb:cc:00:00:01" || put["description"] != "svi" {
		t.Errorf("the gateway must replace the previous one and keep the other settings, got %v", put)
	}

	if err := v.SetActiveGateway(c, "", ""); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(put["vsx_virtual_ip4"].([]interface{})) != 0 || put["vsx_virtual_gw_mac_v4"] != nil {
		t.Errorf("the gateway must be removed, got %v", put)
	}
}

func TestSetActiveGatewayValidation(t *testing.T) {
	c := activeGatewayTestClient(t, func(w http.ResponseWriter, r *http.Request, body map[string]interface{}) {
		t.Errorf("no request is expected, got %s", r.Method)
	})
	v := VlanInterface{Vlan: Vlan{VlanId: 10}}
	for name, args := range map[string][2]string{
		"ip without mac": {"10.0.0.1", ""},
		"mac without ip": {"", "aa:bb:cc:00:00:01"},
		"prefix":         {"10.0.0.1/24", "aa:bb:cc:00:00:01"},
		"ipv6":           {"2001:db8::1", "aa:bb:cc:00:00:01"},
		"mac format":     {"10.0.0.1", "aabb.cc00.0001"},
	} {
		if err := v.SetActiveGateway(c, args[0], args[1]); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestGetActiveGateway(t *testing.T) {
	c := activeGatewayTestClient(t, func(w http.ResponseWriter, r *http.Request, body map[string]interface{}) {
		w.Write([]byte(`{"vsx_virtual_ip4":["10.0.0.254"],"vsx_virtual_gw_mac_v4":"aa:bb:cc:00:00:01"}`))
	})
	v := VlanInterface{Vlan: Vlan{VlanId: 190}}
	ip, mac, err := v.GetActiveGateway(c)
	if err != nil || ip != "10.0.0.254" || mac != "aa:bb:cc:00:00:01" {
		t.Errorf("unexpected gateway %q %q %v", ip, mac, err)
	}
}
