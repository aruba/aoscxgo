package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"

	"golang.org/x/exp/slices"
)

var bgpSendCommunities = []string{"both", "extended", "standard", "none"}

// BgpNeighbor is a BGP neighbor of a BGP router, like the Ansible collection
// aoscx_bgp_neighbor module and pyaoscx. Optional settings that are nil are not
// changed on the switch.
type BgpNeighbor struct {

	// Connection properties.
	Vrf string `json:"vrf"`
	Asn int    `json:"asn"`
	// Address is the IPv4 or IPv6 address of the neighbor.
	Address string `json:"ip_or_ifname_or_group_name"`

	RemoteAs    int     `json:"remote_as"`
	Description *string `json:"description"`
	// UpdateSource is the name of the interface used as source of the session.
	UpdateSource *string `json:"local_interface"`
	// EbgpMultihop is the eBGP hop count, between 1 and 255.
	EbgpMultihop    *int  `json:"ebgp_hop_count"`
	Shutdown        *bool `json:"shutdown"`
	Passive         *bool `json:"passive"`
	Weight          *int  `json:"weight"`
	RemovePrivateAs *bool `json:"remove_private_as"`

	// Timers in seconds.
	KeepaliveTimer    *int `json:"keepalive"`
	HoldtimeTimer     *int `json:"holdtime"`
	ConnectRetryTimer *int `json:"connect-retry"`

	// Activate maps an address family (ipv4-unicast, ipv6-unicast or
	// l2vpn-evpn) to its activation. Only the given families are changed.
	Activate map[string]bool `json:"activate"`
	// SendCommunity maps an address family to the communities sent to the
	// neighbor: both, extended, standard or none. Only the given families are
	// changed.
	SendCommunity map[string]string `json:"send_community"`
	// RouteReflectorClient maps an address family to whether the neighbor is a
	// route reflector client. Only the given families are changed.
	RouteReflectorClient map[string]bool `json:"route_reflector_client"`

	// Password is only sent to the switch, which does not return it.
	Password string `json:"password"`

	BgpNeighborDetails map[string]interface{} `json:"details"`

	materialized bool
	uri          string
}

func (n *BgpNeighbor) vrfName() string {
	if n.Vrf == "" {
		return "default"
	}
	return n.Vrf
}

func (n *BgpNeighbor) baseURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/vrfs/" + bgpPath(n.vrfName()) + "/bgp_routers/" + strconv.Itoa(n.Asn) + "/bgp_neighbors"
}

func (n *BgpNeighbor) neighborURL(c *Client) string {
	return n.baseURL(c) + "/" + bgpPath(n.Address)
}

func (n *BgpNeighbor) validate(operation string) error {
	if n.Asn < 1 {
		return &RequestError{
			StatusCode: "Missing Required Value Asn",
			Err:        errors.New(operation + " Error"),
		}
	}
	if n.Address == "" {
		return &RequestError{
			StatusCode: "Missing Required Value Address",
			Err:        errors.New(operation + " Error"),
		}
	}
	if n.EbgpMultihop != nil && (*n.EbgpMultihop < 1 || *n.EbgpMultihop > 255) {
		return &RequestError{
			StatusCode: "Invalid EbgpMultihop, must be between 1 and 255",
			Err:        errors.New(operation + " Error"),
		}
	}
	for family, value := range n.SendCommunity {
		if !slices.Contains(bgpSendCommunities, value) {
			return &RequestError{
				StatusCode: "Invalid SendCommunity " + value + " for " + family + ", must be both, extended, standard or none",
				Err:        errors.New(operation + " Error"),
			}
		}
	}
	return nil
}

// settings returns the optional settings in the format of the switch.
func (n *BgpNeighbor) settings(c *Client) map[string]interface{} {
	body := map[string]interface{}{}
	if n.RemoteAs != 0 {
		body["remote_as"] = n.RemoteAs
	}
	if n.Description != nil {
		body["description"] = *n.Description
	}
	if n.UpdateSource != nil {
		if *n.UpdateSource == "" {
			body["local_interface"] = nil
		} else {
			body["local_interface"] = "/rest/" + c.Version + "/system/interfaces/" + bgpPath(*n.UpdateSource)
		}
	}
	if n.EbgpMultihop != nil {
		body["ebgp_hop_count"] = *n.EbgpMultihop
	}
	bgpSetBool(body, "shutdown", n.Shutdown)
	bgpSetBool(body, "passive", n.Passive)
	bgpSetBool(body, "remove_private_as", n.RemovePrivateAs)
	if n.Weight != nil {
		body["weight"] = *n.Weight
	}
	if n.Password != "" {
		body["password"] = n.Password
	}
	if n.KeepaliveTimer != nil || n.HoldtimeTimer != nil || n.ConnectRetryTimer != nil {
		timers := map[string]interface{}{}
		if n.KeepaliveTimer != nil {
			timers["keepalive"] = *n.KeepaliveTimer
		}
		if n.HoldtimeTimer != nil {
			timers["holdtime"] = *n.HoldtimeTimer
		}
		if n.ConnectRetryTimer != nil {
			timers["connect-retry"] = *n.ConnectRetryTimer
		}
		body["timers"] = timers
	}
	if len(n.Activate) > 0 {
		body["activate"] = n.Activate
	}
	if len(n.SendCommunity) > 0 {
		body["send_community"] = n.SendCommunity
	}
	if len(n.RouteReflectorClient) > 0 {
		body["route_reflector_client"] = n.RouteReflectorClient
	}
	return body
}

// Create performs POST to create the BGP neighbor on the given Client object.
func (n *BgpNeighbor) Create(c *Client) error {
	if err := n.validate("Create"); err != nil {
		return err
	}
	if n.RemoteAs == 0 {
		return &RequestError{
			StatusCode: "Missing Required Value RemoteAs",
			Err:        errors.New("Create Error"),
		}
	}

	n.uri = "/rest/" + c.Version + "/system/vrfs/" + bgpPath(n.vrfName()) + "/bgp_routers/" + strconv.Itoa(n.Asn) + "/bgp_neighbors/" + bgpPath(n.Address)

	postBody, _ := json.Marshal(map[string]interface{}{
		"ip_or_ifname_or_group_name": n.Address,
		"remote_as":                  n.RemoteAs,
	})

	res := post(c, n.baseURL(c), bytes.NewBuffer(postBody))
	if res.Status != "201 Created" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Create Error"),
		}
	}

	n.materialized = true

	if err := n.Update(c); err != nil {
		delete(c, n.neighborURL(c))
		n.materialized = false
		return err
	}

	return nil
}

// Update performs PATCH with the settings of the neighbor.
func (n *BgpNeighbor) Update(c *Client) error {
	if err := n.validate("Update"); err != nil {
		return err
	}

	body := n.settings(c)
	if len(body) == 0 {
		return nil
	}

	patchBody, _ := json.Marshal(body)
	res := patch(c, n.neighborURL(c), bytes.NewBuffer(patchBody))
	if res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Update Error"),
		}
	}

	return nil
}

// Delete performs DELETE to remove the BGP neighbor from the given Client object.
func (n *BgpNeighbor) Delete(c *Client) error {
	res := delete(c, n.neighborURL(c))

	if res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Delete Error"),
		}
	}

	n.materialized = false

	return nil
}

// Get performs GET to retrieve the BGP neighbor for the given Client object.
func (n *BgpNeighbor) Get(c *Client) error {
	n.uri = "/rest/" + c.Version + "/system/vrfs/" + bgpPath(n.vrfName()) + "/bgp_routers/" + strconv.Itoa(n.Asn) + "/bgp_neighbors/" + bgpPath(n.Address)

	res, body := get(c, n.neighborURL(c)+"?selector=configuration")
	if res.Status != "200 OK" {
		n.materialized = false
		return &RequestError{
			StatusCode: res.Status + n.neighborURL(c),
			Err:        errors.New("Retrieval Error"),
		}
	}

	n.BgpNeighborDetails = body
	n.materialized = true

	if remoteAs, ok := body["remote_as"].(float64); ok {
		n.RemoteAs = int(remoteAs)
	}
	description, _ := body["description"].(string)
	n.Description = &description
	n.EbgpMultihop = bgpIntPointer(body["ebgp_hop_count"])
	n.Shutdown = bgpBoolPointer(body["shutdown"])
	n.Passive = bgpBoolPointer(body["passive"])
	n.RemovePrivateAs = bgpBoolPointer(body["remove_private_as"])
	n.Weight = bgpIntPointer(body["weight"])

	// The switch reports the interface as a map from its name to its URI.
	source := ""
	if ports, ok := body["local_interface"].(map[string]interface{}); ok {
		for name := range ports {
			source = name
		}
	}
	n.UpdateSource = &source

	timers, _ := body["timers"].(map[string]interface{})
	n.KeepaliveTimer = bgpIntPointer(timers["keepalive"])
	n.HoldtimeTimer = bgpIntPointer(timers["holdtime"])
	n.ConnectRetryTimer = bgpIntPointer(timers["connect-retry"])

	n.Activate = map[string]bool{}
	if activate, ok := body["activate"].(map[string]interface{}); ok {
		for family, value := range activate {
			if flag, ok := value.(bool); ok {
				n.Activate[family] = flag
			}
		}
	}
	n.RouteReflectorClient = map[string]bool{}
	if clients, ok := body["route_reflector_client"].(map[string]interface{}); ok {
		for family, value := range clients {
			if flag, ok := value.(bool); ok {
				n.RouteReflectorClient[family] = flag
			}
		}
	}
	n.SendCommunity = map[string]string{}
	if communities, ok := body["send_community"].(map[string]interface{}); ok {
		for family, value := range communities {
			if text, ok := value.(string); ok {
				n.SendCommunity[family] = text
			}
		}
	}

	return nil
}

// GetStatus returns True if the BGP neighbor exists on Client object or False if not.
func (n *BgpNeighbor) GetStatus() bool {
	return n.materialized
}

// GetURI returns URI of the BGP neighbor.
func (n *BgpNeighbor) GetURI() string {
	return n.uri
}
