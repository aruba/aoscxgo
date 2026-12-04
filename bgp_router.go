package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// BgpRouter is a BGP router of a VRF, like the Ansible collection
// aoscx_bgp_router module and pyaoscx. Optional settings that are nil are not
// changed on the switch.
type BgpRouter struct {

	// Connection properties.
	Vrf string `json:"vrf"`
	Asn int    `json:"asn"`

	RouterID             string `json:"router_id"`
	MaximumPaths         *int   `json:"maximum_paths"`
	LogNeighborChanges   *bool  `json:"log_neighbor_changes"`
	FastExternalFallover *bool  `json:"fast_external_fallover"`
	DeterministicMed     *bool  `json:"deterministic_med"`
	AlwaysCompareMed     *bool  `json:"always_compare_med"`

	// Timers in seconds.
	KeepaliveTimer    *int `json:"keepalive"`
	HoldtimeTimer     *int `json:"holdtime"`
	ConnectRetryTimer *int `json:"connect-retry"`

	// Networks and Redistribute map an address family (ipv4-unicast or
	// ipv6-unicast) to its prefixes or route sources. A nil map is not
	// changed, an empty one removes everything.
	Networks     map[string][]string `json:"networks"`
	Redistribute map[string][]string `json:"redistribute"`

	BgpRouterDetails map[string]interface{} `json:"details"`

	materialized bool
	uri          string
}

func bgpPath(s string) string {
	return url.PathEscape(s)
}

func (b *BgpRouter) vrfName() string {
	if b.Vrf == "" {
		return "default"
	}
	return b.Vrf
}

func (b *BgpRouter) baseURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/vrfs/" + bgpPath(b.vrfName()) + "/bgp_routers"
}

func (b *BgpRouter) routerURL(c *Client) string {
	return b.baseURL(c) + "/" + strconv.Itoa(b.Asn)
}

func (b *BgpRouter) validate(operation string) error {
	if b.Asn < 1 {
		return &RequestError{
			StatusCode: "Missing Required Value Asn",
			Err:        errors.New(operation + " Error"),
		}
	}
	return nil
}

// Create performs POST to create the BGP router, then applies the optional settings.
func (b *BgpRouter) Create(c *Client) error {
	if err := b.validate("Create"); err != nil {
		return err
	}

	b.uri = "/rest/" + c.Version + "/system/vrfs/" + bgpPath(b.vrfName()) + "/bgp_routers/" + strconv.Itoa(b.Asn)

	body := map[string]interface{}{"asn": b.Asn}
	if b.RouterID != "" {
		body["router_id"] = b.RouterID
	}
	postBody, _ := json.Marshal(body)

	res := post(c, b.baseURL(c), bytes.NewBuffer(postBody))
	if res.Status != "201 Created" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Create Error"),
		}
	}

	b.materialized = true

	if err := b.Update(c); err != nil {
		// Do not leave a half configured router behind.
		delete(c, b.routerURL(c))
		b.materialized = false
		return err
	}

	return nil
}

// Update performs PUT with the current configuration of the router and the
// given settings. PATCH cannot be used because it only adds to the networks and
// redistribute lists.
func (b *BgpRouter) Update(c *Client) error {
	if err := b.validate("Update"); err != nil {
		return err
	}

	res, config := get(c, b.routerURL(c)+"?selector=configuration")
	if res.Status != "200 OK" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Update Error"),
		}
	}
	config = bgpStripLinks(config, "asn")

	if b.RouterID != "" {
		config["router_id"] = b.RouterID
	}
	if b.MaximumPaths != nil {
		config["maximum_paths"] = *b.MaximumPaths
	}
	bgpSetBool(config, "log_neighbor_changes", b.LogNeighborChanges)
	bgpSetBool(config, "fast_external_fallover", b.FastExternalFallover)
	bgpSetBool(config, "deterministic_med", b.DeterministicMed)
	bgpSetBool(config, "always_compare_med", b.AlwaysCompareMed)

	if b.KeepaliveTimer != nil || b.HoldtimeTimer != nil || b.ConnectRetryTimer != nil {
		timers, _ := config["timers"].(map[string]interface{})
		if timers == nil {
			timers = map[string]interface{}{}
		}
		if b.KeepaliveTimer != nil {
			timers["keepalive"] = *b.KeepaliveTimer
		}
		if b.HoldtimeTimer != nil {
			timers["holdtime"] = *b.HoldtimeTimer
		}
		if b.ConnectRetryTimer != nil {
			timers["connect-retry"] = *b.ConnectRetryTimer
		}
		config["timers"] = timers
	}

	if b.Networks != nil {
		config["networks"] = b.Networks
	}
	if b.Redistribute != nil {
		config["redistribute"] = b.Redistribute
	}

	putBody, _ := json.Marshal(config)
	res = put(c, b.routerURL(c), bytes.NewBuffer(putBody))
	if res.Status != "200 OK" && res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Update Error"),
		}
	}

	return nil
}

// Delete performs DELETE to remove the BGP router and its neighbors.
func (b *BgpRouter) Delete(c *Client) error {
	res := delete(c, b.routerURL(c))

	if res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Delete Error"),
		}
	}

	b.materialized = false

	return nil
}

// Get performs GET to retrieve the BGP router for the given Client object.
func (b *BgpRouter) Get(c *Client) error {
	b.uri = "/rest/" + c.Version + "/system/vrfs/" + bgpPath(b.vrfName()) + "/bgp_routers/" + strconv.Itoa(b.Asn)

	res, body := get(c, b.routerURL(c)+"?selector=configuration")
	if res.Status != "200 OK" {
		b.materialized = false
		return &RequestError{
			StatusCode: res.Status + b.routerURL(c),
			Err:        errors.New("Retrieval Error"),
		}
	}

	b.BgpRouterDetails = body
	b.materialized = true

	b.RouterID, _ = body["router_id"].(string)
	b.MaximumPaths = bgpIntPointer(body["maximum_paths"])
	b.LogNeighborChanges = bgpBoolPointer(body["log_neighbor_changes"])
	b.FastExternalFallover = bgpBoolPointer(body["fast_external_fallover"])
	b.DeterministicMed = bgpBoolPointer(body["deterministic_med"])
	b.AlwaysCompareMed = bgpBoolPointer(body["always_compare_med"])

	timers, _ := body["timers"].(map[string]interface{})
	b.KeepaliveTimer = bgpIntPointer(timers["keepalive"])
	b.HoldtimeTimer = bgpIntPointer(timers["holdtime"])
	b.ConnectRetryTimer = bgpIntPointer(timers["connect-retry"])

	b.Networks = bgpFamilyLists(body["networks"])
	b.Redistribute = bgpFamilyLists(body["redistribute"])

	return nil
}

// GetStatus returns True if the BGP router exists on Client object or False if not.
func (b *BgpRouter) GetStatus() bool {
	return b.materialized
}

// GetURI returns URI of the BGP router.
func (b *BgpRouter) GetURI() string {
	return b.uri
}

// bgpStripLinks returns a copy of a configuration selector answer
// without the "/rest/" links, which the switch refuses in a PUT body, and
// without the given keys.
func bgpStripLinks(config map[string]interface{}, skip ...string) map[string]interface{} {
	result := map[string]interface{}{}
	for key, value := range config {
		if link, ok := value.(string); ok && strings.HasPrefix(link, "/rest/") {
			continue
		}
		skipped := false
		for _, name := range skip {
			skipped = skipped || name == key
		}
		if !skipped {
			result[key] = value
		}
	}
	return result
}

func bgpStringList(value interface{}) []string {
	list := []string{}
	items, _ := value.([]interface{})
	for _, item := range items {
		if text, ok := item.(string); ok {
			list = append(list, text)
		}
	}
	return list
}

func bgpSetBool(config map[string]interface{}, key string, value *bool) {
	if value != nil {
		config[key] = *value
	}
}

func bgpIntPointer(value interface{}) *int {
	number, ok := value.(float64)
	if !ok {
		return nil
	}
	result := int(number)
	return &result
}

func bgpBoolPointer(value interface{}) *bool {
	flag, ok := value.(bool)
	if !ok {
		return nil
	}
	return &flag
}

// bgpFamilyLists converts the answer of the switch to a map of string lists,
// without the families that have no entries.
func bgpFamilyLists(value interface{}) map[string][]string {
	result := map[string][]string{}
	families, _ := value.(map[string]interface{})
	for family, list := range families {
		if items := bgpStringList(list); len(items) > 0 {
			result[family] = items
		}
	}
	return result
}
