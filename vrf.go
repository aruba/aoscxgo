package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

type Vrf struct {

	// Connection properties.
	Name string `json:"name"`
	Rd   string `json:"rd"`

	// EVPN route targets. A nil slice leaves the route targets unchanged,
	// an empty one removes them.
	EvpnImportRouteTargets []string `json:"evpn_import_route_targets"`
	EvpnExportRouteTargets []string `json:"evpn_export_route_targets"`

	VrfDetails map[string]interface{} `json:"details"`

	materialized bool
	uri          string
}

// Create performs POST to create VRF configuration on the given Client object.
func (v *Vrf) Create(c *Client) error {
	base_uri := "system/vrfs"
	url := "https://" + c.Hostname + "/rest/" + c.Version + "/" + base_uri
	v.uri = "/rest/" + c.Version + "/" + base_uri + "/" + pathEscape(v.Name)

	if v.Name == "" {
		return &RequestError{
			StatusCode: "Missing Required Value Name",
			Err:        errors.New("Create Error"),
		}
	}

	postMap := map[string]interface{}{
		"name": v.Name,
	}

	if v.Rd != "" {
		postMap["rd"] = v.Rd
	}

	postBody, _ := json.Marshal(postMap)

	res := post(c, url, bytes.NewBuffer(postBody))

	if res.Status != "201 Created" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Create Error"),
		}
	}

	v.materialized = true

	if v.EvpnImportRouteTargets != nil || v.EvpnExportRouteTargets != nil {
		return v.Update(c)
	}

	return nil
}

// Update performs PATCH to update VRF configuration on the given Client object.
func (v *Vrf) Update(c *Client) error {
	base_uri := "system/vrfs"
	url := "https://" + c.Hostname + "/rest/" + c.Version + "/" + base_uri + "/" + pathEscape(v.Name)

	if v.Name == "" {
		return &RequestError{
			StatusCode: "Missing Required Value Name",
			Err:        errors.New("Update Error"),
		}
	}

	// PATCH only adds route targets to the lists, so they are replaced with
	// a PUT of the whole configuration.
	if v.EvpnImportRouteTargets != nil || v.EvpnExportRouteTargets != nil {
		return v.replaceRouteTargets(c, url)
	}

	patchMap := map[string]interface{}{}

	if v.Rd != "" {
		patchMap["rd"] = v.Rd
	}

	// The switch rejects an empty PATCH.
	if len(patchMap) == 0 {
		return nil
	}

	patchBody, _ := json.Marshal(patchMap)

	res := patch(c, url, bytes.NewBuffer(patchBody))

	if res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Update Error"),
		}
	}

	return nil
}

// replaceRouteTargets performs PUT with the current VRF configuration, in which
// the EVPN route targets that are set on the object are replaced.
func (v *Vrf) replaceRouteTargets(c *Client, url string) error {
	res, config := get(c, url+"?selector=configuration")

	if res.Status != "200 OK" {
		return &RequestError{
			StatusCode: res.Status + url,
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
	config = body

	if v.Rd != "" {
		config["rd"] = v.Rd
	}
	if v.EvpnImportRouteTargets != nil {
		config["evpn_import_route_targets"] = v.EvpnImportRouteTargets
	}
	if v.EvpnExportRouteTargets != nil {
		config["evpn_export_route_targets"] = v.EvpnExportRouteTargets
	}

	putBody, _ := json.Marshal(config)

	res = put(c, url, bytes.NewBuffer(putBody))

	if res.Status != "200 OK" && res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Update Error"),
		}
	}

	return nil
}

// Delete performs DELETE to remove VRF configuration from the given Client object.
func (v *Vrf) Delete(c *Client) error {
	base_uri := "system/vrfs"
	url := "https://" + c.Hostname + "/rest/" + c.Version + "/" + base_uri + "/" + pathEscape(v.Name)

	res := delete(c, url)

	if res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Delete Error"),
		}
	}

	v.materialized = false

	return nil
}

// Get performs GET to retrieve VRF configuration for the given Client object.
func (v *Vrf) Get(c *Client) error {
	base_uri := "system/vrfs"
	v.uri = "/rest/" + c.Version + "/" + base_uri + "/" + pathEscape(v.Name)

	url := "https://" + c.Hostname + "/rest/" + c.Version + "/" + base_uri + "/" + pathEscape(v.Name)

	res, body := get(c, url)

	if res.Status != "200 OK" {
		v.materialized = false
		return &RequestError{
			StatusCode: res.Status + url,
			Err:        errors.New("Retrieval Error"),
		}
	}

	if v.VrfDetails == nil {
		v.VrfDetails = map[string]interface{}{}
	}

	for key, value := range body {
		v.VrfDetails[key] = value
	}

	if name, ok := body["name"].(string); ok {
		v.Name = name
	}
	// The switch reports a null rd when none is configured.
	v.Rd, _ = body["rd"].(string)

	v.EvpnImportRouteTargets = stringList(body["evpn_import_route_targets"])
	v.EvpnExportRouteTargets = stringList(body["evpn_export_route_targets"])

	v.materialized = true

	return nil
}

// GetStatus returns True if VRF exists on Client object or False if not.
func (v *Vrf) GetStatus() bool {
	return v.materialized
}

// GetURI returns URI of VRF.
func (v *Vrf) GetURI() string {
	return v.uri
}

// stringList converts a JSON list to a non-nil list of strings.
func stringList(value interface{}) []string {
	list := []string{}
	items, _ := value.([]interface{})
	for _, item := range items {
		if text, ok := item.(string); ok {
			list = append(list, text)
		}
	}
	return list
}

func pathEscape(s string) string {
	return url.PathEscape(s)
}
