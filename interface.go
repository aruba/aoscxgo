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
	Name             string                 `json:"name"`
	Description      string                 `json:"description"`
	AdminState       string                 `json:"admin"`
	Mtu              int                    `json:"mtu"`
	Autoneg          string                 `json:"autoneg"`
	Duplex           string                 `json:"duplex"`
	Speeds           []int                  `json:"speeds"`
	Routing          bool                   `json:"routing"`
	InterfaceDetails map[string]interface{} `json:"details"`
	materialized     bool                   `json:"materialized"`
	uri              string                 `json:"uri"`
}

// checkName validates if interface Name is valid or not
func checkName(name string) bool {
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

// checkSpeedValues validates the autoneg, duplex and speeds combination, with
// the same rules as the Ansible collection and pyaoscx.
func (i *Interface) checkSpeedValues() error {
	invalid := func(msg string) error {
		return &RequestError{
			StatusCode: msg,
			Err:        errors.New("Invalid Value Error"),
		}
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

	postMap["user_config"] = i.userConfig()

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

// Delete performs PUT to remove/default Interface configuration from the given Client object.
func (i *Interface) Delete(c *Client) error {
	base_uri := "system/interfaces"
	int_str := url.PathEscape(i.Name)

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

// GetStatus returns True if Interface exists on Client object or False if not.
func (i *Interface) GetStatus() bool {
	return i.materialized
}
