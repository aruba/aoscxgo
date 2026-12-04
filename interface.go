package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type Interface struct {

	// Connection properties.
	Name        string `json:"name"`
	Description string `json:"description"`
	AdminState  string `json:"admin"`
	Mtu         int    `json:"mtu"`
	Autoneg     string `json:"autoneg"`
	Duplex      string `json:"duplex"`
	Speeds      []int  `json:"speeds"`
	Routing     bool   `json:"routing"`
	// Optional attributes. Booleans are pointers so that "not set" can be
	// told apart from false; numbers and strings are sent when not empty.
	Eee               *bool                  `json:"eee"`
	ErrorControl      string                 `json:"error_control"`
	SpeedDownshift    *bool                  `json:"speed_downshift"`
	UdldEnable        *bool                  `json:"udld_enable"`
	UdldInterval      int                    `json:"udld_interval"`
	UdldRetries       int                    `json:"udld_retries"`
	LoopProtectEnable *bool                  `json:"loop_protect_enable"`
	LoopProtectAction string                 `json:"loop_protect_action"`
	UrpfCheck         string                 `json:"urpf_check"`
	IpMtu             int                    `json:"ip_mtu"`
	SflowEnabled      *bool                  `json:"sflow_enabled"`
	InterfaceDetails  map[string]interface{} `json:"details"`
	materialized      bool                   `json:"materialized"`
	uri               string                 `json:"uri"`
}

var loopbackName = regexp.MustCompile(`^loopback\d+$`)

// isLoopback returns true if the name is the one of a loopback interface.
func isLoopback(name string) bool {
	return loopbackName.MatchString(name)
}

// checkName validates if interface Name is valid or not
func checkName(name string) bool {
	if isLoopback(name) {
		return true
	}
	re := "\\d+/\\d+/\\d+"

	found, err := regexp.MatchString(re, name)

	if found && err == nil {
		return true
	}
	return false
}

// checkValues validates if interface Name and AdminState are valid or not
func (i *Interface) checkValues() error {
	if !checkName(i.Name) {
		return &RequestError{
			StatusCode: "Invalid Required Value: Name",
			Err:        errors.New("Create Error"),
		}
	}

	status_str := "Invalid Required Value: AdminState - valid options are 'up' or 'down' received: " + i.AdminState

	if i.AdminState != "down" && i.AdminState != "up" {
		return &RequestError{
			StatusCode: status_str,
			Err:        errors.New("Create Error"),
		}
	}
	return nil
}

func inList(value string, options ...string) bool {
	for _, option := range options {
		if value == option {
			return true
		}
	}
	return false
}

// checkSpeedValues validates the autoneg, duplex and speeds combination, with
// the same rules as the Ansible collection and pyaoscx.
func (i *Interface) checkSpeedValues() error {
	invalid := func(msg string) error {
		return &RequestError{
			StatusCode: msg,
			Err:        errors.New("Invalid Value Error"),
		}
	}

	if i.ErrorControl != "" && !inList(i.ErrorControl, "auto", "none", "base-r-fec", "rs-fec") {
		return invalid("Invalid Value: ErrorControl - valid options are 'auto', 'none', 'base-r-fec' or 'rs-fec' received: " + i.ErrorControl)
	}
	if i.LoopProtectAction != "" && !inList(i.LoopProtectAction, "do-not-disable", "tx-disable", "tx-rx-disable") {
		return invalid("Invalid Value: LoopProtectAction - valid options are 'do-not-disable', 'tx-disable' or 'tx-rx-disable' received: " + i.LoopProtectAction)
	}
	if i.UrpfCheck != "" && !inList(i.UrpfCheck, "disable", "loose", "strict") {
		return invalid("Invalid Value: UrpfCheck - valid options are 'disable', 'loose' or 'strict' received: " + i.UrpfCheck)
	}
	if i.Autoneg != "" && i.Autoneg != "on" && i.Autoneg != "off" {
		return invalid("Invalid Value: Autoneg - valid options are 'on' or 'off' received: " + i.Autoneg)
	}
	if i.Duplex != "" && i.Duplex != "full" && i.Duplex != "half" {
		return invalid("Invalid Value: Duplex - valid options are 'full' or 'half' received: " + i.Duplex)
	}
	if i.Autoneg == "on" && i.Duplex != "" {
		return invalid("Invalid Value: Duplex must not be specified when Autoneg is 'on'")
	}
	if i.Autoneg == "off" && (i.Duplex == "" || len(i.Speeds) == 0) {
		return invalid("Invalid Value: Duplex and Speeds are required when Autoneg is 'off'")
	}
	if i.Duplex != "" && len(i.Speeds) != 1 {
		return invalid("Invalid Value: only a single speed can be specified with Duplex")
	}
	return nil
}

// userConfig builds the user_config object sent to the switch. Optional
// attributes are only included when they are set.
func (i *Interface) userConfig() map[string]interface{} {
	user_config := map[string]interface{}{
		"admin": i.AdminState,
	}
	if i.Mtu > 0 {
		user_config["mtu"] = i.Mtu
	}
	if i.Eee != nil {
		user_config["eee"] = *i.Eee
	}
	if i.ErrorControl != "" {
		user_config["error_control"] = i.ErrorControl
	}
	if i.SpeedDownshift != nil {
		user_config["speed_downshift"] = *i.SpeedDownshift
	}
	if i.Autoneg != "" {
		user_config["autoneg"] = i.Autoneg
	}
	if i.Duplex != "" {
		user_config["duplex"] = i.Duplex
	}
	if len(i.Speeds) > 0 {
		speeds := make([]string, len(i.Speeds))
		for n, speed := range i.Speeds {
			speeds[n] = strconv.Itoa(speed)
		}
		user_config["speeds"] = strings.Join(speeds, ",")
	}
	return user_config
}

// addOptions adds the optional attributes that are set to the given request
// body: the top-level ones, and sFlow, which lives in other_config.
func (i *Interface) addOptions(body map[string]interface{}) {
	if i.UdldEnable != nil {
		body["udld_enable"] = *i.UdldEnable
	}
	if i.UdldInterval > 0 {
		body["udld_interval"] = i.UdldInterval
	}
	if i.UdldRetries > 0 {
		body["udld_retries"] = i.UdldRetries
	}
	if i.LoopProtectEnable != nil {
		body["loop_protect_enable"] = *i.LoopProtectEnable
	}
	if i.LoopProtectAction != "" {
		body["loop_protect_action"] = i.LoopProtectAction
	}
	if i.UrpfCheck != "" {
		body["urpf_check"] = i.UrpfCheck
	}
	if i.IpMtu > 0 {
		body["ip_mtu"] = i.IpMtu
	}
	if i.SflowEnabled != nil {
		// Keep the other_config keys already present on the switch.
		other_config := map[string]interface{}{}
		if current, ok := i.InterfaceDetails["other_config"].(map[string]interface{}); ok {
			for key, value := range current {
				other_config[key] = value
			}
		}
		other_config["sflow-enabled"] = *i.SflowEnabled
		body["other_config"] = other_config
	}
}

// Create performs POST to create Interface configuration on the given Client object.
func (i *Interface) Create(c *Client) error {
	base_uri := "system/interfaces"
	url_str := "https://" + c.Hostname + "/rest/" + c.Version + "/" + base_uri

	int_str := url.PathEscape(i.Name)

	i.uri = "/rest/" + c.Version + "/" + base_uri + "/" + int_str

	err := i.checkValues()
	if err != nil {
		return err

	}

	if err := i.checkSpeedValues(); err != nil {
		return err
	}

	postMap := map[string]interface{}{
		"name":        i.Name,
		"description": i.Description,
		"admin":       i.AdminState,
	}

	if isLoopback(i.Name) {
		// A loopback interface is a logical interface that must be created
		// with its type.
		postMap["type"] = "loopback"
	} else {
		postMap["user_config"] = i.userConfig()
		i.addOptions(postMap)
	}

	postBody, _ := json.Marshal(postMap)

	json_body := bytes.NewBuffer(postBody)

	res := post(c, url_str, json_body)

	if res.Status != "201 Created" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Create Error"),
		}
	}

	i.materialized = true

	return nil
}

// Update performs PATCH to update Interface configuration on the given Client object.
func (i *Interface) Update(c *Client) error {
	base_uri := "system/interfaces"
	err := i.checkValues()
	if err != nil {
		return err

	}

	if err := i.checkSpeedValues(); err != nil {
		return err
	}

	int_str := url.PathEscape(i.Name)

	url := "https://" + c.Hostname + "/rest/" + c.Version + "/" + base_uri + "/" + int_str

	patchMap := map[string]interface{}{
		"description": i.Description,
		"admin":       i.AdminState,
	}

	patchMap["user_config"] = i.userConfig()
	i.addOptions(patchMap)

	patchBody, _ := json.Marshal(patchMap)

	json_body := bytes.NewBuffer(patchBody)

	res := patch(c, url, json_body)

	if res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Update Error"),
		}
	}

	return nil
}

// Delete performs PUT to remove/default Interface configuration from the given
// Client object. A loopback interface is deleted with DELETE.
func (i *Interface) Delete(c *Client) error {
	base_uri := "system/interfaces"
	int_str := url.PathEscape(i.Name)

	if isLoopback(i.Name) {
		res := delete(c, "https://"+c.Hostname+"/rest/"+c.Version+"/"+base_uri+"/"+int_str)
		if res.Status != "204 No Content" {
			return &RequestError{
				StatusCode: res.Status,
				Err:        errors.New("Delete Error"),
			}
		}
		i.materialized = false
		return nil
	}

	putMap := map[string]interface{}{}

	putBody, _ := json.Marshal(putMap)

	json_body := bytes.NewBuffer(putBody)

	url := "https://" + c.Hostname + "/rest/" + c.Version + "/" + base_uri + "/" + int_str
	//res := delete(c,  url)

	//need logic for handling interfaces between platforms

	res := put(c, url, json_body)

	if res.Status != "204 No Content" && res.Status != "200 OK" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Delete Error"),
		}
	}

	return nil
}

// Get performs GET to retrieve Interface configuration from the given Client object.
func (i *Interface) Get(c *Client) error {
	base_uri := "system/interfaces"
	int_str := url.PathEscape(i.Name)

	url := "https://" + c.Hostname + "/rest/" + c.Version + "/" + base_uri + "/" + int_str + ""

	res, body := get(c, url)

	if res.Status != "200 OK" {
		i.materialized = false
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Retrieval Error"),
		}
	}

	if i.InterfaceDetails == nil {
		i.InterfaceDetails = map[string]interface{}{}
	}

	for key, value := range body {
		i.InterfaceDetails[key] = value
		if key == "description" && value != nil {
			i.Description = value.(string)
		}

		if key == "admin" && value != nil {
			i.AdminState = value.(string)
		}

		switch key {
		case "udld_enable":
			i.UdldEnable = boolPointer(value)
		case "loop_protect_enable":
			i.LoopProtectEnable = boolPointer(value)
		case "udld_interval":
			if number, ok := value.(float64); ok {
				i.UdldInterval = int(number)
			}
		case "udld_retries":
			if number, ok := value.(float64); ok {
				i.UdldRetries = int(number)
			}
		case "ip_mtu":
			if number, ok := value.(float64); ok {
				i.IpMtu = int(number)
			}
		case "loop_protect_action":
			i.LoopProtectAction, _ = value.(string)
		case "urpf_check":
			i.UrpfCheck, _ = value.(string)
		case "other_config":
			if other_config, ok := value.(map[string]interface{}); ok {
				i.SflowEnabled = boolPointer(other_config["sflow-enabled"])
			}
		}

		if key == "routing" && value != nil {
			if routing, ok := value.(bool); ok {
				i.Routing = routing
			}
		}

		if key == "user_config" && value != nil {
			if user_config, ok := value.(map[string]interface{}); ok {
				if mtu, ok := user_config["mtu"].(float64); ok {
					i.Mtu = int(mtu)
				}
				i.Eee = boolPointer(user_config["eee"])
				i.SpeedDownshift = boolPointer(user_config["speed_downshift"])
				i.ErrorControl, _ = user_config["error_control"].(string)
				if autoneg, ok := user_config["autoneg"].(string); ok {
					i.Autoneg = autoneg
				}
				if duplex, ok := user_config["duplex"].(string); ok {
					i.Duplex = duplex
				}
				if speeds, ok := user_config["speeds"].(string); ok && speeds != "" {
					i.Speeds = nil
					for _, speed := range strings.Split(speeds, ",") {
						if value, err := strconv.Atoi(speed); err == nil {
							i.Speeds = append(i.Speeds, value)
						}
					}
				}
			}
		}

	}

	i.materialized = true

	return nil
}

// boolPointer returns a pointer to the value when it is a boolean, nil otherwise.
func boolPointer(value interface{}) *bool {
	if b, ok := value.(bool); ok {
		return &b
	}
	return nil
}

// GetStatus returns True if Interface exists on Client object or False if not.
func (i *Interface) GetStatus() bool {
	return i.materialized
}
