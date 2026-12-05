package aoscxgo

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestRadiusServerCreateSendsPasskeyAndGroupsInPost(t *testing.T) {
	var post map[string]interface{}
	var paths []string
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.EscapedPath())
		switch r.Method {
		case http.MethodPost:
			raw, _ := io.ReadAll(r.Body)
			json.Unmarshal(raw, &post)
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			w.Write([]byte(`{"address": "192.0.2.10", "passkey": "encrypted", "port": 1812, "port_type": "udp"}`))
		case http.MethodPut:
			w.WriteHeader(http.StatusOK)
		}
	})

	server := RadiusServer{Address: "192.0.2.10", Settings: map[string]interface{}{
		"passkey":      "secret",
		"timeout":      5,
		"server_group": map[string]int{"corp": 1},
	}}
	if err := server.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}

	if post["passkey"] != "secret" || post["default_group_priority"] != float64(1) {
		t.Errorf("the passkey and a default priority are needed to create the server, got %v", post)
	}
	groups, _ := post["server_group"].(map[string]interface{})
	if groups["/rest/v10.09/system/aaa_server_groups/corp"] != float64(1) {
		t.Errorf("the groups must be sent as URIs, got %v", post["server_group"])
	}
	if paths[1] != "GET /rest/v10.09/system/vrfs/default/radius_servers/192.0.2.10,1812,udp" {
		t.Errorf("the commas of the key must not be escaped, got %v", paths)
	}
}

func TestRadiusServerGetDoesNotReturnPasskey(t *testing.T) {
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"address": "192.0.2.10", "passkey": "encrypted", "timeout": 5}`))
	})
	server := RadiusServer{Address: "192.0.2.10"}
	if err := server.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if _, found := server.Settings["passkey"]; found || server.Settings["timeout"] != 5 {
		t.Errorf("unexpected settings %v", server.Settings)
	}
}

func TestPortAccessInterfaceSendsOrderedPrecedenceFromOne(t *testing.T) {
	var patch map[string]interface{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &patch)
		w.WriteHeader(http.StatusNoContent)
	})
	p := PortAccessInterface{Interface: "1/1/1", Settings: map[string]interface{}{
		"aaa_auth_precedence": []string{"dot1x", "mac-auth"},
	}}
	if err := p.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	precedence, _ := patch["aaa_auth_precedence"].(map[string]interface{})
	if precedence["1"] != "dot1x" || precedence["2"] != "mac-auth" || len(precedence) != 2 {
		t.Errorf("the precedence must be numbered from 1, got %v", patch)
	}
}
