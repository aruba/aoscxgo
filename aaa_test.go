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

func TestTacacsServerCreateFallsBackToGroupListBefore1019(t *testing.T) {
	var posts []map[string]interface{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			var post map[string]interface{}
			raw, _ := io.ReadAll(r.Body)
			json.Unmarshal(raw, &post)
			posts = append(posts, post)
			if _, found := post["server_group"]; found {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			w.Write([]byte(`{"address": "192.0.2.10", "tcp_port": 49}`))
		case http.MethodPut:
			w.WriteHeader(http.StatusOK)
		}
	})

	server := TacacsServer{Address: "192.0.2.10", Vrf: "mgmt", Settings: map[string]interface{}{
		"passkey":      "secret",
		"server_group": map[string]int{"corp": 2},
	}}
	if err := server.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}

	if len(posts) != 2 {
		t.Fatalf("expected a retry after the 400, got %v", posts)
	}
	legacy := posts[1]
	groups, _ := legacy["group"].([]interface{})
	if len(groups) != 1 || groups[0] != "/rest/v10.09/system/aaa_server_groups/corp" {
		t.Errorf("the groups must be sent as a list of URIs, got %v", legacy["group"])
	}
	if legacy["user_group_priority"] != float64(2) || legacy["passkey"] != "secret" {
		t.Errorf("the priority and the passkey must be kept, got %v", legacy)
	}
}

func TestTacacsServerCreateWithoutGroupUsesDefaultGroupBefore1019(t *testing.T) {
	var posts []map[string]interface{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			var post map[string]interface{}
			raw, _ := io.ReadAll(r.Body)
			json.Unmarshal(raw, &post)
			posts = append(posts, post)
			if _, found := post["group"]; !found {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			w.Write([]byte(`{"address": "192.0.2.10", "tcp_port": 49}`))
		case http.MethodPut:
			w.WriteHeader(http.StatusOK)
		}
	})

	server := TacacsServer{Address: "192.0.2.10", Settings: map[string]interface{}{"passkey": "secret"}}
	if err := server.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(posts) != 2 {
		t.Fatalf("expected a retry after the 500, got %v", posts)
	}
	groups, _ := posts[1]["group"].([]interface{})
	if len(groups) != 1 || groups[0] != "/rest/v10.09/system/aaa_server_groups/tacacs" {
		t.Errorf("the server must be put in the default group, got %v", posts[1]["group"])
	}
	if _, found := posts[1]["user_group_priority"]; found {
		t.Errorf("no priority must be sent for the default group, got %v", posts[1])
	}
}

func TestLegacyTacacsSettingsNeverEmptyTheGroupList(t *testing.T) {
	for _, groups := range []interface{}{nil, map[string]int{}} {
		legacy, err := toLegacyTacacsSettings(map[string]interface{}{"server_group": groups}, "Update")
		if err != nil {
			t.Fatalf("convert: %v", err)
		}
		names, _ := legacy["group"].([]string)
		if len(names) != 1 || names[0] != "tacacs" {
			t.Errorf("removing the groups must keep the default group, got %v", legacy["group"])
		}
	}
}

func TestAaaServersOmitGroupPriorityOnRecentRestVersions(t *testing.T) {
	cases := []struct {
		version    string
		server     func(map[string]interface{}) interface{ Create(*Client) error }
		withoutKey bool
	}{
		{"v10.11", func(s map[string]interface{}) interface{ Create(*Client) error } {
			return &RadiusServer{Address: "192.0.2.10", Settings: s}
		}, false},
		{"v10.12", func(s map[string]interface{}) interface{ Create(*Client) error } {
			return &RadiusServer{Address: "192.0.2.10", Settings: s}
		}, true},
		{"v10.18", func(s map[string]interface{}) interface{ Create(*Client) error } {
			return &TacacsServer{Address: "192.0.2.10", Settings: s}
		}, false},
		{"v10.19", func(s map[string]interface{}) interface{ Create(*Client) error } {
			return &TacacsServer{Address: "192.0.2.10", Settings: s}
		}, true},
	}
	for _, tc := range cases {
		var posts []map[string]interface{}
		c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPost:
				var post map[string]interface{}
				raw, _ := io.ReadAll(r.Body)
				json.Unmarshal(raw, &post)
				posts = append(posts, post)
				w.WriteHeader(http.StatusCreated)
			case http.MethodGet:
				w.Write([]byte(`{"address": "192.0.2.10"}`))
			case http.MethodPut:
				w.WriteHeader(http.StatusOK)
			}
		})
		c.Version = tc.version

		if err := tc.server(map[string]interface{}{"server_group": map[string]int{"corp": 1}}).Create(c); err != nil {
			t.Fatalf("%s: create: %v", tc.version, err)
		}
		if _, found := posts[0]["default_group_priority"]; found == tc.withoutKey {
			t.Errorf("%s: unexpected default_group_priority in %v", tc.version, posts[0])
		}

		err := tc.server(map[string]interface{}{"default_group_priority": 2}).Create(c)
		if tc.withoutKey && err == nil {
			t.Errorf("%s: default_group_priority must be refused", tc.version)
		}
		if !tc.withoutKey && err != nil {
			t.Errorf("%s: default_group_priority must be accepted, got %v", tc.version, err)
		}
	}
}

func TestTacacsServerGetReportsGroupListAsServerGroup(t *testing.T) {
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"address": "192.0.2.10", "group": {"corp": "/rest/v10.09/system/aaa_server_groups/corp"}, "user_group_priority": 2}`))
	})
	server := TacacsServer{Address: "192.0.2.10"}
	if err := server.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	groups, _ := server.Settings["server_group"].(map[string]int)
	if groups["corp"] != 2 || len(groups) != 1 {
		t.Errorf("unexpected settings %v", server.Settings)
	}
	if _, found := server.Settings["group"]; found {
		t.Errorf("group must not be reported, got %v", server.Settings)
	}
}

func TestPortAccessAuthCreateSendsSettingsInPost(t *testing.T) {
	for _, rejected := range []bool{false, true} {
		var requests []string
		var posts []map[string]interface{}
		c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			requests = append(requests, r.Method)
			switch r.Method {
			case http.MethodPost:
				var post map[string]interface{}
				raw, _ := io.ReadAll(r.Body)
				json.Unmarshal(raw, &post)
				posts = append(posts, post)
				if _, found := post["reauth_period"]; found && rejected {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				w.WriteHeader(http.StatusCreated)
			case http.MethodGet:
				w.Write([]byte(`{"authentication_method": "mac-auth"}`))
			default:
				w.WriteHeader(http.StatusOK)
			}
		})
		a := PortAccessAuth{Interface: "1/1/1", Method: "mac-auth", Settings: map[string]interface{}{
			"auth_enable":   true,
			"reauth_period": 86400,
			"quiet_period":  nil,
		}}
		if err := a.Create(c); err != nil {
			t.Fatalf("create: %v", err)
		}
		if !rejected {
			if len(requests) != 1 || posts[0]["reauth_period"] != float64(86400) || posts[0]["authentication_method"] != "mac-auth" {
				t.Errorf("the settings must be sent in a single POST, got %v %v", requests, posts)
			}
			if _, found := posts[0]["quiet_period"]; found {
				t.Errorf("the cleared settings must not be sent in the POST, got %v", posts[0])
			}
		} else if len(posts) != 2 || requests[len(requests)-1] != http.MethodPut {
			t.Errorf("a rejected POST must fall back to POST and PUT, got %v", requests)
		}
	}
}
