package aoscxgo

import (
	"net/url"
	"strconv"
	"strings"
)

// The AAA objects of the Ansible collection (aoscx_radius_server,
// aoscx_tacacs_server, aoscx_aaa_server_group, aoscx_aaa_server_group_prio,
// aoscx_aaa, aoscx_aaa_accounting) and pyaoscx. They use the Settings maps
// described in object.go, with the REST names of the attributes.

func withoutKey(settings map[string]interface{}, key string) map[string]interface{} {
	result := map[string]interface{}{}
	for name, value := range settings {
		if name != key {
			result[name] = value
		}
	}
	return result
}

// withCreationSettings adds to the POST body the settings the switch needs
// when it creates a server.
func withCreationSettings(c *Client, specs attributeSpecs, body map[string]interface{}, settings map[string]interface{}) map[string]interface{} {
	selected := map[string]interface{}{}
	for _, key := range []string{"passkey", "server_group"} {
		if value, found := settings[key]; found && value != nil {
			selected[key] = value
		}
	}
	for key, value := range settingsBody(c, specs, selected) {
		body[key] = value
	}
	return body
}

// commaKey escapes the key of an object for a URL, the switch does not decode
// the commas of the keys made of several attributes.
func commaKey(key string) string {
	return strings.ReplaceAll(url.PathEscape(key), "%2C", ",")
}

// restVersionAtLeast tells whether the REST API version of the client
// ("v10.09" when it is not set) is the given version or a later one.
func restVersionAtLeast(c *Client, version string) bool {
	parse := func(text string) (int, int) {
		parts := strings.SplitN(strings.TrimPrefix(text, "v"), ".", 2)
		if len(parts) != 2 {
			return 10, 9
		}
		major, majorErr := strconv.Atoi(parts[0])
		minor, minorErr := strconv.Atoi(parts[1])
		if majorErr != nil || minorErr != nil {
			return 10, 9
		}
		return major, minor
	}
	major, minor := parse(c.Version)
	wantedMajor, wantedMinor := parse(version)
	return major > wantedMajor || (major == wantedMajor && minor >= wantedMinor)
}

// rejectRemovedSettings fails when the settings use attributes that the REST
// API version of the client no longer has.
func rejectRemovedSettings(c *Client, settings map[string]interface{}, removedIn string, keys []string, operation string) error {
	if !restVersionAtLeast(c, removedIn) {
		return nil
	}
	for _, key := range keys {
		if value, found := settings[key]; found && value != nil {
			return objectFail(operation, key+" is not supported from REST API "+removedIn+", use server_group")
		}
	}
	return nil
}

func vrfName(vrf string) string {
	if vrf == "" {
		return "default"
	}
	return vrf
}

// RadiusServer is a RADIUS server. The passkey is write-only: the switch only
// returns it encrypted, so Get does not return it. server_group maps the names
// of the AAA server groups the server belongs to ({"name": priority}).
// default_group_priority does not exist from REST API v10.12.
type RadiusServer struct {
	Vrf      string
	Address  string
	Port     int
	PortType string
	Settings map[string]interface{}

	RadiusServerDetails map[string]interface{}

	materialized bool
	uri          string
}

var radiusServerAttributes = attributeSpecs{
	"passkey":                        {kind: attrString},
	"auth_type":                      {kind: attrString, choices: []string{"pap", "chap"}},
	"accounting_udp_port":            {kind: attrInt},
	"retries":                        {kind: attrInt},
	"timeout":                        {kind: attrInt},
	"tls_initial_connection_timeout": {kind: attrInt},
	"msg_authenticator_check":        {kind: attrBool},
	"tracking_enable":                {kind: attrBool},
	"tracking_method":                {kind: attrString, choices: []string{"status-server", "keep-alive", "access-request"}},
	"tracking_mode":                  {kind: attrString, choices: []string{"any", "dead-only"}},
	"port_access":                    {kind: attrString, choices: []string{"status-server", "keep-alive"}},
	"default_group_priority":         {kind: attrInt},
	"server_group":                   {kind: attrReferenceMap, collection: "aaa_server_groups"},
}

func (s *RadiusServer) port() int {
	if s.Port == 0 {
		return 1812
	}
	return s.Port
}

func (s *RadiusServer) portType() string {
	if s.PortType == "" {
		return "udp"
	}
	return s.PortType
}

func (s *RadiusServer) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/vrfs/" + url.PathEscape(vrfName(s.Vrf)) + "/radius_servers"
}

func (s *RadiusServer) serverURL(c *Client) string {
	return s.collectionURL(c) + "/" + commaKey(s.Address+","+strconv.Itoa(s.port())+","+s.portType())
}

// From REST API v10.12 a RADIUS server has no default_group_priority: the
// priorities are only in server_group.
const radiusGroupPriorityRemovedIn = "v10.12"

func (s *RadiusServer) validate(c *Client, operation string) error {
	if s.Address == "" {
		return objectFail(operation, "Missing Required Value Address")
	}
	if s.PortType != "" && s.PortType != "udp" && s.PortType != "tcp" {
		return objectFail(operation, "Invalid PortType "+s.PortType+", must be udp or tcp")
	}
	if err := validateSettings(radiusServerAttributes, s.Settings, operation); err != nil {
		return err
	}
	return rejectRemovedSettings(c, s.Settings, radiusGroupPriorityRemovedIn, []string{"default_group_priority"}, operation)
}

var radiusServerKeys = []string{"address", "port", "port_type", "vrf"}

// Create performs POST to create the server, then applies the settings.
func (s *RadiusServer) Create(c *Client) error {
	if err := s.validate(c, "Create"); err != nil {
		return err
	}
	s.uri = "/rest/" + c.Version + "/system/vrfs/" + url.PathEscape(vrfName(s.Vrf)) + "/radius_servers/" + commaKey(s.Address+","+strconv.Itoa(s.port())+","+s.portType())
	postBody := map[string]interface{}{
		"address":   s.Address,
		"port":      s.port(),
		"port_type": s.portType(),
		"vrf":       "/rest/" + c.Version + "/system/vrfs/" + url.PathEscape(vrfName(s.Vrf)),
	}
	if !restVersionAtLeast(c, radiusGroupPriorityRemovedIn) {
		postBody["default_group_priority"] = 1
	}
	if err := createObject(c, s.collectionURL(c), s.serverURL(c), withCreationSettings(c, radiusServerAttributes, postBody, s.Settings), radiusServerAttributes, s.Settings, radiusServerKeys); err != nil {
		return err
	}
	s.materialized = true
	return nil
}

// Update applies the settings.
func (s *RadiusServer) Update(c *Client) error {
	if err := s.validate(c, "Update"); err != nil {
		return err
	}
	return applySettings(c, s.serverURL(c), radiusServerAttributes, s.Settings, radiusServerKeys, "Update")
}

// Delete performs DELETE to remove the server.
func (s *RadiusServer) Delete(c *Client) error {
	if err := deleteObject(c, s.serverURL(c)); err != nil {
		return err
	}
	s.materialized = false
	return nil
}

// Get performs GET to retrieve the server. Settings is replaced by the
// attributes that are set on the switch, except the passkey.
func (s *RadiusServer) Get(c *Client) error {
	body, settings, err := getObject(c, s.serverURL(c), radiusServerAttributes)
	if err != nil {
		s.materialized = false
		return err
	}
	s.RadiusServerDetails = body
	s.Settings = withoutKey(settings, "passkey")
	s.materialized = true
	return nil
}

// GetStatus returns True if the server exists on Client object or False if not.
func (s *RadiusServer) GetStatus() bool {
	return s.materialized
}

// GetURI returns URI of the server.
func (s *RadiusServer) GetURI() string {
	return s.uri
}

// TacacsServer is a TACACS+ server. The passkey is write-only. server_group
// maps the names of the AAA server groups the server belongs to
// ({"name": priority}). Before 10.19 the switch has a "group" list and a
// single user_group_priority instead: server_group is converted to them, so
// all its groups must have the same priority, and a server without groups is
// put in the default "tacacs" group since the switch requires one.
// default_group_priority and user_group_priority do not exist from REST API
// v10.19.
type TacacsServer struct {
	Vrf      string
	Address  string
	TcpPort  int
	Settings map[string]interface{}

	TacacsServerDetails map[string]interface{}

	materialized bool
	uri          string
}

var tacacsServerAttributes = attributeSpecs{
	"passkey":                {kind: attrString},
	"auth_type":              {kind: attrString, choices: []string{"pap", "chap"}},
	"timeout":                {kind: attrInt},
	"tracking_enable":        {kind: attrBool},
	"default_group_priority": {kind: attrInt},
	"user_group_priority":    {kind: attrInt},
	"server_group":           {kind: attrReferenceMap, collection: "aaa_server_groups"},
}

var tacacsServerKeys = []string{"address", "tcp_port", "vrf"}

// From REST API v10.19 a TACACS+ server has no default_group_priority and no
// user_group_priority: the priorities are only in server_group.
const tacacsGroupPriorityRemovedIn = "v10.19"

// defaultTacacsServerGroup is the group of the TACACS+ servers that are in no
// other group. Before 10.19 the "group" list of a server cannot be empty.
const defaultTacacsServerGroup = "tacacs"

// Before 10.19 a TACACS+ server has no server_group: it has a "group" list and
// one user_group_priority for all its user groups.
var legacyTacacsServerAttributes = func() attributeSpecs {
	specs := attributeSpecs{"group": {kind: attrReferenceList, collection: "aaa_server_groups"}}
	for key, spec := range tacacsServerAttributes {
		if key != "server_group" {
			specs[key] = spec
		}
	}
	return specs
}()

// toLegacyTacacsSettings converts server_group to the "group" list and its
// priority to user_group_priority, when user_group_priority is not set. An
// empty server_group puts the server in the default group.
func toLegacyTacacsSettings(settings map[string]interface{}, operation string) (map[string]interface{}, error) {
	legacy := withoutKey(settings, "server_group")
	value, found := settings["server_group"]
	if !found {
		return legacy, nil
	}
	groups, _ := value.(map[string]int)
	if len(groups) == 0 {
		legacy["group"] = []string{defaultTacacsServerGroup}
		return legacy, nil
	}
	names := []string{}
	priority := 0
	for name, groupPriority := range groups {
		if len(names) > 0 && groupPriority != priority {
			return nil, objectFail(operation, "This firmware has a single priority for all the server groups of a TACACS server")
		}
		names = append(names, name)
		priority = groupPriority
	}
	legacy["group"] = names
	if _, set := legacy["user_group_priority"]; !set && len(names) > 0 {
		legacy["user_group_priority"] = priority
	}
	return legacy, nil
}

// fromLegacyTacacsSettings reports the "group" list as server_group, with
// user_group_priority (1 when it is not set) as priority.
func fromLegacyTacacsSettings(settings map[string]interface{}) map[string]interface{} {
	result := withoutKey(settings, "group")
	if names, ok := settings["group"].([]string); ok && len(names) > 0 {
		priority, set := settings["user_group_priority"].(int)
		if !set {
			priority = 1
		}
		groups := map[string]int{}
		for _, name := range names {
			groups[name] = priority
		}
		result["server_group"] = groups
	}
	return result
}

// isLegacyTacacsServer tells whether the switch reports the server without
// server_group, like the firmwares before 10.19.
func isLegacyTacacsServer(body map[string]interface{}) bool {
	_, found := body["server_group"]
	return !found
}

func (s *TacacsServer) tcpPort() int {
	if s.TcpPort == 0 {
		return 49
	}
	return s.TcpPort
}

func (s *TacacsServer) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/vrfs/" + url.PathEscape(vrfName(s.Vrf)) + "/tacacs_servers"
}

func (s *TacacsServer) serverURL(c *Client) string {
	return s.collectionURL(c) + "/" + commaKey(s.Address+","+strconv.Itoa(s.tcpPort()))
}

func (s *TacacsServer) validate(c *Client, operation string) error {
	if s.Address == "" {
		return objectFail(operation, "Missing Required Value Address")
	}
	if err := validateSettings(tacacsServerAttributes, s.Settings, operation); err != nil {
		return err
	}
	return rejectRemovedSettings(c, s.Settings, tacacsGroupPriorityRemovedIn, []string{"default_group_priority", "user_group_priority"}, operation)
}

// Create performs POST to create the server, then applies the settings.
func (s *TacacsServer) Create(c *Client) error {
	if err := s.validate(c, "Create"); err != nil {
		return err
	}
	s.uri = "/rest/" + c.Version + "/system/vrfs/" + url.PathEscape(vrfName(s.Vrf)) + "/tacacs_servers/" + commaKey(s.Address+","+strconv.Itoa(s.tcpPort()))
	postBody := map[string]interface{}{
		"address":  s.Address,
		"tcp_port": s.tcpPort(),
		"vrf":      "/rest/" + c.Version + "/system/vrfs/" + url.PathEscape(vrfName(s.Vrf)),
	}
	legacyAPI := !restVersionAtLeast(c, tacacsGroupPriorityRemovedIn)
	if legacyAPI {
		postBody["default_group_priority"] = 1
	}
	err := createObject(c, s.collectionURL(c), s.serverURL(c), withCreationSettings(c, tacacsServerAttributes, copyBody(postBody), s.Settings), tacacsServerAttributes, s.Settings, tacacsServerKeys)
	if err != nil {
		// Before 10.19 the switch rejects server_group (400) and fails without
		// a "group" list (500): retry with the "group" list.
		requestErr, isRequestErr := err.(*RequestError)
		if !legacyAPI || !isRequestErr || !(strings.HasPrefix(requestErr.StatusCode, "400") || strings.HasPrefix(requestErr.StatusCode, "500")) {
			return err
		}
		legacy, legacyErr := toLegacyTacacsSettings(s.Settings, "Create")
		if legacyErr != nil {
			return legacyErr
		}
		if _, grouped := legacy["group"]; !grouped {
			legacy["group"] = []string{defaultTacacsServerGroup}
		}
		for _, key := range []string{"group", "user_group_priority"} {
			if value, found := legacy[key]; found && value != nil {
				for name, item := range settingsBody(c, legacyTacacsServerAttributes, map[string]interface{}{key: value}) {
					postBody[name] = item
				}
			}
		}
		if err := createObject(c, s.collectionURL(c), s.serverURL(c), withCreationSettings(c, legacyTacacsServerAttributes, postBody, legacy), legacyTacacsServerAttributes, legacy, tacacsServerKeys); err != nil {
			return err
		}
	}
	s.materialized = true
	return nil
}

func copyBody(body map[string]interface{}) map[string]interface{} {
	result := map[string]interface{}{}
	for key, value := range body {
		result[key] = value
	}
	return result
}

// Update applies the settings.
func (s *TacacsServer) Update(c *Client) error {
	if err := s.validate(c, "Update"); err != nil {
		return err
	}
	res, body := get(c, s.serverURL(c))
	if res.Status != "200 OK" {
		return objectFail("Update", res.Status)
	}
	if isLegacyTacacsServer(body) {
		legacy, err := toLegacyTacacsSettings(s.Settings, "Update")
		if err != nil {
			return err
		}
		return applySettings(c, s.serverURL(c), legacyTacacsServerAttributes, legacy, tacacsServerKeys, "Update")
	}
	return applySettings(c, s.serverURL(c), tacacsServerAttributes, s.Settings, tacacsServerKeys, "Update")
}

// Delete performs DELETE to remove the server.
func (s *TacacsServer) Delete(c *Client) error {
	if err := deleteObject(c, s.serverURL(c)); err != nil {
		return err
	}
	s.materialized = false
	return nil
}

// Get performs GET to retrieve the server. Settings is replaced by the
// attributes that are set on the switch, except the passkey.
func (s *TacacsServer) Get(c *Client) error {
	body, settings, err := getObject(c, s.serverURL(c), tacacsServerAttributes)
	if err != nil {
		s.materialized = false
		return err
	}
	if isLegacyTacacsServer(body) {
		settings = fromLegacyTacacsSettings(readSettings(legacyTacacsServerAttributes, body))
	}
	s.TacacsServerDetails = body
	s.Settings = withoutKey(settings, "passkey")
	s.materialized = true
	return nil
}

// GetStatus returns True if the server exists on Client object or False if not.
func (s *TacacsServer) GetStatus() bool {
	return s.materialized
}

// GetURI returns URI of the server.
func (s *TacacsServer) GetURI() string {
	return s.uri
}

// AaaServerGroup is an AAA server group. The type cannot be modified.
type AaaServerGroup struct {
	Name string
	// Type is none, local, radius or tacacs.
	Type string

	AaaServerGroupDetails map[string]interface{}

	materialized bool
	uri          string
}

func (g *AaaServerGroup) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/aaa_server_groups"
}

func (g *AaaServerGroup) groupURL(c *Client) string {
	return g.collectionURL(c) + "/" + url.PathEscape(g.Name)
}

// Create performs POST to create the group.
func (g *AaaServerGroup) Create(c *Client) error {
	if g.Name == "" {
		return objectFail("Create", "Missing Required Value Name")
	}
	if g.Type != "radius" && g.Type != "tacacs" && g.Type != "none" && g.Type != "local" {
		return objectFail("Create", "Invalid Type "+g.Type+", must be radius, tacacs, none or local")
	}
	g.uri = "/rest/" + c.Version + "/system/aaa_server_groups/" + url.PathEscape(g.Name)
	err := createObject(c, g.collectionURL(c), g.groupURL(c), map[string]interface{}{"group_name": g.Name, "group_type": g.Type}, attributeSpecs{}, nil, nil)
	if err != nil {
		return err
	}
	g.materialized = true
	return nil
}

// Delete performs DELETE to remove the group.
func (g *AaaServerGroup) Delete(c *Client) error {
	if err := deleteObject(c, g.groupURL(c)); err != nil {
		return err
	}
	g.materialized = false
	return nil
}

// Get performs GET to retrieve the group.
func (g *AaaServerGroup) Get(c *Client) error {
	g.uri = "/rest/" + c.Version + "/system/aaa_server_groups/" + url.PathEscape(g.Name)
	body, settings, err := getObject(c, g.groupURL(c), attributeSpecs{"group_type": {kind: attrString}})
	if err != nil {
		g.materialized = false
		return err
	}
	g.AaaServerGroupDetails = body
	g.Type, _ = settings["group_type"].(string)
	g.materialized = true
	return nil
}

// GetStatus returns True if the group exists on Client object or False if not.
func (g *AaaServerGroup) GetStatus() bool {
	return g.materialized
}

// GetURI returns URI of the group.
func (g *AaaServerGroup) GetURI() string {
	return g.uri
}

// AaaServerGroupPrio is the ordered AAA server groups of a session type, which
// always exists on the switch. The settings are the lists of group names
// authentication_group_prios, authorization_group_prios,
// accounting_group_prios and radius_authorize_only_group_prios.
type AaaServerGroupPrio struct {
	// SessionType is console, ssh, telnet, https-server, gnmi, mcp or default.
	SessionType string
	Settings    map[string]interface{}

	AaaServerGroupPrioDetails map[string]interface{}
}

var aaaServerGroupPrioAttributes = attributeSpecs{
	"authentication_group_prios":        {kind: attrReferenceOrdered, collection: "aaa_server_groups"},
	"authorization_group_prios":         {kind: attrReferenceOrdered, collection: "aaa_server_groups"},
	"accounting_group_prios":            {kind: attrReferenceOrdered, collection: "aaa_server_groups"},
	"radius_authorize_only_group_prios": {kind: attrReferenceOrdered, collection: "aaa_server_groups"},
}

func (p *AaaServerGroupPrio) prioURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/aaa_server_group_prios/" + url.PathEscape(p.SessionType)
}

// Update replaces the lists that are in Settings.
func (p *AaaServerGroupPrio) Update(c *Client) error {
	if p.SessionType == "" {
		return objectFail("Update", "Missing Required Value SessionType")
	}
	if err := validateSettings(aaaServerGroupPrioAttributes, p.Settings, "Update"); err != nil {
		return err
	}
	return applySettings(c, p.prioURL(c), aaaServerGroupPrioAttributes, p.Settings, nil, "Update")
}

// Get performs GET to retrieve the lists.
func (p *AaaServerGroupPrio) Get(c *Client) error {
	body, settings, err := getObject(c, p.prioURL(c), aaaServerGroupPrioAttributes)
	if err != nil {
		return err
	}
	p.AaaServerGroupPrioDetails = body
	p.Settings = settings
	return nil
}

// Aaa is the global AAA settings, which are the aaa attribute of the system.
// The Settings are the keys of the aaa map, for example radius_timeout or
// dot1x_auth_enable.
type Aaa struct {
	Settings map[string]interface{}
}

var aaaAttributes = attributeSpecs{
	"accounting_fail_through":                   {kind: attrBool},
	"authorization_fail_through":                {kind: attrBool},
	"fail_through":                              {kind: attrBool},
	"console_lockout_time":                      {kind: attrInt},
	"login_lockout_time":                        {kind: attrInt},
	"privilege_elevation":                       {kind: attrBool},
	"dot1x_auth_enable":                         {kind: attrBool},
	"dot1x_remote_auth_method":                  {kind: attrString, choices: []string{"eap-radius"}},
	"dot1x_radius_server_group":                 {kind: attrString},
	"mac_auth_enable":                           {kind: attrBool},
	"mac_auth_address_format":                   {kind: attrString, choices: []string{"no-delimiter", "single-dash", "multi-dash", "multi-colon", "no-delimiter-uppercase", "single-dash-uppercase", "multi-dash-uppercase", "multi-colon-uppercase"}},
	"mac_auth_radius_auth_method":               {kind: attrString, choices: []string{"chap", "pap"}},
	"mac_auth_radius_server_group":              {kind: attrString},
	"mac_auth_password":                         {kind: attrString},
	"portaccess_accounting_radius_server_group": {kind: attrString},
	"portaccess_local_accounting_enable":        {kind: attrBool},
	"radius_auth":                               {kind: attrString, choices: []string{"pap", "chap"}},
	"radius_retries":                            {kind: attrInt},
	"radius_timeout":                            {kind: attrInt},
	"radius_dns_query_interval":                 {kind: attrInt},
	"radius_dns_refresh_interval":               {kind: attrInt},
	"radius_keep_alive_idle_time":               {kind: attrInt},
	"radius_service_type_in_access_req":         {kind: attrBool},
	"radius_tracking_time_interval":             {kind: attrInt},
	"radius_tracking_user_name":                 {kind: attrString},
	"radius_tls_timeout":                        {kind: attrInt},
	"radius_tls_initial_connection_timeout":     {kind: attrInt},
	"status_server_message_interval":            {kind: attrInt},
	"tacacs_auth":                               {kind: attrString, choices: []string{"pap", "chap"}},
	"tacacs_timeout":                            {kind: attrInt},
	"tacacs_single_connection_disable":          {kind: attrBool},
	"tacacs_tracking_time_interval":             {kind: attrInt},
	"tacacs_tracking_user_name":                 {kind: attrString},
}

func (a *Aaa) systemURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system"
}

// Update applies the settings with PATCH, which only changes the keys it sends.
func (a *Aaa) Update(c *Client) error {
	if err := validateSettings(aaaAttributes, a.Settings, "Update"); err != nil {
		return err
	}
	return patchSettings(c, a.systemURL(c), "aaa", aaaAttributes, a.Settings, "Update")
}

// Get performs GET to retrieve the settings.
func (a *Aaa) Get(c *Client) error {
	settings, err := getAttributes(c, a.systemURL(c), "aaa", aaaAttributes)
	if err != nil {
		return err
	}
	a.Settings = settings
	return nil
}

// AaaAccounting is the AAA accounting attributes of a session type.
type AaaAccounting struct {
	// SessionType is port-access, the default.
	SessionType string
	Settings    map[string]interface{}

	AaaAccountingDetails map[string]interface{}

	materialized bool
	uri          string
}

var aaaAccountingAttributes = attributeSpecs{
	"accounting_mode":                {kind: attrString, choices: []string{"start-stop", "stop-only"}},
	"interim_update_enable":          {kind: attrBool},
	"interim_update_interval":        {kind: attrInt},
	"interim_update_onreauth_enable": {kind: attrBool},
}

func (a *AaaAccounting) sessionType() string {
	if a.SessionType == "" {
		return "port-access"
	}
	return a.SessionType
}

func (a *AaaAccounting) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/aaa_accounting_attributes"
}

func (a *AaaAccounting) accountingURL(c *Client) string {
	return a.collectionURL(c) + "/" + url.PathEscape(a.sessionType())
}

// Create performs POST to create the accounting attributes, then applies the settings.
func (a *AaaAccounting) Create(c *Client) error {
	if err := validateSettings(aaaAccountingAttributes, a.Settings, "Create"); err != nil {
		return err
	}
	a.uri = "/rest/" + c.Version + "/system/aaa_accounting_attributes/" + url.PathEscape(a.sessionType())
	err := createObject(c, a.collectionURL(c), a.accountingURL(c), map[string]interface{}{"session_type": a.sessionType()}, aaaAccountingAttributes, a.Settings, []string{"session_type"})
	if err != nil {
		return err
	}
	a.materialized = true
	return nil
}

// Update applies the settings.
func (a *AaaAccounting) Update(c *Client) error {
	if err := validateSettings(aaaAccountingAttributes, a.Settings, "Update"); err != nil {
		return err
	}
	return applySettings(c, a.accountingURL(c), aaaAccountingAttributes, a.Settings, []string{"session_type"}, "Update")
}

// Delete performs DELETE to remove the accounting attributes.
func (a *AaaAccounting) Delete(c *Client) error {
	if err := deleteObject(c, a.accountingURL(c)); err != nil {
		return err
	}
	a.materialized = false
	return nil
}

// Get performs GET to retrieve the accounting attributes.
func (a *AaaAccounting) Get(c *Client) error {
	a.uri = "/rest/" + c.Version + "/system/aaa_accounting_attributes/" + url.PathEscape(a.sessionType())
	body, settings, err := getObject(c, a.accountingURL(c), aaaAccountingAttributes)
	if err != nil {
		a.materialized = false
		return err
	}
	a.AaaAccountingDetails = body
	a.Settings = settings
	a.materialized = true
	return nil
}

// GetStatus returns True if the accounting attributes exist on Client object or False if not.
func (a *AaaAccounting) GetStatus() bool {
	return a.materialized
}

// GetURI returns URI of the accounting attributes.
func (a *AaaAccounting) GetURI() string {
	return a.uri
}
