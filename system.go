package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"strings"
)

// System is the global configuration of the switch, like the Ansible
// collection aoscx_system module. Settings that are nil are not changed.
type System struct {

	// VirtualMac is the global virtual MAC address (virtual-mac command),
	// advertised by EVPN as the router MAC of symmetric IRB routes. An empty
	// value removes it.
	VirtualMac *string `json:"virtual_mac"`

	// Hostname is the host name configured by the user (hostname command).
	// The switch checks the value. An empty value removes it, and the switch
	// then uses the host name received by DHCP or its default.
	Hostname *string `json:"hostname"`

	SystemDetails map[string]interface{} `json:"details"`
}

func (s *System) systemURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system"
}

func systemError(operation string, status string) error {
	return &RequestError{StatusCode: status, Err: errors.New(operation + " Error")}
}

func (s *System) validate(operation string) error {
	if s.VirtualMac != nil && *s.VirtualMac != "" {
		hw, err := net.ParseMAC(*s.VirtualMac)
		if err != nil || len(hw) != 6 || strings.ContainsAny(*s.VirtualMac, "-.") {
			return systemError(operation, "Invalid VirtualMac "+*s.VirtualMac+", expected xx:xx:xx:xx:xx:xx")
		}
	}
	return nil
}

// Update performs PATCH with the settings of the global configuration.
func (s *System) Update(c *Client) error {
	if err := s.validate("Update"); err != nil {
		return err
	}

	body := map[string]interface{}{}
	if s.VirtualMac != nil {
		if *s.VirtualMac == "" {
			body["virtual_mac"] = nil
		} else {
			body["virtual_mac"] = strings.ToLower(*s.VirtualMac)
		}
	}
	if s.Hostname != nil {
		if *s.Hostname == "" {
			body["hostname"] = nil
		} else {
			body["hostname"] = *s.Hostname
		}
	}
	if len(body) == 0 {
		return nil
	}

	patchBody, _ := json.Marshal(body)
	res := patch(c, s.systemURL(c), bytes.NewBuffer(patchBody))
	if res.Status != "204 No Content" {
		return systemError("Update", res.Status)
	}
	return nil
}

// Get performs GET to retrieve the global configuration.
func (s *System) Get(c *Client) error {
	res, body := get(c, s.systemURL(c)+"?attributes=virtual_mac,hostname")
	if res.Status != "200 OK" {
		return systemError("Retrieval", res.Status)
	}
	s.SystemDetails = body
	mac, _ := body["virtual_mac"].(string)
	s.VirtualMac = &mac
	hostname, _ := body["hostname"].(string)
	s.Hostname = &hostname
	return nil
}
