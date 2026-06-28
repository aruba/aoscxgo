package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
)

type Vrf struct {

	// Connection properties.
	Name         string                 `json:"name"`
	Type         string                 `json:"type"`
	Rd           string                 `json:"rd"`
	VrfDetails   map[string]interface{} `json:"details"`
	materialized bool                   `json:"materialized"`
	uri          string                 `json:"uri"`
}

// Create performs POST to create VRF configuration on the given Client object.
func (v *Vrf) Create(c *Client) error {
	base_uri := "system/vrfs"

	if v.Name == "" {
		return &RequestError{
			StatusCode: "Missing Required Value Name",
			Err:        errors.New("Create Error"),
		}
	}

	vrf_name := url.PathEscape(v.Name)
	url_str := "https://" + c.Hostname + "/rest/" + c.Version + "/" + base_uri
	v.uri = "/rest/" + c.Version + "/" + base_uri + "/" + vrf_name

	postMap := map[string]interface{}{
		"name": v.Name,
		"type": "user", //default value
	}

	if v.Type != "" {
		postMap["type"] = v.Type
	}
	if v.Rd != "" {
		postMap["rd"] = v.Rd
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

	v.materialized = true

	return nil
}

// Update performs PATCH to update VRF configuration on the given Client object.
func (v *Vrf) Update(c *Client) error {
	base_uri := "system/vrfs"

	if v.Name == "" {
		return &RequestError{
			StatusCode: "Missing Required Value Name",
			Err:        errors.New("Update Error"),
		}
	}

	vrf_name := url.PathEscape(v.Name)
	url_str := "https://" + c.Hostname + "/rest/" + c.Version + "/" + base_uri + "/" + vrf_name

	patchMap := map[string]interface{}{}

	if v.Rd != "" {
		patchMap["rd"] = v.Rd
	}

	patchBody, _ := json.Marshal(patchMap)

	json_body := bytes.NewBuffer(patchBody)

	res := patch(c, url_str, json_body)

	if res.Status != "204 No Content" {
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

	vrf_name := url.PathEscape(v.Name)
	url_str := "https://" + c.Hostname + "/rest/" + c.Version + "/" + base_uri + "/" + vrf_name

	res := delete(c, url_str)

	if res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Delete Error"),
		}
	}

	return nil
}

// Get performs GET to retrieve VRF configuration for the given Client object.
func (v *Vrf) Get(c *Client) error {
	base_uri := "system/vrfs"
	vrf_name := url.PathEscape(v.Name)
	v.uri = "/rest/" + c.Version + "/" + base_uri + "/" + vrf_name

	url_str := "https://" + c.Hostname + "/rest/" + c.Version + "/" + base_uri + "/" + vrf_name

	res, body := get(c, url_str)

	if res.Status != "200 OK" {
		v.materialized = false
		return &RequestError{
			StatusCode: res.Status + url_str,
			Err:        errors.New("Retrieval Error"),
		}
	}

	if v.VrfDetails == nil {
		v.VrfDetails = map[string]interface{}{}
	}

	for key, value := range body {
		v.VrfDetails[key] = value
		if key == "name" && value != nil {
			v.Name = value.(string)
		}
		if key == "type" && value != nil {
			v.Type = value.(string)
		}
		if key == "rd" && value != nil {
			v.Rd = value.(string)
		}
	}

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
