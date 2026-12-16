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

func vrfTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	return &Client{
		Hostname:  strings.TrimPrefix(srv.URL, "https://"),
		Version:   "v10.09",
		Cookie:    &http.Cookie{Name: "id", Value: "abc"},
		Csrf:      "csrf",
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
}

func TestVrfCreateSendsRdOnlyWhenSet(t *testing.T) {
	var bodies []map[string]interface{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := map[string]interface{}{}
		json.Unmarshal(raw, &body)
		bodies = append(bodies, body)
		w.WriteHeader(http.StatusCreated)
	})

	for _, v := range []Vrf{{Name: "red", Rd: "65000:1"}, {Name: "blue"}} {
		if err := v.Create(c); err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	if bodies[0]["rd"] != "65000:1" || bodies[0]["name"] != "red" {
		t.Errorf("name and rd must be sent, got %v", bodies[0])
	}
	if _, present := bodies[1]["rd"]; present {
		t.Errorf("rd must not be sent when unset, got %v", bodies[1])
	}
}

func TestVrfCreateRequiresName(t *testing.T) {
	v := Vrf{}
	if err := v.Create(&Client{}); err == nil {
		t.Fatal("a VRF without name must be rejected")
	}
}

func TestVrfGetReadsNullRdAsEmpty(t *testing.T) {
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name": "red", "rd": null}`))
	})

	v := Vrf{Name: "red", Rd: "stale"}
	if err := v.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if v.Rd != "" || !v.GetStatus() {
		t.Fatalf("unexpected state: %+v", v)
	}
}

func TestVrfUpdateReplacesRouteTargetsWithPut(t *testing.T) {
	var method string
	var put_body map[string]interface{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write([]byte(`{"name": "red", "type": "user", "rd": "1:1", "source_ip": {}, "bgp_routers": "/rest/v10.09/system/vrfs/red/bgp_routers", "evpn_import_route_targets": ["1:1", "2:2"], "evpn_export_route_targets": ["3:3"]}`))
			return
		}
		method = r.Method
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &put_body)
		w.WriteHeader(http.StatusOK)
	})

	v := Vrf{Name: "red", EvpnImportRouteTargets: []string{"1:1"}}
	if err := v.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}

	if method != http.MethodPut {
		t.Fatalf("route targets must be replaced with PUT, got %s", method)
	}
	imports := put_body["evpn_import_route_targets"].([]interface{})
	exports := put_body["evpn_export_route_targets"].([]interface{})
	if len(imports) != 1 || len(exports) != 1 || put_body["rd"] != "1:1" {
		t.Fatalf("only the configured route targets must change, got %v", put_body)
	}
	for _, key := range []string{"name", "type", "bgp_routers"} {
		if _, present := put_body[key]; present {
			t.Errorf("%s must not be part of the PUT body", key)
		}
	}
}

func TestVrfUpdateKeepsRouteTargetsWhenNotSet(t *testing.T) {
	var method string
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		w.WriteHeader(http.StatusNoContent)
	})

	v := Vrf{Name: "red", Rd: "1:1"}
	if err := v.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	if method != http.MethodPatch {
		t.Fatalf("an update without route targets must use PATCH, got %s", method)
	}
}

func TestVrfAddressFamilyCreateAndUpdate(t *testing.T) {
	var methods []string
	var bodies []map[string]interface{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method+" "+r.URL.Path)
		raw, _ := io.ReadAll(r.Body)
		body := map[string]interface{}{}
		json.Unmarshal(raw, &body)
		bodies = append(bodies, body)
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		} else {
			w.WriteHeader(http.StatusOK)
		}
	})

	f := VrfAddressFamily{Vrf: "red", AddressFamily: "ipv4_unicast", ImportRouteTargets: []string{"1:1"}}
	if err := f.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := f.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}

	if methods[0] != "POST /rest/v10.09/system/vrfs/red/vrf_address_families" || bodies[0]["address_family"] != "ipv4_unicast" {
		t.Errorf("unexpected create request: %v %v", methods[0], bodies[0])
	}
	if methods[1] != "PUT /rest/v10.09/system/vrfs/red/vrf_address_families/ipv4_unicast" {
		t.Errorf("unexpected update request: %v", methods[1])
	}
	if exports, ok := bodies[1]["export_route_targets"].([]interface{}); !ok || len(exports) != 0 {
		t.Errorf("an unset list must be sent empty so it is cleared, got %v", bodies[1])
	}
}

func TestVrfAddressFamilyRejectsUnknownFamily(t *testing.T) {
	f := VrfAddressFamily{Vrf: "red", AddressFamily: "evpn"}
	if err := f.Create(&Client{}); err == nil {
		t.Fatal("evpn is configured on the VRF, not as an address family")
	}
}

func TestVrfUpdateWithoutChangeSendsNothing(t *testing.T) {
	requests := 0
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusBadRequest)
	})

	v := Vrf{Name: "red"}
	if err := v.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	if requests != 0 {
		t.Fatalf("an empty update must not send a request, got %d", requests)
	}
}

func TestVrfAddressFamilyGetIgnoresMissingFamily(t *testing.T) {
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/vrf_address_families") {
			w.Write([]byte(`{"ipv4_unicast": "/rest/v10.09/system/vrfs/red/vrf_address_families/ipv4_unicast"}`))
			return
		}
		// The switch answers with the route targets of the other family.
		w.Write([]byte(`{"import_route_targets": ["1:1"], "export_route_targets": ["1:1"]}`))
	})

	ipv4 := VrfAddressFamily{Vrf: "red", AddressFamily: "ipv4_unicast"}
	if err := ipv4.Get(c); err != nil || len(ipv4.ImportRouteTargets) != 1 {
		t.Fatalf("existing family: %v %v", err, ipv4.ImportRouteTargets)
	}
	ipv6 := VrfAddressFamily{Vrf: "red", AddressFamily: "ipv6_unicast"}
	if err := ipv6.Get(c); err == nil || ipv6.GetStatus() {
		t.Fatal("a family that is not in the collection must not be found")
	}
}
