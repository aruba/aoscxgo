package aoscxgo

import (
	"strings"
)

// Vsx is the VSX configuration of the switch, like the Ansible collection
// aoscx_vsx module and pyaoscx Vsx. It uses the Settings map described in
// object.go, with the REST names of the attributes. isl_timers and
// keepalive_timers are map[string]int. The ISL port, which the Ansible module
// also configures as a trunk, is not configured here.
type Vsx struct {
	// Role is primary or secondary.
	Role     string
	Settings map[string]interface{}

	VsxDetails map[string]interface{}

	materialized bool
	uri          string
}

var vsxFeatures = []string{"aaa", "acl-log-timer", "arp-security", "bfd-global", "bgp", "control-plane-acls", "copp-policy", "dhcp-server", "dns", "dhcp-relay", "dhcp-snooping", "hardware-high-capacity-tcam", "evpn", "icmp-tcp", "gbp", "lldp", "loop-protect-global", "keychain", "mac-lockout", "mclag-interfaces", "mgmd-global", "macsec", "neighbor", "ospf", "qos-global", "nd-snooping", "route-map", "sflow-global", "snmp", "ssh", "static-routes", "stp-global", "rip", "time", "vsx-global", "udp-forwarder", "vrrp"}

var vsxAttributes = attributeSpecs{
	"device_role":                   {kind: attrString, choices: []string{"primary", "secondary"}},
	"system_mac":                    {kind: attrString},
	"isl_port":                      {kind: attrReference, collection: "interfaces"},
	"isl_timers":                    {kind: attrIntMap},
	"keepalive_vrf":                 {kind: attrReference, collection: "vrfs"},
	"keepalive_src_ip":              {kind: attrString},
	"keepalive_peer_ip":             {kind: attrString},
	"keepalive_udp_port":            {kind: attrInt},
	"keepalive_timers":              {kind: attrIntMap},
	"linkup_delay_timer":            {kind: attrInt},
	"config_sync_disable":           {kind: attrBool},
	"config_sync_features":          {kind: attrStringList, choices: vsxFeatures},
	"split_recovery_disable":        {kind: attrBool},
	"software_update_url":           {kind: attrString},
	"software_update_vrf":           {kind: attrReference, collection: "vrfs"},
	"software_update_schedule_time": {kind: attrInt},
	"software_update_abort_request": {kind: attrInt},
}

func (v *Vsx) vsxURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/vsx"
}

// settings returns the settings with the keepalive addresses without their
// mask, the switch only accepts the address.
func (v *Vsx) settings() map[string]interface{} {
	settings := map[string]interface{}{}
	for key, value := range v.Settings {
		if text, ok := value.(string); ok && (key == "keepalive_src_ip" || key == "keepalive_peer_ip") {
			value = strings.SplitN(text, "/", 2)[0]
		}
		settings[key] = value
	}
	return settings
}

func (v *Vsx) validate(operation string) error {
	for key, value := range v.Settings {
		if list, ok := value.([]string); ok && key == "config_sync_features" {
			for _, feature := range list {
				valid := false
				for _, known := range vsxFeatures {
					valid = valid || known == feature
				}
				if !valid {
					return objectFail(operation, "Invalid feature "+feature+" in "+key)
				}
			}
		}
	}
	return validateSettings(vsxAttributes, v.Settings, operation)
}

// Create performs POST to create the configuration, then applies the settings.
func (v *Vsx) Create(c *Client) error {
	if err := v.validate("Create"); err != nil {
		return err
	}
	role := v.Role
	if role == "" {
		role = "primary"
	}
	v.uri = "/rest/" + c.Version + "/system/vsx"
	err := createObject(c, v.vsxURL(c), v.vsxURL(c), map[string]interface{}{"device_role": role}, vsxAttributes, v.settings(), nil)
	if err != nil {
		return err
	}
	v.materialized = true
	return nil
}

// Update applies the settings.
func (v *Vsx) Update(c *Client) error {
	if err := v.validate("Update"); err != nil {
		return err
	}
	return applySettings(c, v.vsxURL(c), vsxAttributes, v.settings(), nil, "Update")
}

// Delete performs DELETE to remove the configuration.
func (v *Vsx) Delete(c *Client) error {
	if err := deleteObject(c, v.vsxURL(c)); err != nil {
		return err
	}
	v.materialized = false
	return nil
}

// Get performs GET to retrieve the configuration.
func (v *Vsx) Get(c *Client) error {
	v.uri = "/rest/" + c.Version + "/system/vsx"
	body, settings, err := getObject(c, v.vsxURL(c), vsxAttributes)
	if err != nil {
		v.materialized = false
		return err
	}
	v.VsxDetails = body
	v.Settings = settings
	v.materialized = true
	return nil
}

// GetStatus returns True if the configuration exists on Client object or False if not.
func (v *Vsx) GetStatus() bool {
	return v.materialized
}

// GetURI returns URI of the configuration.
func (v *Vsx) GetURI() string {
	return v.uri
}
