package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strings"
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

type portAccessRoleKind int

const (
	roleString portAccessRoleKind = iota
	roleInt
	roleBool
	roleIntList
	roleStringList
	roleReference
)

type portAccessRoleAttribute struct {
	kind portAccessRoleKind
	// choices restricts a string attribute.
	choices []string
	// collection is the REST collection of a reference.
	collection string
}

var portAccessRoleAttributes = map[string]portAccessRoleAttribute{
	"description":               {kind: roleString},
	"vlan_mode":                 {kind: roleString, choices: []string{"trunk", "access", "native-tagged", "native-untagged"}},
	"vlan_tag":                  {kind: roleInt},
	"vlan_name_tag":             {kind: roleString},
	"vlan_trunks":               {kind: roleIntList},
	"vlan_name_trunks":          {kind: roleStringList},
	"mtu":                       {kind: roleInt},
	"auth_mode":                 {kind: roleString, choices: []string{"client-mode", "device-mode", "proxy-mode", "multi-domain"}},
	"reauth_period":             {kind: roleInt},
	"cached_reauth_period":      {kind: roleInt},
	"client_inactivity_monitor": {kind: roleString, choices: []string{"configured_timeout", "dynamic_timeout", "no_timeout"}},
	"client_inactivity_timeout": {kind: roleInt},
	"max_session_time":          {kind: roleInt},
	"qos_trust_mode":            {kind: roleString, choices: []string{"none", "cos", "dscp"}},
	"poe_priority":              {kind: roleString, choices: []string{"low", "high", "critical"}},
	"poe_allocate_by_method":    {kind: roleString, choices: []string{"class", "usage"}},
	"pvlan_port_type":           {kind: roleString, choices: []string{"promiscuous", "secondary"}},
	"device_traffic_class":      {kind: roleString, choices: []string{"voice"}},
	"stp_admin_edge_port":       {kind: roleBool},
	"traffic_inspection_enable": {kind: roleBool},
	"app_recognition_enable":    {kind: roleBool},
	"in_policy":                 {kind: roleReference, collection: "port_access_policies"},
	"in_abp":                    {kind: roleReference, collection: "port_access_abps"},
	"in_gbp":                    {kind: roleReference, collection: "port_access_gbps"},
	"captive_portal_profile":    {kind: roleReference, collection: "captive_portal_profiles"},
	"macsec_policy":             {kind: roleReference, collection: "macsec_policies"},
}

func portAccessRoleFail(operation, reason string) error {
	return &RequestError{StatusCode: reason, Err: errors.New(operation + " Error")}
}

func (r *PortAccessRole) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/port_access_roles"
}

func (r *PortAccessRole) roleURL(c *Client) string {
	return r.collectionURL(c) + "/" + url.PathEscape(r.Name)
}

func (r *PortAccessRole) validate(operation string) error {
	if r.Name == "" {
		return portAccessRoleFail(operation, "Missing Required Value Name")
	}
	for key, value := range r.Settings {
		attribute, known := portAccessRoleAttributes[key]
		if !known {
			return portAccessRoleFail(operation, "Unknown attribute "+key)
		}
		if value == nil {
			continue
		}
		valid := false
		switch attribute.kind {
		case roleString, roleReference:
			text, ok := value.(string)
			valid = ok
			if ok && len(attribute.choices) > 0 {
				valid = false
				for _, choice := range attribute.choices {
					if text == choice {
						valid = true
					}
				}
			}
		case roleInt:
			_, valid = value.(int)
		case roleBool:
			_, valid = value.(bool)
		case roleIntList:
			_, valid = value.([]int)
		case roleStringList:
			_, valid = value.([]string)
		}
		if !valid {
			return portAccessRoleFail(operation, "Invalid value for "+key+", valid values are "+strings.Join(attribute.choices, ", "))
		}
	}
	return nil
}

// body returns the settings as sent to the switch.
func (r *PortAccessRole) body(c *Client) map[string]interface{} {
	body := map[string]interface{}{}
	for key, value := range r.Settings {
		attribute := portAccessRoleAttributes[key]
		if attribute.kind == roleReference && value != nil {
			value = "/rest/" + c.Version + "/system/" + attribute.collection + "/" + url.PathEscape(value.(string))
		}
		body[key] = value
	}
	return body
}

// Create performs POST to create the port access role, then applies the settings.
func (r *PortAccessRole) Create(c *Client) error {
	if err := r.validate("Create"); err != nil {
		return err
	}
	r.uri = "/rest/" + c.Version + "/system/port_access_roles/" + url.PathEscape(r.Name)

	postBody, _ := json.Marshal(map[string]interface{}{"name": r.Name})
	res := post(c, r.collectionURL(c), bytes.NewBuffer(postBody))
	if res.Status != "201 Created" {
		return portAccessRoleFail("Create", res.Status)
	}
	r.materialized = true

	if err := r.Update(c); err != nil {
		delete(c, r.roleURL(c))
		r.materialized = false
		return err
	}
	return nil
}

// Update applies the settings. The lists of an object can only be replaced with
// PUT, since PATCH only adds elements, so the PUT carries the configuration of
// the role (without its name) updated with the settings.
func (r *PortAccessRole) Update(c *Client) error {
	if err := r.validate("Update"); err != nil {
		return err
	}
	body := r.body(c)
	if len(body) == 0 {
		return nil
	}

	res, current := get(c, r.roleURL(c)+"?selector=configuration")
	if res.Status != "200 OK" {
		return portAccessRoleFail("Update", res.Status)
	}
	putBody := map[string]interface{}{}
	for key, value := range current {
		if key != "name" {
			putBody[key] = value
		}
	}
	for key, value := range body {
		putBody[key] = value
	}
	raw, _ := json.Marshal(putBody)
	res = put(c, r.roleURL(c), bytes.NewBuffer(raw))
	if res.Status != "200 OK" && res.Status != "204 No Content" {
		return portAccessRoleFail("Update", res.Status)
	}
	return nil
}

// Delete performs DELETE to remove the port access role.
func (r *PortAccessRole) Delete(c *Client) error {
	res := delete(c, r.roleURL(c))
	if res.Status != "204 No Content" {
		return portAccessRoleFail("Delete", res.Status)
	}
	r.materialized = false
	return nil
}

// Get performs GET to retrieve the port access role. Settings is replaced by
// the attributes that are set on the switch.
func (r *PortAccessRole) Get(c *Client) error {
	r.uri = "/rest/" + c.Version + "/system/port_access_roles/" + url.PathEscape(r.Name)
	res, body := get(c, r.roleURL(c))
	if res.Status != "200 OK" {
		r.materialized = false
		return portAccessRoleFail("Retrieval", res.Status+r.roleURL(c))
	}
	r.PortAccessRoleDetails = body
	r.materialized = true

	r.Settings = map[string]interface{}{}
	for key, attribute := range portAccessRoleAttributes {
		value := body[key]
		if value == nil {
			continue
		}
		switch attribute.kind {
		case roleString:
			if text, ok := value.(string); ok {
				r.Settings[key] = text
			}
		case roleInt:
			if number, ok := value.(float64); ok {
				r.Settings[key] = int(number)
			}
		case roleBool:
			if flag, ok := value.(bool); ok {
				r.Settings[key] = flag
			}
		case roleIntList:
			numbers := []int{}
			if items, ok := value.([]interface{}); ok {
				for _, item := range items {
					if number, ok := item.(float64); ok {
						numbers = append(numbers, int(number))
					}
				}
			}
			sort.Ints(numbers)
			r.Settings[key] = numbers
		case roleStringList:
			names := []string{}
			if items, ok := value.([]interface{}); ok {
				for _, item := range items {
					if name, ok := item.(string); ok {
						names = append(names, name)
					}
				}
			}
			sort.Strings(names)
			r.Settings[key] = names
		case roleReference:
			// The switch reports a reference as a map from its name to its URI.
			if refs, ok := value.(map[string]interface{}); ok {
				for name := range refs {
					r.Settings[key] = name
				}
			}
		}
	}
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
