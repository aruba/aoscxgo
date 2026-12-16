package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
)

var lagName = regexp.MustCompile(`^lag[0-9]+$`)

// Lag is a link aggregation interface (lag1, lag256, ...). Members are
// physical interfaces, listed by name. To configure the VLANs or the IP
// addresses of a LAG, use L2Interface or L3Interface with the LAG name.
type Lag struct {

	// Connection properties.
	Name        string   `json:"name"`
	Description string   `json:"description"`
	AdminState  string   `json:"admin_state"`
	Interfaces  []string `json:"interfaces"` // nil leaves the members unchanged on Update
	LacpMode    string   `json:"lacp_mode"`  // active, passive or disabled
	LacpRate    string   `json:"lacp_rate"`  // slow or fast

	// MCLAG options. A nil pointer leaves the value unchanged.
	MultiChassis       *bool `json:"multi_chassis"`
	LacpFallback       *bool `json:"lacp_fallback"`
	StaticMultiChassis bool  `json:"static_multi_chassis"` // only used on Create

	LagDetails   map[string]interface{} `json:"details"`
	materialized bool
	uri          string
}

func (l *Lag) url(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/interfaces/" + pathEscape(l.Name)
}

func lagValue(value string, options ...string) bool {
	for _, option := range options {
		if value == option {
			return true
		}
	}
	return false
}

func lagBool(value bool) *bool {
	return &value
}

func memberURIs(c *Client, names []string) []string {
	uris := []string{}
	for _, name := range names {
		uris = append(uris, "/rest/"+c.Version+"/system/interfaces/"+pathEscape(name))
	}
	return uris
}

func (l *Lag) check(operation string) error {
	if !lagName.MatchString(l.Name) {
		return &RequestError{
			StatusCode: "Name must be lag followed by the LAG ID, for example lag1",
			Err:        errors.New(operation + " Error"),
		}
	}
	if l.LacpMode != "" && !lagValue(l.LacpMode, "active", "passive", "disabled") {
		return &RequestError{
			StatusCode: "lacp_mode must be one of: active, passive, disabled",
			Err:        errors.New(operation + " Error"),
		}
	}
	if l.LacpRate != "" && !lagValue(l.LacpRate, "slow", "fast") {
		return &RequestError{
			StatusCode: "lacp_rate must be one of: slow, fast",
			Err:        errors.New(operation + " Error"),
		}
	}
	if l.MultiChassis != nil && *l.MultiChassis && l.LacpMode != "" {
		return &RequestError{
			StatusCode: "LacpMode cannot be set on a multi-chassis LAG",
			Err:        errors.New(operation + " Error"),
		}
	}
	return nil
}

// Create performs POST to create the LAG on the given Client object.
func (l *Lag) Create(c *Client) error {
	if err := l.check("Create"); err != nil {
		return err
	}
	l.uri = "/rest/" + c.Version + "/system/interfaces/" + pathEscape(l.Name)

	multi_chassis := l.MultiChassis != nil && *l.MultiChassis

	other_config := map[string]interface{}{"mclag_enabled": multi_chassis}
	if l.LacpRate != "" {
		other_config["lacp-time"] = l.LacpRate
	}
	if l.LacpFallback != nil && *l.LacpFallback {
		if multi_chassis {
			other_config["lacp-fallback"] = true
		} else {
			other_config["lacp-fallback-static"] = true
		}
	}

	postMap := map[string]interface{}{
		"name":         l.Name,
		"type":         "lag",
		"routing":      false,
		"other_config": other_config,
		"interfaces":   memberURIs(c, l.Interfaces),
	}
	if l.AdminState != "" {
		postMap["admin"] = l.AdminState
	}
	if l.Description != "" {
		postMap["description"] = l.Description
	}
	if multi_chassis {
		// An MCLAG is a L2 interface, it is active unless it is static.
		postMap["vlan_mode"] = "access"
		postMap["vlan_tag"] = "/rest/" + c.Version + "/system/vlans/1"
		if !l.StaticMultiChassis {
			postMap["lacp"] = "active"
		}
	} else if l.LacpMode != "" {
		postMap["lacp"] = l.LacpMode
	}

	postBody, _ := json.Marshal(postMap)

	res := post(c, "https://"+c.Hostname+"/rest/"+c.Version+"/system/interfaces", bytes.NewBuffer(postBody))

	if res.Status != "201 Created" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Create Error"),
		}
	}

	l.materialized = true

	return nil
}

// Update performs PUT with the current configuration of the LAG in which the
// values set on the object are replaced. PATCH is not used because it can only
// add members to the LAG, not remove them.
func (l *Lag) Update(c *Client) error {
	if err := l.check("Update"); err != nil {
		return err
	}
	url := l.url(c)

	res, config := get(c, url+"?selector=configuration")

	if res.Status != "200 OK" {
		return &RequestError{
			StatusCode: res.Status + url,
			Err:        errors.New("Update Error"),
		}
	}

	other_config, _ := config["other_config"].(map[string]interface{})
	multi_chassis := other_config["mclag_enabled"] == true

	if l.MultiChassis != nil && *l.MultiChassis != multi_chassis {
		return &RequestError{
			StatusCode: "A LAG cannot be changed to or from a multi-chassis LAG, delete it first",
			Err:        errors.New("Update Error"),
		}
	}
	if multi_chassis && l.LacpMode != "" {
		return &RequestError{
			StatusCode: "LacpMode cannot be set on a multi-chassis LAG",
			Err:        errors.New("Update Error"),
		}
	}

	// Sub-resources are returned as links and are not part of the PUT body.
	// The package-level delete helper hides the builtin, so a new map is built.
	body := map[string]interface{}{}
	for key, value := range config {
		if link, ok := value.(string); ok && strings.HasPrefix(link, "/rest/") {
			continue
		}
		if key == "name" || key == "type" {
			continue
		}
		body[key] = value
	}

	members := map[string]interface{}{}
	if current, ok := config["interfaces"].(map[string]interface{}); ok {
		members = current
	}
	uris := []string{}
	for _, uri := range members {
		uris = append(uris, uri.(string))
	}
	sort.Strings(uris)
	if l.Interfaces != nil {
		uris = memberURIs(c, l.Interfaces)
	}
	body["interfaces"] = uris

	updated := map[string]interface{}{}
	for key, value := range other_config {
		updated[key] = value
	}
	if l.LacpRate != "" {
		updated["lacp-time"] = l.LacpRate
	}
	if l.LacpFallback != nil {
		key := "lacp-fallback-static"
		if multi_chassis {
			key = "lacp-fallback"
		}
		if *l.LacpFallback {
			updated[key] = true
		} else {
			without := map[string]interface{}{}
			for name, value := range updated {
				if name != key {
					without[name] = value
				}
			}
			updated = without
		}
	}
	body["other_config"] = updated

	if l.LacpMode != "" {
		body["lacp"] = l.LacpMode
	}
	if l.AdminState != "" {
		body["admin"] = l.AdminState
	}
	if l.Description != "" {
		body["description"] = l.Description
	}

	putBody, _ := json.Marshal(body)

	res = put(c, url, bytes.NewBuffer(putBody))

	if res.Status != "200 OK" && res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Update Error"),
		}
	}

	return nil
}

// Delete performs DELETE to remove the LAG from the given Client object.
func (l *Lag) Delete(c *Client) error {
	res := delete(c, l.url(c))

	if res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Delete Error"),
		}
	}

	l.materialized = false

	return nil
}

// Get performs GET to retrieve the LAG configuration for the given Client object.
func (l *Lag) Get(c *Client) error {
	url := l.url(c)
	l.uri = "/rest/" + c.Version + "/system/interfaces/" + pathEscape(l.Name)

	res, body := get(c, url+"?depth=1")

	if res.Status != "200 OK" || body["type"] != "lag" {
		l.materialized = false
		return &RequestError{
			StatusCode: res.Status + url,
			Err:        errors.New("Retrieval Error"),
		}
	}

	l.LagDetails = body

	l.Description, _ = body["description"].(string)
	l.AdminState, _ = body["admin"].(string)

	l.Interfaces = []string{}
	if members, ok := body["interfaces"].(map[string]interface{}); ok {
		for name := range members {
			l.Interfaces = append(l.Interfaces, name)
		}
		sort.Strings(l.Interfaces)
	}

	l.LacpMode = "disabled"
	if mode, ok := body["lacp"].(string); ok && mode != "" {
		l.LacpMode = mode
	}

	other_config, _ := body["other_config"].(map[string]interface{})
	l.LacpRate, _ = other_config["lacp-time"].(string)
	if l.LacpRate == "" {
		l.LacpRate = "slow"
	}
	multi_chassis := other_config["mclag_enabled"] == true
	l.MultiChassis = lagBool(multi_chassis)
	l.StaticMultiChassis = multi_chassis && l.LacpMode == "disabled"
	fallback := other_config["lacp-fallback-static"] == true
	if multi_chassis {
		fallback = other_config["lacp-fallback"] == true
	}
	l.LacpFallback = lagBool(fallback)

	l.materialized = true

	return nil
}

// GetStatus returns True if the LAG exists on the Client object or False if not.
func (l *Lag) GetStatus() bool {
	return l.materialized
}

// GetURI returns URI of the LAG.
func (l *Lag) GetURI() string {
	return l.uri
}
