package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

func vxlanPath(s string) string {
	return url.PathEscape(s)
}

func vxlanFail(operation, reason string) error {
	return &RequestError{StatusCode: reason, Err: errors.New(operation + " Error")}
}

// vxlanPatch performs PATCH with the body, unless it is empty.
func vxlanPatch(c *Client, url string, body map[string]interface{}, operation string) error {
	if len(body) == 0 {
		return nil
	}
	patchBody, _ := json.Marshal(body)
	res := patch(c, url, bytes.NewBuffer(patchBody))
	if res.Status != "204 No Content" {
		return vxlanFail(operation, res.Status)
	}
	return nil
}

// vxlanRef returns the name of the single reference of a name to URI map.
func vxlanRef(value interface{}) string {
	refs, ok := value.(map[string]interface{})
	if !ok {
		return ""
	}
	for name := range refs {
		return name
	}
	return ""
}

// VxlanInterface is a VXLAN interface (VTEP), like the Ansible collection
// aoscx_vxlan_interface module and pyaoscx. Optional settings that are nil are
// not changed on the switch.
type VxlanInterface struct {

	// Name is the name of the interface, for example vxlan1.
	Name string `json:"name"`

	// SourceIP is the local VTEP address, empty to remove it.
	SourceIP    *string `json:"local_ip"`
	Description *string `json:"description"`
	// DestUDPPort is the VXLAN destination UDP port, 4789 by default.
	DestUDPPort *int  `json:"vxlan_dest_udp_port"`
	Enabled     *bool `json:"admin"`
	// InterVxlanBridging is deny, static-evpn or static-all.
	InterVxlanBridging *string `json:"inter_vxlan_bridging_mode"`

	VxlanInterfaceDetails map[string]interface{} `json:"details"`

	materialized bool
	uri          string
}

func (v *VxlanInterface) interfaceURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/interfaces/" + vxlanPath(v.Name)
}

func (v *VxlanInterface) validate(operation string) error {
	if !strings.HasPrefix(v.Name, "vxlan") || len(v.Name) == len("vxlan") {
		return vxlanFail(operation, "Invalid Name, must look like vxlan1")
	}
	if v.InterVxlanBridging != nil && *v.InterVxlanBridging != "deny" && *v.InterVxlanBridging != "static-evpn" && *v.InterVxlanBridging != "static-all" {
		return vxlanFail(operation, "Invalid InterVxlanBridging "+*v.InterVxlanBridging)
	}
	return nil
}

func (v *VxlanInterface) settings() map[string]interface{} {
	body := map[string]interface{}{}
	options := map[string]interface{}{}
	if v.SourceIP != nil {
		if *v.SourceIP == "" {
			options["local_ip"] = nil
		} else {
			options["local_ip"] = *v.SourceIP
		}
	}
	if v.DestUDPPort != nil {
		options["vxlan_dest_udp_port"] = strconv.Itoa(*v.DestUDPPort)
	}
	if len(options) > 0 {
		body["options"] = options
	}
	if v.Description != nil {
		body["description"] = *v.Description
	}
	if v.Enabled != nil {
		if *v.Enabled {
			body["admin"] = "up"
		} else {
			body["admin"] = "down"
		}
	}
	if v.InterVxlanBridging != nil {
		body["inter_vxlan_bridging_mode"] = *v.InterVxlanBridging
	}
	return body
}

// Create performs POST to create the VXLAN interface, then applies the settings.
func (v *VxlanInterface) Create(c *Client) error {
	if err := v.validate("Create"); err != nil {
		return err
	}
	v.uri = "/rest/" + c.Version + "/system/interfaces/" + vxlanPath(v.Name)

	postBody, _ := json.Marshal(map[string]interface{}{"name": v.Name, "type": "vxlan"})
	res := post(c, "https://"+c.Hostname+"/rest/"+c.Version+"/system/interfaces", bytes.NewBuffer(postBody))
	if res.Status != "201 Created" {
		return vxlanFail("Create", res.Status)
	}
	v.materialized = true

	if err := v.Update(c); err != nil {
		delete(c, v.interfaceURL(c))
		v.materialized = false
		return err
	}
	return nil
}

// Update performs PATCH with the settings of the interface.
func (v *VxlanInterface) Update(c *Client) error {
	if err := v.validate("Update"); err != nil {
		return err
	}
	return vxlanPatch(c, v.interfaceURL(c), v.settings(), "Update")
}

// Delete performs DELETE to remove the VXLAN interface.
func (v *VxlanInterface) Delete(c *Client) error {
	res := delete(c, v.interfaceURL(c))
	if res.Status != "204 No Content" {
		return vxlanFail("Delete", res.Status)
	}
	v.materialized = false
	return nil
}

// Get performs GET to retrieve the VXLAN interface for the given Client object.
func (v *VxlanInterface) Get(c *Client) error {
	v.uri = "/rest/" + c.Version + "/system/interfaces/" + vxlanPath(v.Name)

	res, body := get(c, v.interfaceURL(c)+"?selector=configuration")
	if res.Status != "200 OK" {
		v.materialized = false
		return vxlanFail("Retrieval", res.Status+v.interfaceURL(c))
	}
	if t, _ := body["type"].(string); t != "vxlan" {
		v.materialized = false
		return vxlanFail("Retrieval", "Not a VXLAN interface "+v.Name)
	}
	v.VxlanInterfaceDetails = body
	v.materialized = true

	options, _ := body["options"].(map[string]interface{})
	sourceIP, _ := options["local_ip"].(string)
	v.SourceIP = &sourceIP
	v.DestUDPPort = nil
	if port, ok := options["vxlan_dest_udp_port"].(string); ok {
		if number, err := strconv.Atoi(port); err == nil {
			v.DestUDPPort = &number
		}
	}
	description, _ := body["description"].(string)
	v.Description = &description
	admin, _ := body["admin"].(string)
	enabled := admin == "up"
	v.Enabled = &enabled
	bridging, _ := body["inter_vxlan_bridging_mode"].(string)
	v.InterVxlanBridging = &bridging
	return nil
}

// GetStatus returns True if the VXLAN interface exists on Client object or False if not.
func (v *VxlanInterface) GetStatus() bool {
	return v.materialized
}

// GetURI returns URI of the VXLAN interface.
func (v *VxlanInterface) GetURI() string {
	return v.uri
}

// Vni is a VXLAN network identifier of a VXLAN interface. It maps to a VLAN
// (layer 2 VNI) or to a VRF (layer 3 VNI), like the Ansible collection aoscx_vni
// module and pyaoscx.
type Vni struct {

	// VniID is the VNI, between 1 and 16777215.
	VniID int `json:"id"`
	// Interface is the VXLAN interface, for example vxlan1.
	Interface string `json:"interface"`
	// Vlan is the VLAN ID of a layer 2 VNI, zero for a layer 3 VNI.
	Vlan int `json:"vlan"`
	// Vrf is the VRF of a layer 3 VNI, empty for a layer 2 VNI.
	Vrf string `json:"vrf"`
	// Routing enables routing on the VNI.
	Routing *bool `json:"routing"`

	VniDetails map[string]interface{} `json:"details"`

	materialized bool
	uri          string
}

func (v *Vni) vniKey() string {
	return "vxlan_vni," + strconv.Itoa(v.VniID)
}

func (v *Vni) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/virtual_network_ids"
}

func (v *Vni) vniURL(c *Client) string {
	return v.collectionURL(c) + "/" + v.vniKey()
}

func (v *Vni) validate(operation string) error {
	if v.VniID < 1 || v.VniID > 16777215 {
		return vxlanFail(operation, "Invalid VniID, must be between 1 and 16777215")
	}
	if v.Interface == "" {
		return vxlanFail(operation, "Missing Required Value Interface")
	}
	if (v.Vlan == 0) == (v.Vrf == "") {
		return vxlanFail(operation, "Exactly one of Vlan and Vrf is required")
	}
	return nil
}

// Create performs POST to create the VNI, then applies the routing setting.
func (v *Vni) Create(c *Client) error {
	if err := v.validate("Create"); err != nil {
		return err
	}
	v.uri = "/rest/" + c.Version + "/system/virtual_network_ids/" + v.vniKey()

	body := map[string]interface{}{
		"id":        v.VniID,
		"type":      "vxlan_vni",
		"interface": "/rest/" + c.Version + "/system/interfaces/" + vxlanPath(v.Interface),
	}
	if v.Vlan != 0 {
		body["vlan"] = "/rest/" + c.Version + "/system/vlans/" + strconv.Itoa(v.Vlan)
	} else {
		body["vrf"] = "/rest/" + c.Version + "/system/vrfs/" + vxlanPath(v.Vrf)
	}
	postBody, _ := json.Marshal(body)
	res := post(c, v.collectionURL(c), bytes.NewBuffer(postBody))
	if res.Status != "201 Created" {
		return vxlanFail("Create", res.Status)
	}
	v.materialized = true

	if err := v.Update(c); err != nil {
		delete(c, v.vniURL(c))
		v.materialized = false
		return err
	}
	return nil
}

// Update performs PATCH with the routing setting. The interface, VLAN and VRF
// of a VNI cannot be changed.
func (v *Vni) Update(c *Client) error {
	if err := v.validate("Update"); err != nil {
		return err
	}
	body := map[string]interface{}{}
	if v.Routing != nil {
		body["routing"] = *v.Routing
	}
	return vxlanPatch(c, v.vniURL(c), body, "Update")
}

// Delete performs DELETE to remove the VNI.
func (v *Vni) Delete(c *Client) error {
	res := delete(c, v.vniURL(c))
	if res.Status != "204 No Content" {
		return vxlanFail("Delete", res.Status)
	}
	v.materialized = false
	return nil
}

// Get performs GET to retrieve the VNI for the given Client object.
func (v *Vni) Get(c *Client) error {
	v.uri = "/rest/" + c.Version + "/system/virtual_network_ids/" + v.vniKey()

	res, body := get(c, v.vniURL(c)+"?selector=configuration")
	if res.Status != "200 OK" {
		v.materialized = false
		return vxlanFail("Retrieval", res.Status+v.vniURL(c))
	}
	v.VniDetails = body
	v.materialized = true

	v.Interface = vxlanRef(body["interface"])
	v.Vlan = 0
	if vlan := vxlanRef(body["vlan"]); vlan != "" {
		v.Vlan, _ = strconv.Atoi(vlan)
	}
	v.Vrf = vxlanRef(body["vrf"])
	if routing, ok := body["routing"].(bool); ok {
		v.Routing = &routing
	}
	return nil
}

// GetStatus returns True if the VNI exists on Client object or False if not.
func (v *Vni) GetStatus() bool {
	return v.materialized
}

// GetURI returns URI of the VNI.
func (v *Vni) GetURI() string {
	return v.uri
}

// VtepPeer is a static VXLAN tunnel endpoint (head-end replication) of a VXLAN
// interface. A single peer can flood several VNIs.
type VtepPeer struct {

	// Interface is the VXLAN interface, for example vxlan1.
	Interface string `json:"interface"`
	// Vrf is the underlay VRF of the peer, default when empty.
	Vrf string `json:"vrf"`
	// Destination is the IP address of the remote VTEP.
	Destination string `json:"destination"`
	// VniIDs are the VNIs flooded to the peer.
	VniIDs []int `json:"vni_ids"`

	VtepPeerDetails map[string]interface{} `json:"details"`

	materialized bool
	uri          string
}

func (p *VtepPeer) vrf() string {
	if p.Vrf == "" {
		return "default"
	}
	return p.Vrf
}

func (p *VtepPeer) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/interfaces/" + vxlanPath(p.Interface) + "/tunnel_endpoints"
}

func (p *VtepPeer) peerURL(c *Client) string {
	return p.collectionURL(c) + "/" + vxlanPath(p.vrf()) + ",static," + vxlanPath(p.Destination)
}

func (p *VtepPeer) validate(operation string) error {
	if p.Interface == "" {
		return vxlanFail(operation, "Missing Required Value Interface")
	}
	if p.Destination == "" {
		return vxlanFail(operation, "Missing Required Value Destination")
	}
	if len(p.VniIDs) == 0 {
		return vxlanFail(operation, "Missing Required Value VniIDs")
	}
	return nil
}

func (p *VtepPeer) networkIDs(c *Client) map[string]interface{} {
	ids := map[string]interface{}{}
	for _, id := range p.VniIDs {
		key := "vxlan_vni," + strconv.Itoa(id)
		ids[key] = "/rest/" + c.Version + "/system/virtual_network_ids/" + key
	}
	return ids
}

// Create performs POST to create the static tunnel endpoint.
func (p *VtepPeer) Create(c *Client) error {
	if err := p.validate("Create"); err != nil {
		return err
	}
	p.uri = "/rest/" + c.Version + "/system/interfaces/" + vxlanPath(p.Interface) + "/tunnel_endpoints/" + vxlanPath(p.vrf()) + ",static," + vxlanPath(p.Destination)

	postBody, _ := json.Marshal(map[string]interface{}{
		"destination": p.Destination,
		"interface":   "/rest/" + c.Version + "/system/interfaces/" + vxlanPath(p.Interface),
		"network_id":  p.networkIDs(c),
		"origin":      "static",
		"vrf":         "/rest/" + c.Version + "/system/vrfs/" + vxlanPath(p.vrf()),
	})
	res := post(c, p.collectionURL(c), bytes.NewBuffer(postBody))
	if res.Status != "201 Created" {
		return vxlanFail("Create", res.Status)
	}
	p.materialized = true
	return nil
}

// Update performs PUT to replace the VNIs flooded to the peer.
func (p *VtepPeer) Update(c *Client) error {
	if err := p.validate("Update"); err != nil {
		return err
	}
	putBody, _ := json.Marshal(map[string]interface{}{"network_id": p.networkIDs(c)})
	res := put(c, p.peerURL(c), bytes.NewBuffer(putBody))
	if res.Status != "200 OK" && res.Status != "204 No Content" {
		return vxlanFail("Update", res.Status)
	}
	return nil
}

// Delete performs DELETE to remove the tunnel endpoint.
func (p *VtepPeer) Delete(c *Client) error {
	res := delete(c, p.peerURL(c))
	if res.Status != "204 No Content" {
		return vxlanFail("Delete", res.Status)
	}
	p.materialized = false
	return nil
}

// Get performs GET to retrieve the tunnel endpoint for the given Client object.
func (p *VtepPeer) Get(c *Client) error {
	p.uri = "/rest/" + c.Version + "/system/interfaces/" + vxlanPath(p.Interface) + "/tunnel_endpoints/" + vxlanPath(p.vrf()) + ",static," + vxlanPath(p.Destination)

	res, body := get(c, p.peerURL(c)+"?selector=configuration")
	if res.Status != "200 OK" {
		p.materialized = false
		return vxlanFail("Retrieval", res.Status+p.peerURL(c))
	}
	p.VtepPeerDetails = body
	p.materialized = true

	p.VniIDs = []int{}
	networks, _ := body["network_id"].(map[string]interface{})
	for key := range networks {
		if id, err := strconv.Atoi(strings.TrimPrefix(key, "vxlan_vni,")); err == nil {
			p.VniIDs = append(p.VniIDs, id)
		}
	}
	sort.Ints(p.VniIDs)
	return nil
}

// GetStatus returns True if the tunnel endpoint exists on Client object or False if not.
func (p *VtepPeer) GetStatus() bool {
	return p.materialized
}

// GetURI returns URI of the tunnel endpoint.
func (p *VtepPeer) GetURI() string {
	return p.uri
}
