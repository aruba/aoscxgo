package aoscxgo

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestPortAccessRoleUpdateMergesConfigurationInPut(t *testing.T) {
	var put map[string]interface{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Write([]byte(`{"name": "employee", "vlan_trunks": [1, 2], "mtu": 1500}`))
		case http.MethodPut:
			raw, _ := io.ReadAll(r.Body)
			json.Unmarshal(raw, &put)
			w.WriteHeader(http.StatusOK)
		}
	})

	role := PortAccessRole{Name: "employee", Settings: map[string]interface{}{
		"vlan_trunks": []int{3},
		"mtu":         nil,
		"in_policy":   "pol 1",
	}}
	if err := role.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}

	if _, found := put["name"]; found {
		t.Errorf("the key must not be sent, got %v", put)
	}
	if trunks := put["vlan_trunks"].([]interface{}); len(trunks) != 1 || trunks[0] != float64(3) {
		t.Errorf("the lists must be replaced, got %v", put["vlan_trunks"])
	}
	if value, found := put["mtu"]; !found || value != nil {
		t.Errorf("a nil setting must clear the attribute, got %v", put)
	}
	if put["in_policy"] != "/rest/v10.09/system/port_access_policies/pol%201" {
		t.Errorf("a reference must be sent as an URI, got %v", put["in_policy"])
	}
}

func TestPortAccessRoleRejectsInvalidSettings(t *testing.T) {
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("no request expected, got %s", r.Method)
	})
	for _, settings := range []map[string]interface{}{
		{"vlan_mode": "bogus"},
		{"unknown": "x"},
		{"mtu": "1500"},
	} {
		role := PortAccessRole{Name: "r", Settings: settings}
		if err := role.Update(c); err == nil {
			t.Errorf("settings %v must be rejected", settings)
		}
	}
}

func TestPortAccessRoleGetReadsSettings(t *testing.T) {
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name": "employee", "vlan_tag": 190, "vlan_trunks": [192, 191], "in_policy": {"pol": "/x"}, "description": null}`))
	})
	role := PortAccessRole{Name: "employee"}
	if err := role.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	trunks := role.Settings["vlan_trunks"].([]int)
	if role.Settings["vlan_tag"] != 190 || trunks[0] != 191 || role.Settings["in_policy"] != "pol" {
		t.Errorf("unexpected settings: %v", role.Settings)
	}
	if _, found := role.Settings["description"]; found {
		t.Errorf("an attribute that is not set must be absent, got %v", role.Settings)
	}
}
