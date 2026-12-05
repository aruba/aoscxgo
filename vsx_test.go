package aoscxgo

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestVsxCreateSendsRoleThenSettings(t *testing.T) {
	bodies := map[string]map[string]interface{}{}
	c := vrfTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := map[string]interface{}{}
		json.Unmarshal(raw, &body)
		bodies[r.Method] = body
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		}
		if r.Method == http.MethodGet {
			w.Write([]byte(`{"device_role": "primary"}`))
		}
	})

	vsx := Vsx{Settings: map[string]interface{}{
		"keepalive_src_ip": "10.0.0.1/30",
		"keepalive_vrf":    "default",
		"isl_timers":       map[string]int{"hello_interval": 5},
	}}
	if err := vsx.Create(c); err != nil {
		t.Fatalf("create: %v", err)
	}

	if bodies["POST"]["device_role"] != "primary" {
		t.Errorf("the role defaults to primary, got %v", bodies["POST"])
	}
	put := bodies["PUT"]
	if put["keepalive_src_ip"] != "10.0.0.1" {
		t.Errorf("the mask must be stripped, got %v", put["keepalive_src_ip"])
	}
	if put["keepalive_vrf"] != "/rest/v10.09/system/vrfs/default" {
		t.Errorf("the VRF must be sent as a URI, got %v", put["keepalive_vrf"])
	}
	timers, _ := put["isl_timers"].(map[string]interface{})
	if timers["hello_interval"] != float64(5) {
		t.Errorf("the timers must be sent as a map, got %v", put["isl_timers"])
	}
}
