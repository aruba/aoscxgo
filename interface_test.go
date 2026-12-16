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

func interfaceTestClient(t *testing.T, handler http.HandlerFunc) *Client {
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

func TestInterfaceSendsMtuOnlyWhenSet(t *testing.T) {
	var bodies []map[string]interface{}
	c := interfaceTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := map[string]interface{}{}
		json.Unmarshal(raw, &body)
		bodies = append(bodies, body)
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		} else {
			w.WriteHeader(http.StatusNoContent)
		}
	})

	with := Interface{Name: "1/1/1", AdminState: "up", Mtu: 9198}
	without := Interface{Name: "1/1/2", AdminState: "up"}
	for _, i := range []Interface{with, without} {
		if err := i.Create(c); err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := i.Update(c); err != nil {
			t.Fatalf("update: %v", err)
		}
	}

	for n, body := range bodies {
		user_config := body["user_config"].(map[string]interface{})
		mtu, present := user_config["mtu"]
		if n < 2 && (!present || mtu != float64(9198)) {
			t.Errorf("request %d: mtu must be sent, got %v", n, user_config)
		}
		if n >= 2 && present {
			t.Errorf("request %d: mtu must not be sent when unset, got %v", n, user_config)
		}
		if user_config["admin"] != "up" {
			t.Errorf("request %d: admin must be kept, got %v", n, user_config)
		}
	}
}

func TestInterfaceGetReadsMtu(t *testing.T) {
	c := interfaceTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name": "1/1/1", "admin": "up", "user_config": {"admin": "up", "mtu": 9198}}`))
	})

	i := Interface{Name: "1/1/1"}
	if err := i.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if i.Mtu != 9198 || i.AdminState != "up" {
		t.Fatalf("unexpected interface: %+v", i)
	}
}

func TestInterfaceSendsSpeedConfiguration(t *testing.T) {
	var body map[string]interface{}
	c := interfaceTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &body)
		w.WriteHeader(http.StatusNoContent)
	})

	i := Interface{Name: "1/1/1", AdminState: "up", Autoneg: "off", Duplex: "full", Speeds: []int{100}}
	if err := i.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}

	user_config := body["user_config"].(map[string]interface{})
	if user_config["autoneg"] != "off" || user_config["duplex"] != "full" || user_config["speeds"] != "100" {
		t.Fatalf("unexpected user_config: %v", user_config)
	}
}

func TestInterfaceRejectsInvalidSpeedCombinations(t *testing.T) {
	c := interfaceTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request must be sent for an invalid configuration")
	})

	invalid := map[string]Interface{
		"duplex with autoneg on":    {Name: "1/1/1", AdminState: "up", Autoneg: "on", Duplex: "full"},
		"autoneg off without speed": {Name: "1/1/1", AdminState: "up", Autoneg: "off", Duplex: "full"},
		"duplex with two speeds":    {Name: "1/1/1", AdminState: "up", Duplex: "half", Speeds: []int{10, 100}},
		"unknown duplex":            {Name: "1/1/1", AdminState: "up", Duplex: "auto"},
		"unknown autoneg":           {Name: "1/1/1", AdminState: "up", Autoneg: "yes"},
	}
	for name, i := range invalid {
		if err := i.Update(c); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestInterfaceGetReadsSpeedConfiguration(t *testing.T) {
	c := interfaceTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name": "1/1/1", "admin": "up", "user_config": {"autoneg": "on", "speeds": "10,100,1000"}}`))
	})

	i := Interface{Name: "1/1/1"}
	if err := i.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if i.Autoneg != "on" || i.Duplex != "" || len(i.Speeds) != 3 || i.Speeds[2] != 1000 {
		t.Fatalf("unexpected interface: %+v", i)
	}
}

func TestInterfaceGetReadsRouting(t *testing.T) {
	c := interfaceTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name": "1/1/1", "admin": "up", "routing": true}`))
	})

	i := Interface{Name: "1/1/1"}
	if err := i.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if !i.Routing {
		t.Fatalf("routing must be read from the switch: %+v", i)
	}
}

func TestInterfaceSendsOptionalAttributes(t *testing.T) {
	var body map[string]interface{}
	c := interfaceTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &body)
		w.WriteHeader(http.StatusNoContent)
	})

	off, on := false, true
	i := Interface{
		Name: "1/1/1", AdminState: "up",
		Eee: &off, ErrorControl: "rs-fec", SpeedDownshift: &on,
		UdldEnable: &on, UdldInterval: 5000, UdldRetries: 3,
		LoopProtectEnable: &on, LoopProtectAction: "tx-rx-disable",
		UrpfCheck: "strict", IpMtu: 1400, SflowEnabled: &off,
		InterfaceDetails: map[string]interface{}{
			"other_config": map[string]interface{}{"lacp-time": "slow"},
		},
	}
	if err := i.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}

	user_config := body["user_config"].(map[string]interface{})
	if user_config["eee"] != false || user_config["error_control"] != "rs-fec" || user_config["speed_downshift"] != true {
		t.Errorf("unexpected user_config: %v", user_config)
	}
	if body["udld_enable"] != true || body["udld_interval"] != float64(5000) || body["udld_retries"] != float64(3) ||
		body["loop_protect_enable"] != true || body["loop_protect_action"] != "tx-rx-disable" ||
		body["urpf_check"] != "strict" || body["ip_mtu"] != float64(1400) {
		t.Errorf("unexpected top-level attributes: %v", body)
	}
	other_config := body["other_config"].(map[string]interface{})
	if other_config["sflow-enabled"] != false || other_config["lacp-time"] != "slow" {
		t.Errorf("sflow must be merged into the existing other_config: %v", other_config)
	}
}

func TestInterfaceOmitsUnsetOptionalAttributes(t *testing.T) {
	var body map[string]interface{}
	c := interfaceTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &body)
		w.WriteHeader(http.StatusNoContent)
	})

	i := Interface{Name: "1/1/1", AdminState: "up"}
	if err := i.Update(c); err != nil {
		t.Fatalf("update: %v", err)
	}
	for _, key := range []string{"udld_enable", "udld_interval", "udld_retries", "loop_protect_enable",
		"loop_protect_action", "urpf_check", "ip_mtu", "other_config"} {
		if _, present := body[key]; present {
			t.Errorf("%s must not be sent when unset", key)
		}
	}
	user_config := body["user_config"].(map[string]interface{})
	for _, key := range []string{"eee", "error_control", "speed_downshift"} {
		if _, present := user_config[key]; present {
			t.Errorf("%s must not be sent when unset", key)
		}
	}
}

func TestInterfaceRejectsInvalidOptionValues(t *testing.T) {
	c := interfaceTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request must be sent for an invalid configuration")
	})
	for name, i := range map[string]Interface{
		"error_control":       {Name: "1/1/1", AdminState: "up", ErrorControl: "fec"},
		"loop_protect_action": {Name: "1/1/1", AdminState: "up", LoopProtectAction: "off"},
		"urpf_check":          {Name: "1/1/1", AdminState: "up", UrpfCheck: "on"},
	} {
		if err := i.Update(c); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestInterfaceGetReadsOptionalAttributes(t *testing.T) {
	c := interfaceTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name": "1/1/1", "udld_enable": false, "udld_interval": 7000, "udld_retries": 4,
			"loop_protect_enable": true, "loop_protect_action": "tx-disable", "urpf_check": "disable", "ip_mtu": 1500,
			"other_config": {"sflow-enabled": true},
			"user_config": {"eee": false, "error_control": "auto", "speed_downshift": true}}`))
	})

	i := Interface{Name: "1/1/1"}
	if err := i.Get(c); err != nil {
		t.Fatalf("get: %v", err)
	}
	if i.UdldEnable == nil || *i.UdldEnable || i.UdldInterval != 7000 || i.UdldRetries != 4 ||
		i.LoopProtectEnable == nil || !*i.LoopProtectEnable || i.LoopProtectAction != "tx-disable" ||
		i.UrpfCheck != "disable" || i.IpMtu != 1500 || i.SflowEnabled == nil || !*i.SflowEnabled ||
		i.Eee == nil || *i.Eee || i.ErrorControl != "auto" || i.SpeedDownshift == nil || !*i.SpeedDownshift {
		t.Fatalf("unexpected interface: %+v", i)
	}
}
