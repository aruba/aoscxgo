package aoscxgo

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestLagCreateSendsConfiguration(t *testing.T) {
	var body map[string]interface{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &body)
		w.WriteHeader(http.StatusCreated)
	})

	l := Lag{Name: "lag1", AdminState: "up", Interfaces: []string{"1/1/1", "1/1/2"}, LacpMode: "active", LacpRate: "fast"}
	if err := l.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}

	members := body["interfaces"].([]interface{})
	other_config := body["other_config"].(map[string]interface{})
	if body["type"] != "lag" || body["lacp"] != "active" || body["admin"] != "up" || body["routing"] != false {
		t.Errorf("unexpected body: %v", body)
	}
	if len(members) != 2 || members[0] != "/rest/v10.09/system/interfaces/1%2F1%2F1" {
		t.Errorf("members must be sent as URIs, got %v", members)
	}
	if other_config["lacp-time"] != "fast" || other_config["mclag_enabled"] != false {
		t.Errorf("unexpected other_config: %v", other_config)
	}
}

func TestLagCreateMultiChassis(t *testing.T) {
	var body map[string]interface{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = nil
		json.Unmarshal(raw, &body)
		w.WriteHeader(http.StatusCreated)
	})

	yes := true
	l := Lag{Name: "lag10", MultiChassis: &yes, LacpFallback: &yes}
	if err := l.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}
	if body["lacp"] != "active" || body["vlan_mode"] != "access" || body["vlan_tag"] != "/rest/v10.09/system/vlans/1" {
		t.Errorf("an MCLAG must be an active L2 interface in VLAN 1, got %v", body)
	}
	if body["other_config"].(map[string]interface{})["lacp-fallback"] != true {
		t.Errorf("lacp-fallback must be set on an MCLAG, got %v", body["other_config"])
	}

	static := Lag{Name: "lag11", MultiChassis: &yes, StaticMultiChassis: true}
	if err := static.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, present := body["lacp"]; present {
		t.Errorf("a static MCLAG must not set lacp, got %v", body["lacp"])
	}
}

func TestLagValidation(t *testing.T) {
	yes := true
	for name, l := range map[string]Lag{
		"name":           {Name: "eth1"},
		"lacp mode":      {Name: "lag1", LacpMode: "on"},
		"lacp rate":      {Name: "lag1", LacpRate: "medium"},
		"mclag and lacp": {Name: "lag1", MultiChassis: &yes, LacpMode: "active"},
	} {
		if err := l.Create(&Client{}); err == nil {
			t.Errorf("%s: an invalid LAG must be rejected", name)
		}
	}
}

func TestLagUpdateReplacesMembersWithPut(t *testing.T) {
	var method string
	var put_body map[string]interface{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write([]byte(`{"name": "lag1", "type": "lag", "lacp": "active", "description": "keep", "vlan_mode": "access", "interfaces": {"1/1/1": "/rest/v10.09/system/interfaces/1%2F1%2F1", "1/1/2": "/rest/v10.09/system/interfaces/1%2F1%2F2"}, "other_config": {"mclag_enabled": false, "lacp-time": "slow", "lacp-fallback-static": true}, "vrf": "/rest/v10.09/system/vrfs/default"}`))
			return
		}
		method = r.Method
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &put_body)
		w.WriteHeader(http.StatusOK)
	})

	no := false
	l := Lag{Name: "lag1", Interfaces: []string{"1/1/1"}, LacpRate: "fast", LacpFallback: &no}
	if err := l.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}

	if method != http.MethodPut {
		t.Fatalf("members must be replaced with PUT, got %s", method)
	}
	if members := put_body["interfaces"].([]interface{}); len(members) != 1 {
		t.Errorf("only the configured member must remain, got %v", members)
	}
	other_config := put_body["other_config"].(map[string]interface{})
	if other_config["lacp-time"] != "fast" || other_config["mclag_enabled"] != false {
		t.Errorf("unexpected other_config: %v", other_config)
	}
	if _, present := other_config["lacp-fallback-static"]; present {
		t.Errorf("lacp fallback must be removed, got %v", other_config)
	}
	if put_body["description"] != "keep" || put_body["lacp"] != "active" || put_body["vlan_mode"] != "access" {
		t.Errorf("values that are not set must be kept, got %v", put_body)
	}
	for _, key := range []string{"name", "type", "vrf"} {
		if _, present := put_body[key]; present {
			t.Errorf("%s must not be part of the PUT body", key)
		}
	}
}

func TestLagUpdateKeepsMembersWhenNotSet(t *testing.T) {
	var put_body map[string]interface{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write([]byte(`{"lacp": "active", "interfaces": {"1/1/1": "/rest/v10.09/system/interfaces/1%2F1%2F1"}, "other_config": {"mclag_enabled": false}}`))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &put_body)
	})

	l := Lag{Name: "lag1", Description: "new"}
	if err := l.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	if members := put_body["interfaces"].([]interface{}); len(members) != 1 {
		t.Fatalf("members must be kept, got %v", members)
	}
}

func TestLagUpdateRefusesMultiChassisChange(t *testing.T) {
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"lacp": "active", "other_config": {"mclag_enabled": false}}`))
	})

	yes := true
	l := Lag{Name: "lag1", MultiChassis: &yes}
	if err := l.Update(c); err == nil || !strings.Contains(err.Error(), "multi-chassis") {
		t.Fatalf("changing the MCLAG type must be refused, got %v", err)
	}
}

func TestLagGetReadsConfiguration(t *testing.T) {
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name": "lag1", "type": "lag", "admin": "up", "description": "uplink", "lacp": null, "interfaces": {"1/1/2": "x", "1/1/1": "y"}, "other_config": {"mclag_enabled": true, "lacp-time": "fast", "lacp-fallback": true}}`))
	})

	l := Lag{Name: "lag1"}
	if err := l.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if l.AdminState != "up" || l.Description != "uplink" || l.LacpMode != "disabled" || l.LacpRate != "fast" {
		t.Errorf("unexpected values: %+v", l)
	}
	if strings.Join(l.Interfaces, ",") != "1/1/1,1/1/2" {
		t.Errorf("members must be sorted names, got %v", l.Interfaces)
	}
	if !*l.MultiChassis || !*l.LacpFallback || !l.StaticMultiChassis {
		t.Errorf("an MCLAG without lacp is static and keeps its fallback, got %+v", l)
	}
}

func TestLagGetRejectsOtherInterfaceTypes(t *testing.T) {
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name": "1/1/1", "type": "system"}`))
	})

	l := Lag{Name: "lag1"}
	if err := l.Get(c); err == nil {
		t.Fatal("an interface that is not a LAG must be an error")
	}
}
