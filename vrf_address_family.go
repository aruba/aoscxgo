package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
)

// VrfAddressFamily holds the route targets of an IPv4 or IPv6 unicast address
// family of a VRF. The address family is one of ipv4_unicast and ipv6_unicast.
type VrfAddressFamily struct {

	// Connection properties.
	Vrf                string   `json:"vrf"`
	AddressFamily      string   `json:"address_family"`
	ImportRouteTargets []string `json:"import_route_targets"`
	ExportRouteTargets []string `json:"export_route_targets"`

	materialized bool
	uri          string
}

func (f *VrfAddressFamily) baseURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/vrfs/" + pathEscape(f.Vrf) + "/vrf_address_families"
}

func (f *VrfAddressFamily) body() []byte {
	imports, exports := f.ImportRouteTargets, f.ExportRouteTargets
	if imports == nil {
		imports = []string{}
	}
	if exports == nil {
		exports = []string{}
	}
	body, _ := json.Marshal(map[string]interface{}{
		"import_route_targets": imports,
		"export_route_targets": exports,
	})
	return body
}

func (f *VrfAddressFamily) check(operation string) error {
	if f.Vrf == "" || f.AddressFamily == "" {
		return &RequestError{
			StatusCode: "Missing Required Values Vrf & AddressFamily",
			Err:        errors.New(operation + " Error"),
		}
	}
	if f.AddressFamily != "ipv4_unicast" && f.AddressFamily != "ipv6_unicast" {
		return &RequestError{
			StatusCode: "AddressFamily must be ipv4_unicast or ipv6_unicast",
			Err:        errors.New(operation + " Error"),
		}
	}
	return nil
}

// Create performs POST to create the address family of the VRF.
func (f *VrfAddressFamily) Create(c *Client) error {
	if err := f.check("Create"); err != nil {
		return err
	}
	f.uri = "/rest/" + c.Version + "/system/vrfs/" + pathEscape(f.Vrf) + "/vrf_address_families/" + f.AddressFamily

	var post_body map[string]interface{}
	json.Unmarshal(f.body(), &post_body)
	post_body["address_family"] = f.AddressFamily
	postBody, _ := json.Marshal(post_body)

	res := post(c, f.baseURL(c), bytes.NewBuffer(postBody))

	if res.Status != "201 Created" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Create Error"),
		}
	}

	f.materialized = true

	return nil
}

// Update performs PUT to replace the route targets of the address family.
func (f *VrfAddressFamily) Update(c *Client) error {
	if err := f.check("Update"); err != nil {
		return err
	}

	res := put(c, f.baseURL(c)+"/"+f.AddressFamily, bytes.NewBuffer(f.body()))

	if res.Status != "200 OK" && res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Update Error"),
		}
	}

	return nil
}

// Delete performs DELETE to remove the address family from the VRF.
func (f *VrfAddressFamily) Delete(c *Client) error {
	if err := f.check("Delete"); err != nil {
		return err
	}

	res := delete(c, f.baseURL(c)+"/"+f.AddressFamily)

	if res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Delete Error"),
		}
	}

	f.materialized = false

	return nil
}

// Get performs GET to retrieve the address family of the VRF.
func (f *VrfAddressFamily) Get(c *Client) error {
	if err := f.check("Retrieval"); err != nil {
		return err
	}
	f.uri = "/rest/" + c.Version + "/system/vrfs/" + pathEscape(f.Vrf) + "/vrf_address_families/" + f.AddressFamily

	// The switch answers for a family that does not exist with the route
	// targets of the other unicast family, so the collection is checked first.
	collection_res, families := get(c, f.baseURL(c))
	if collection_res.Status != "200 OK" {
		f.materialized = false
		return &RequestError{
			StatusCode: collection_res.Status + f.baseURL(c),
			Err:        errors.New("Retrieval Error"),
		}
	}
	if _, found := families[f.AddressFamily]; !found {
		f.materialized = false
		return &RequestError{
			StatusCode: "404 Not Found" + f.baseURL(c),
			Err:        errors.New("Retrieval Error"),
		}
	}

	url := f.baseURL(c) + "/" + f.AddressFamily
	res, body := get(c, url)

	if res.Status != "200 OK" {
		f.materialized = false
		return &RequestError{
			StatusCode: res.Status + url,
			Err:        errors.New("Retrieval Error"),
		}
	}

	f.ImportRouteTargets = stringList(body["import_route_targets"])
	f.ExportRouteTargets = stringList(body["export_route_targets"])
	f.materialized = true

	return nil
}

// GetStatus returns True if the address family exists on the VRF or False if not.
func (f *VrfAddressFamily) GetStatus() bool {
	return f.materialized
}

// GetURI returns URI of the address family.
func (f *VrfAddressFamily) GetURI() string {
	return f.uri
}
