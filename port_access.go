package aoscxgo

import "net/url"

// Global and per-interface port access settings, like the Ansible collection
// aoscx_port_access, aoscx_port_access_interface and aoscx_port_access_auth
// modules. They use the Settings maps described in object.go.

// PortAccess is the global port access settings, which are attributes of the system.
type PortAccess struct {
	Settings map[string]interface{}
}

var portAccessAttributes = attributeSpecs{
	"port_security_enable":                  {kind: attrBool},
	"port_security_trap_disable":            {kind: attrBool},
	"port_access_client_move_secure_enable": {kind: attrBool},
	"port_access_client_moves_disable":      {kind: attrBool},
	"port_access_event_log_client_enable":   {kind: attrBool},
	"port_access_gbp_reflexive_enable":      {kind: attrBool},
	"port_access_policy_reflexive_enable":   {kind: attrBool},
}

func systemURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system"
}

// Update applies the settings with PATCH.
func (p *PortAccess) Update(c *Client) error {
	if err := validateSettings(portAccessAttributes, p.Settings, "Update"); err != nil {
		return err
	}
	return patchSettings(c, systemURL(c), "", portAccessAttributes, p.Settings, "Update")
}

// Get performs GET to retrieve the settings.
func (p *PortAccess) Get(c *Client) error {
	settings, err := getAttributes(c, systemURL(c), "", portAccessAttributes)
	if err != nil {
		return err
	}
	p.Settings = settings
	return nil
}

// PortAccessInterface is the port access settings of an interface. The list
// aaa_auth_precedence holds dot1x and mac-auth, in order of precedence.
type PortAccessInterface struct {
	Interface string
	Settings  map[string]interface{}
}

var portAccessInterfaceAttributes = attributeSpecs{
	"port_access_concurrent_onboarding":      {kind: attrBool},
	"port_access_clients_limit":              {kind: attrInt},
	"port_access_auth_mode":                  {kind: attrString, choices: []string{"client-mode", "device-mode"}},
	"port_access_allow_bpdu":                 {kind: attrStringList},
	"aaa_port_access_radius_override_enable": {kind: attrBool},
	"port_access_disable_lldp_auth":          {kind: attrBool},
	"port_access_lldp_authentication_mac":    {kind: attrString, choices: []string{"chassis-mac", "port-mac"}},
	"aaa_auth_precedence":                    {kind: attrOrderedList, firstIndex: 1},
}

func (p *PortAccessInterface) interfaceURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/interfaces/" + url.PathEscape(p.Interface)
}

// Update applies the settings with PATCH.
func (p *PortAccessInterface) Update(c *Client) error {
	if p.Interface == "" {
		return objectFail("Update", "Missing Required Value Interface")
	}
	if err := validateSettings(portAccessInterfaceAttributes, p.Settings, "Update"); err != nil {
		return err
	}
	return patchSettings(c, p.interfaceURL(c), "", portAccessInterfaceAttributes, p.Settings, "Update")
}

// Get performs GET to retrieve the settings.
func (p *PortAccessInterface) Get(c *Client) error {
	settings, err := getAttributes(c, p.interfaceURL(c), "", portAccessInterfaceAttributes)
	if err != nil {
		return err
	}
	p.Settings = settings
	return nil
}

// PortAccessAuth is the authentication configuration of an interface for a method.
type PortAccessAuth struct {
	Interface string
	// Method is dot1x or mac-auth.
	Method   string
	Settings map[string]interface{}

	PortAccessAuthDetails map[string]interface{}

	materialized bool
	uri          string
}

var portAccessAuthAttributes = attributeSpecs{
	"auth_enable":          {kind: attrBool},
	"reauth_enable":        {kind: attrBool},
	"reauth_period":        {kind: attrInt},
	"cached_reauth_enable": {kind: attrBool},
	"cached_reauth_period": {kind: attrInt},
	"eapol_timeout":        {kind: attrInt},
	"max_retries":          {kind: attrInt},
	"max_requests":         {kind: attrInt},
	"quiet_period":         {kind: attrInt},
	"discovery_period":     {kind: attrInt},
}

var portAccessAuthKeys = []string{"authentication_method"}

func (a *PortAccessAuth) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/interfaces/" + url.PathEscape(a.Interface) + "/port_access_auth_configurations"
}

func (a *PortAccessAuth) authURL(c *Client) string {
	return a.collectionURL(c) + "/" + url.PathEscape(a.Method)
}

func (a *PortAccessAuth) validate(operation string) error {
	if a.Interface == "" || a.Method == "" {
		return objectFail(operation, "Missing Required Value Interface or Method")
	}
	if a.Method != "dot1x" && a.Method != "mac-auth" {
		return objectFail(operation, "Invalid Method "+a.Method+", must be dot1x or mac-auth")
	}
	return validateSettings(portAccessAuthAttributes, a.Settings, operation)
}

// Create performs POST to create the configuration, then applies the settings.
func (a *PortAccessAuth) Create(c *Client) error {
	if err := a.validate("Create"); err != nil {
		return err
	}
	a.uri = "/rest/" + c.Version + "/system/interfaces/" + url.PathEscape(a.Interface) + "/port_access_auth_configurations/" + url.PathEscape(a.Method)
	err := createObjectInPost(c, a.collectionURL(c), a.authURL(c), map[string]interface{}{"authentication_method": a.Method}, portAccessAuthAttributes, a.Settings, portAccessAuthKeys)
	if err != nil {
		return err
	}
	a.materialized = true
	return nil
}

// Update applies the settings.
func (a *PortAccessAuth) Update(c *Client) error {
	if err := a.validate("Update"); err != nil {
		return err
	}
	return applySettings(c, a.authURL(c), portAccessAuthAttributes, a.Settings, portAccessAuthKeys, "Update")
}

// Delete performs DELETE to remove the configuration.
func (a *PortAccessAuth) Delete(c *Client) error {
	if err := deleteObject(c, a.authURL(c)); err != nil {
		return err
	}
	a.materialized = false
	return nil
}

// Get performs GET to retrieve the configuration.
func (a *PortAccessAuth) Get(c *Client) error {
	a.uri = "/rest/" + c.Version + "/system/interfaces/" + url.PathEscape(a.Interface) + "/port_access_auth_configurations/" + url.PathEscape(a.Method)
	body, settings, err := getObject(c, a.authURL(c), portAccessAuthAttributes)
	if err != nil {
		a.materialized = false
		return err
	}
	a.PortAccessAuthDetails = body
	a.Settings = settings
	a.materialized = true
	return nil
}

// GetStatus returns True if the configuration exists on Client object or False if not.
func (a *PortAccessAuth) GetStatus() bool {
	return a.materialized
}

// GetURI returns URI of the configuration.
func (a *PortAccessAuth) GetURI() string {
	return a.uri
}
