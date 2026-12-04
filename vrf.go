package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
)

type Vrf struct {

	// Connection properties.
	Name       string                 `json:"name"`
	Rd         string                 `json:"rd"`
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

	patchMap := map[string]interface{}{}

	if v.Rd != "" {
		patchMap["rd"] = v.Rd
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

func pathEscape(s string) string {
	return url.PathEscape(s)
}
