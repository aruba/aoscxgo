package aoscxgo

import (
	"net/url"
)

// PortAccessRole is a port access role (user role), like the Ansible
// collection aoscx_port_access_role module and pyaoscx PortAccessRole.
//
// Settings holds the attributes to apply, by their REST name: a string, int or
// bool value sets the attribute, nil clears it, and an attribute that is not in
// the map is left unchanged. The lists vlan_trunks ([]int) and
// vlan_name_trunks ([]string) are replaced as a whole. The references
// in_policy, in_abp, in_gbp, captive_portal_profile and macsec_policy are given
// by the name of the existing object.
type PortAccessRole struct {

	// Connection properties.
	Name     string                 `json:"name"`
	Settings map[string]interface{} `json:"settings"`

	PortAccessRoleDetails map[string]interface{} `json:"details"`

	materialized bool
	uri          string
}

var portAccessRoleAttributes = attributeSpecs{
	"description":               {kind: attrString},
	"vlan_mode":                 {kind: attrString, choices: []string{"trunk", "access", "native-tagged", "native-untagged"}},
	"vlan_tag":                  {kind: attrInt},
	"vlan_name_tag":             {kind: attrString},
	"vlan_trunks":               {kind: attrIntList},
	"vlan_name_trunks":          {kind: attrStringList},
	"mtu":                       {kind: attrInt},
	"auth_mode":                 {kind: attrString, choices: []string{"client-mode", "device-mode", "proxy-mode", "multi-domain"}},
	"reauth_period":             {kind: attrInt},
	"cached_reauth_period":      {kind: attrInt},
	"client_inactivity_monitor": {kind: attrString, choices: []string{"configured_timeout", "dynamic_timeout", "no_timeout"}},
	"client_inactivity_timeout": {kind: attrInt},
	"max_session_time":          {kind: attrInt},
	"qos_trust_mode":            {kind: attrString, choices: []string{"none", "cos", "dscp"}},
	"poe_priority":              {kind: attrString, choices: []string{"low", "high", "critical"}},
	"poe_allocate_by_method":    {kind: attrString, choices: []string{"class", "usage"}},
	"pvlan_port_type":           {kind: attrString, choices: []string{"promiscuous", "secondary"}},
	"device_traffic_class":      {kind: attrString, choices: []string{"voice"}},
	"stp_admin_edge_port":       {kind: attrBool},
	"traffic_inspection_enable": {kind: attrBool},
	"app_recognition_enable":    {kind: attrBool},
	"in_policy":                 {kind: attrReference, collection: "port_access_policies"},
	"in_abp":                    {kind: attrReference, collection: "port_access_abps"},
	"in_gbp":                    {kind: attrReference, collection: "port_access_gbps"},
	"captive_portal_profile":    {kind: attrReference, collection: "captive_portal_profiles"},
	"macsec_policy":             {kind: attrReference, collection: "macsec_policies"},
}

func (r *PortAccessRole) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/port_access_roles"
}

func (r *PortAccessRole) roleURL(c *Client) string {
	return r.collectionURL(c) + "/" + url.PathEscape(r.Name)
}

func (r *PortAccessRole) validate(operation string) error {
	if r.Name == "" {
		return objectFail(operation, "Missing Required Value Name")
	}
	return validateSettings(portAccessRoleAttributes, r.Settings, operation)
}

// Create performs POST to create the port access role, then applies the settings.
func (r *PortAccessRole) Create(c *Client) error {
	if err := r.validate("Create"); err != nil {
		return err
	}
	r.uri = "/rest/" + c.Version + "/system/port_access_roles/" + url.PathEscape(r.Name)
	if err := createObject(c, r.collectionURL(c), r.roleURL(c), map[string]interface{}{"name": r.Name}, portAccessRoleAttributes, r.Settings, []string{"name"}); err != nil {
		return err
	}
	r.materialized = true
	return nil
}

// Update applies the settings.
func (r *PortAccessRole) Update(c *Client) error {
	if err := r.validate("Update"); err != nil {
		return err
	}
	return applySettings(c, r.roleURL(c), portAccessRoleAttributes, r.Settings, []string{"name"}, "Update")
}

// Delete performs DELETE to remove the port access role.
func (r *PortAccessRole) Delete(c *Client) error {
	if err := deleteObject(c, r.roleURL(c)); err != nil {
		return err
	}
	r.materialized = false
	return nil
}

// Get performs GET to retrieve the port access role. Settings is replaced by
// the attributes that are set on the switch.
func (r *PortAccessRole) Get(c *Client) error {
	r.uri = "/rest/" + c.Version + "/system/port_access_roles/" + url.PathEscape(r.Name)
	body, settings, err := getObject(c, r.roleURL(c), portAccessRoleAttributes)
	if err != nil {
		r.materialized = false
		return err
	}
	r.PortAccessRoleDetails = body
	r.Settings = settings
	r.materialized = true
	return nil
}

// GetStatus returns True if the port access role exists on Client object or False if not.
func (r *PortAccessRole) GetStatus() bool {
	return r.materialized
}

// GetURI returns URI of the port access role.
func (r *PortAccessRole) GetURI() string {
	return r.uri
}
