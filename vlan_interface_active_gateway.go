package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
)

func (v *VlanInterface) activeGatewayURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/interfaces/" + fmt.Sprintf("vlan%d", v.Vlan.VlanId)
}

func activeGatewayError(status string, operation string) error {
	return &RequestError{StatusCode: status, Err: errors.New(operation + " Error")}
}

// SetActiveGateway configures the IPv4 active gateway of the VLAN interface,
// like the active-gateway ip and active-gateway ip mac commands. An empty ip
// and an empty mac remove it.
func (v *VlanInterface) SetActiveGateway(c *Client, ip string, mac string) error {
	if v.Vlan.VlanId == 0 {
		return activeGatewayError("Missing VlanId", "Update")
	}
	if (ip == "") != (mac == "") {
		return activeGatewayError("The active gateway IP and MAC must be set together", "Update")
	}
	if ip != "" {
		if net.ParseIP(ip) == nil || strings.Contains(ip, ":") || strings.Contains(ip, "/") {
			return activeGatewayError("Invalid active gateway IPv4 address "+ip, "Update")
		}
		if hw, err := net.ParseMAC(mac); err != nil || len(hw) != 6 || strings.ContainsAny(mac, "-.") {
			return activeGatewayError("Invalid active gateway MAC address "+mac+", expected xx:xx:xx:xx:xx:xx", "Update")
		}
	}

	// A PATCH only adds to a list, so the whole configuration is replaced.
	res, config := get(c, v.activeGatewayURL(c)+"?selector=writable")
	if res.StatusCode != http.StatusOK || len(config) <= 1 {
		return activeGatewayError(res.Status, "Retrieval")
	}
	if ip == "" {
		config["vsx_virtual_ip4"] = []string{}
		config["vsx_virtual_gw_mac_v4"] = nil
	} else {
		config["vsx_virtual_ip4"] = []string{ip}
		config["vsx_virtual_gw_mac_v4"] = strings.ToLower(mac)
	}

	body, _ := json.Marshal(config)
	res = put(c, v.activeGatewayURL(c), bytes.NewBuffer(body))
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNoContent {
		return activeGatewayError(res.Status, "Update")
	}
	return nil
}

// GetActiveGateway returns the IPv4 address and the MAC address of the active
// gateway of the VLAN interface, which are empty if none is configured.
func (v *VlanInterface) GetActiveGateway(c *Client) (string, string, error) {
	if v.Vlan.VlanId == 0 {
		return "", "", activeGatewayError("Missing VlanId", "Retrieval")
	}
	res, config := get(c, v.activeGatewayURL(c)+"?selector=writable&attributes=vsx_virtual_ip4,vsx_virtual_gw_mac_v4")
	if res.StatusCode != http.StatusOK {
		return "", "", activeGatewayError(res.Status, "Retrieval")
	}

	ip := ""
	if ips, ok := config["vsx_virtual_ip4"].([]interface{}); ok && len(ips) > 0 {
		ip, _ = ips[0].(string)
	}
	mac, _ := config["vsx_virtual_gw_mac_v4"].(string)
	return ip, mac, nil
}
