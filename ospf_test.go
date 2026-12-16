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

type ospfRequest struct {
	method string
	path   string
	body   map[string]interface{}
}

func ospfTestClient(t *testing.T, handler func(w http.ResponseWriter, r *http.Request), requests *[]ospfRequest) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		req := ospfRequest{method: r.Method, path: r.URL.EscapedPath()}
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

func TestOspfRouterCreatePostsThenPatchesSettings(t *testing.T) {
	var requests []ospfRequest
	c := ospfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}, &requests)

	id, metric := "192.0.2.7", 10
	o := OspfRouter{Vrf: "red", InstanceTag: 7, RouterID: &id, DefaultMetric: &metric}
	if err := o.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}
	if requests[0].path != "/rest/v10.09/system/vrfs/red/ospf_routers" || requests[0].body["instance_tag"] != float64(7) {
		t.Errorf("unexpected create request: %+v", requests[0])
	}
	if requests[1].method != http.MethodPatch || requests[1].body["admin_router_id"] != "192.0.2.7" {
		t.Errorf("unexpected patch: %+v", requests[1])
	}
	if other := requests[1].body["other_config"].(map[string]interface{}); other["default_metric"] != float64(10) {
		t.Errorf("default metric must be in other_config: %v", requests[1].body)
	}
}

func TestOspfInterfaceSettingsGoToTheInterface(t *testing.T) {
	var requests []ospfRequest
	c := ospfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}, &requests)

	ifType, hello, cost := "point_to_point", 5, 0
	i := OspfInterface{InstanceTag: 1, AreaID: "0.0.0.0", InterfaceName: "1/1/2", Type: &ifType, HelloInterval: &hello, Cost: &cost}
	if err := i.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}
	if requests[0].body["port"] != "/rest/v10.09/system/interfaces/1%2F1%2F2" {
		t.Errorf("unexpected port: %v", requests[0].body)
	}
	patch := requests[1]
	if patch.path != "/rest/v10.09/system/interfaces/1%2F1%2F2" || patch.body["ospf_if_type"] != "ospf_iftype_pointopoint" {
		t.Errorf("unexpected patch: %+v", patch)
	}
	if value, ok := patch.body["ospf_if_out_cost"]; !ok || value != nil {
		t.Errorf("a zero cost must be removed: %v", patch.body)
	}
	if intervals := patch.body["ospf_intervals"].(map[string]interface{}); len(intervals) != 1 || intervals["hello_interval"] != float64(5) {
		t.Errorf("only the given intervals must be sent: %v", intervals)
	}
}

func TestOspfInterfaceGetMapsTypeAndSettings(t *testing.T) {
	var requests []ospfRequest
	c := ospfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/ospf_interfaces/") {
			w.Write([]byte(`{}`))
			return
		}
		w.Write([]byte(`{"ospf_if_out_cost":20,"ospf_if_type":"ospf_iftype_pointomultipoint","ospf_bfd":"enable","ospf_priority":3,` +
			`"ospf_intervals":{"hello_interval":5,"dead_interval":20,"retransmit_interval":5,"transmit_delay":1}}`))
	}, &requests)

	i := OspfInterface{InstanceTag: 1, AreaID: "0.0.0.0", InterfaceName: "1/1/2"}
	if err := i.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if *i.Type != "point_to_multipoint" || *i.Cost != 20 || *i.Bfd != "enable" || *i.DeadInterval != 20 {
		t.Errorf("unexpected interface: %+v", i)
	}
}

func TestOspfAreaRejectsInvalidType(t *testing.T) {
	a := OspfArea{InstanceTag: 1, AreaID: "0.0.0.1", AreaType: "totally"}
	if err := a.Update(nil); err == nil {
		t.Fatal("expected a validation error")
	}
}
