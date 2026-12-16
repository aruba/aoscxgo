package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
)

func ospfPath(s string) string {
	return url.PathEscape(s)
}

func ospfVrf(vrf string) string {
	if vrf == "" {
		return "default"
	}
	return vrf
}

func ospfFail(operation, reason string) error {
	return &RequestError{StatusCode: reason, Err: errors.New(operation + " Error")}
}

func ospfInt(value interface{}) *int {
	number, ok := value.(float64)
	if !ok {
		return nil
	}
	result := int(number)
	return &result
}

func ospfBool(value interface{}) *bool {
	flag, ok := value.(bool)
	if !ok {
		return nil
	}
	return &flag
}

// ospfPatch performs PATCH with the body, unless it is empty.
func ospfPatch(c *Client, url string, body map[string]interface{}, operation string) error {
	if len(body) == 0 {
		return nil
	}
	patchBody, _ := json.Marshal(body)
	res := patch(c, url, bytes.NewBuffer(patchBody))
	if res.Status != "204 No Content" {
		return ospfFail(operation, res.Status)
	}
	return nil
}

// OspfRouter is an OSPFv2 router instance of a VRF, like the Ansible collection
// aoscx_ospf_router module and pyaoscx. Optional settings that are nil are not
// changed on the switch.
type OspfRouter struct {

	// Connection properties.
	Vrf string `json:"vrf"`
	// InstanceTag is the ID of the OSPF process.
	InstanceTag int `json:"instance_tag"`

	// RouterID is the administratively configured router ID, empty to remove it.
	RouterID                *string `json:"admin_router_id"`
	MaximumPaths            *int    `json:"maximum_paths"`
	PassiveInterfaceDefault *bool   `json:"passive_interface_default"`
	// AutoCostRefBw is the reference bandwidth in Mbps.
	AutoCostRefBw    *int  `json:"auto_cost_ref_bw"`
	BfdAllInterfaces *bool `json:"bfd_all_interfaces_enable"`
	DefaultMetric    *int  `json:"default_metric"`

	OspfRouterDetails map[string]interface{} `json:"details"`

	materialized bool
	uri          string
}

func (o *OspfRouter) baseURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/vrfs/" + ospfPath(ospfVrf(o.Vrf)) + "/ospf_routers"
}

func (o *OspfRouter) routerURL(c *Client) string {
	return o.baseURL(c) + "/" + strconv.Itoa(o.InstanceTag)
}

func (o *OspfRouter) validate(operation string) error {
	if o.InstanceTag < 1 || o.InstanceTag > 63 {
		return ospfFail(operation, "Invalid InstanceTag, must be between 1 and 63")
	}
	return nil
}

func (o *OspfRouter) settings() map[string]interface{} {
	body := map[string]interface{}{}
	if o.RouterID != nil {
		if *o.RouterID == "" {
			body["admin_router_id"] = nil
		} else {
			body["admin_router_id"] = *o.RouterID
		}
	}
	if o.MaximumPaths != nil {
		body["maximum_paths"] = *o.MaximumPaths
	}
	if o.PassiveInterfaceDefault != nil {
		body["passive_interface_default"] = *o.PassiveInterfaceDefault
	}
	if o.AutoCostRefBw != nil {
		body["auto_cost_ref_bw"] = *o.AutoCostRefBw
	}
	if o.BfdAllInterfaces != nil {
		body["bfd_all_interfaces_enable"] = *o.BfdAllInterfaces
	}
	if o.DefaultMetric != nil {
		body["other_config"] = map[string]interface{}{"default_metric": *o.DefaultMetric}
	}
	return body
}

// Create performs POST to create the OSPF router, then applies the settings.
func (o *OspfRouter) Create(c *Client) error {
	if err := o.validate("Create"); err != nil {
		return err
	}
	o.uri = "/rest/" + c.Version + "/system/vrfs/" + ospfPath(ospfVrf(o.Vrf)) + "/ospf_routers/" + strconv.Itoa(o.InstanceTag)

	postBody, _ := json.Marshal(map[string]interface{}{"instance_tag": o.InstanceTag})
	res := post(c, o.baseURL(c), bytes.NewBuffer(postBody))
	if res.Status != "201 Created" {
		return ospfFail("Create", res.Status)
	}
	o.materialized = true

	if err := o.Update(c); err != nil {
		delete(c, o.routerURL(c))
		o.materialized = false
		return err
	}
	return nil
}

// Update performs PATCH with the settings of the router.
func (o *OspfRouter) Update(c *Client) error {
	if err := o.validate("Update"); err != nil {
		return err
	}
	return ospfPatch(c, o.routerURL(c), o.settings(), "Update")
}

// Delete performs DELETE to remove the OSPF router with its areas.
func (o *OspfRouter) Delete(c *Client) error {
	res := delete(c, o.routerURL(c))
	if res.Status != "204 No Content" {
		return ospfFail("Delete", res.Status)
	}
	o.materialized = false
	return nil
}

// Get performs GET to retrieve the OSPF router for the given Client object.
func (o *OspfRouter) Get(c *Client) error {
	o.uri = "/rest/" + c.Version + "/system/vrfs/" + ospfPath(ospfVrf(o.Vrf)) + "/ospf_routers/" + strconv.Itoa(o.InstanceTag)

	res, body := get(c, o.routerURL(c)+"?selector=configuration")
	if res.Status != "200 OK" {
		o.materialized = false
		return ospfFail("Retrieval", res.Status+o.routerURL(c))
	}
	o.OspfRouterDetails = body
	o.materialized = true

	routerID, _ := body["admin_router_id"].(string)
	o.RouterID = &routerID
	o.MaximumPaths = ospfInt(body["maximum_paths"])
	o.PassiveInterfaceDefault = ospfBool(body["passive_interface_default"])
	o.AutoCostRefBw = ospfInt(body["auto_cost_ref_bw"])
	o.BfdAllInterfaces = ospfBool(body["bfd_all_interfaces_enable"])
	other, _ := body["other_config"].(map[string]interface{})
	o.DefaultMetric = ospfInt(other["default_metric"])
	return nil
}

// GetStatus returns True if the OSPF router exists on Client object or False if not.
func (o *OspfRouter) GetStatus() bool {
	return o.materialized
}

// GetURI returns URI of the OSPF router.
func (o *OspfRouter) GetURI() string {
	return o.uri
}

// OspfArea is an area of an OSPF router.
type OspfArea struct {
	Vrf         string `json:"vrf"`
	InstanceTag int    `json:"instance_tag"`
	// AreaID is in the dotted format, for example 0.0.0.1.
	AreaID string `json:"area_id"`
	// AreaType is default, nssa, nssa_no_summary, stub or stub_no_summary.
	// The default is used when it is empty.
	AreaType string `json:"area_type"`

	materialized bool
	uri          string
}

func (a *OspfArea) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/vrfs/" + ospfPath(ospfVrf(a.Vrf)) +
		"/ospf_routers/" + strconv.Itoa(a.InstanceTag) + "/areas"
}

func (a *OspfArea) areaURL(c *Client) string {
	return a.collectionURL(c) + "/" + ospfPath(a.AreaID)
}

func (a *OspfArea) validate(operation string) error {
	if a.InstanceTag < 1 || a.InstanceTag > 63 {
		return ospfFail(operation, "Invalid InstanceTag, must be between 1 and 63")
	}
	if a.AreaID == "" {
		return ospfFail(operation, "Missing Required Value AreaID")
	}
	switch a.AreaType {
	case "", "default", "nssa", "nssa_no_summary", "stub", "stub_no_summary":
		return nil
	}
	return ospfFail(operation, "Invalid AreaType "+a.AreaType)
}

func (a *OspfArea) areaType() string {
	if a.AreaType == "" {
		return "default"
	}
	return a.AreaType
}

// Create performs POST to create the area.
func (a *OspfArea) Create(c *Client) error {
	if err := a.validate("Create"); err != nil {
		return err
	}
	a.uri = "/rest/" + c.Version + "/system/vrfs/" + ospfPath(ospfVrf(a.Vrf)) + "/ospf_routers/" + strconv.Itoa(a.InstanceTag) + "/areas/" + ospfPath(a.AreaID)

	postBody, _ := json.Marshal(map[string]interface{}{"area_id": a.AreaID, "area_type": a.areaType()})
	res := post(c, a.collectionURL(c), bytes.NewBuffer(postBody))
	if res.Status != "201 Created" {
		return ospfFail("Create", res.Status)
	}
	a.materialized = true
	return nil
}

// Update performs PATCH with the type of the area.
func (a *OspfArea) Update(c *Client) error {
	if err := a.validate("Update"); err != nil {
		return err
	}
	return ospfPatch(c, a.areaURL(c), map[string]interface{}{"area_type": a.areaType()}, "Update")
}

// Delete performs DELETE to remove the area.
func (a *OspfArea) Delete(c *Client) error {
	res := delete(c, a.areaURL(c))
	if res.Status != "204 No Content" {
		return ospfFail("Delete", res.Status)
	}
	a.materialized = false
	return nil
}

// Get performs GET to retrieve the area.
func (a *OspfArea) Get(c *Client) error {
	a.uri = "/rest/" + c.Version + "/system/vrfs/" + ospfPath(ospfVrf(a.Vrf)) + "/ospf_routers/" + strconv.Itoa(a.InstanceTag) + "/areas/" + ospfPath(a.AreaID)
	res, body := get(c, a.areaURL(c)+"?selector=configuration")
	if res.Status != "200 OK" {
		a.materialized = false
		return ospfFail("Retrieval", res.Status+a.areaURL(c))
	}
	a.materialized = true
	a.AreaType, _ = body["area_type"].(string)
	return nil
}

// GetStatus returns True if the area exists on Client object or False if not.
func (a *OspfArea) GetStatus() bool {
	return a.materialized
}

// GetURI returns URI of the area.
func (a *OspfArea) GetURI() string {
	return a.uri
}

var ospfInterfaceTypes = map[string]string{
	"none":                "ospf_iftype_none",
	"broadcast":           "ospf_iftype_broadcast",
	"nbma":                "ospf_iftype_nbma",
	"point_to_point":      "ospf_iftype_pointopoint",
	"point_to_multipoint": "ospf_iftype_pointomultipoint",
}

// OspfInterface enables OSPF on an interface in an area. Its settings are
// stored on the interface itself, so they stay on the switch after the
// interface is removed from the area. Optional settings that are nil are not
// changed.
type OspfInterface struct {
	Vrf         string `json:"vrf"`
	InstanceTag int    `json:"instance_tag"`
	AreaID      string `json:"area_id"`
	// InterfaceName must be an existing Layer 3 interface of the VRF.
	InterfaceName string `json:"interface_name"`

	// Cost is the output cost, 0 removes it.
	Cost *int `json:"ospf_if_out_cost"`
	// Type is none, broadcast, nbma, point_to_point or point_to_multipoint.
	Type     *string `json:"ospf_if_type"`
	Shutdown *bool   `json:"ospf_if_shutdown"`
	Priority *int    `json:"ospf_priority"`
	// Bfd is enable, disable or default.
	Bfd                *string `json:"ospf_bfd"`
	HelloInterval      *int    `json:"hello_interval"`
	DeadInterval       *int    `json:"dead_interval"`
	RetransmitInterval *int    `json:"retransmit_interval"`
	TransmitDelay      *int    `json:"transmit_delay"`

	materialized bool
	uri          string
}

func (i *OspfInterface) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/vrfs/" + ospfPath(ospfVrf(i.Vrf)) +
		"/ospf_routers/" + strconv.Itoa(i.InstanceTag) + "/areas/" + ospfPath(i.AreaID) + "/ospf_interfaces"
}

func (i *OspfInterface) membershipURL(c *Client) string {
	return i.collectionURL(c) + "/" + ospfPath(i.InterfaceName)
}

func (i *OspfInterface) portURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/interfaces/" + ospfPath(i.InterfaceName)
}

func (i *OspfInterface) validate(operation string) error {
	if i.InstanceTag < 1 || i.InstanceTag > 63 {
		return ospfFail(operation, "Invalid InstanceTag, must be between 1 and 63")
	}
	if i.AreaID == "" || i.InterfaceName == "" {
		return ospfFail(operation, "Missing Required Value AreaID or InterfaceName")
	}
	if i.Type != nil {
		if _, ok := ospfInterfaceTypes[*i.Type]; !ok {
			return ospfFail(operation, "Invalid Type "+*i.Type)
		}
	}
	if i.Bfd != nil && *i.Bfd != "enable" && *i.Bfd != "disable" && *i.Bfd != "default" {
		return ospfFail(operation, "Invalid Bfd "+*i.Bfd+", must be enable, disable or default")
	}
	return nil
}

func (i *OspfInterface) settings() map[string]interface{} {
	body := map[string]interface{}{}
	if i.Cost != nil {
		if *i.Cost == 0 {
			body["ospf_if_out_cost"] = nil
		} else {
			body["ospf_if_out_cost"] = *i.Cost
		}
	}
	if i.Type != nil {
		if *i.Type == "none" {
			body["ospf_if_type"] = nil
		} else {
			body["ospf_if_type"] = ospfInterfaceTypes[*i.Type]
		}
	}
	if i.Shutdown != nil {
		body["ospf_if_shutdown"] = *i.Shutdown
	}
	if i.Priority != nil {
		body["ospf_priority"] = *i.Priority
	}
	if i.Bfd != nil {
		body["ospf_bfd"] = *i.Bfd
	}
	intervals := map[string]interface{}{}
	for name, value := range map[string]*int{
		"hello_interval": i.HelloInterval, "dead_interval": i.DeadInterval,
		"retransmit_interval": i.RetransmitInterval, "transmit_delay": i.TransmitDelay,
	} {
		if value != nil {
			intervals[name] = *value
		}
	}
	if len(intervals) > 0 {
		body["ospf_intervals"] = intervals
	}
	return body
}

// Create performs POST to add the interface to the area, then applies the settings.
func (i *OspfInterface) Create(c *Client) error {
	if err := i.validate("Create"); err != nil {
		return err
	}
	i.uri = "/rest/" + c.Version + "/system/vrfs/" + ospfPath(ospfVrf(i.Vrf)) + "/ospf_routers/" + strconv.Itoa(i.InstanceTag) +
		"/areas/" + ospfPath(i.AreaID) + "/ospf_interfaces/" + ospfPath(i.InterfaceName)

	postBody, _ := json.Marshal(map[string]interface{}{
		"interface_name": i.InterfaceName,
		"port":           "/rest/" + c.Version + "/system/interfaces/" + ospfPath(i.InterfaceName),
	})
	res := post(c, i.collectionURL(c), bytes.NewBuffer(postBody))
	if res.Status != "201 Created" {
		return ospfFail("Create", res.Status)
	}
	i.materialized = true

	if err := i.Update(c); err != nil {
		delete(c, i.membershipURL(c))
		i.materialized = false
		return err
	}
	return nil
}

// Update performs PATCH with the settings on the interface.
func (i *OspfInterface) Update(c *Client) error {
	if err := i.validate("Update"); err != nil {
		return err
	}
	return ospfPatch(c, i.portURL(c), i.settings(), "Update")
}

// Delete performs DELETE to remove the interface from the area.
func (i *OspfInterface) Delete(c *Client) error {
	res := delete(c, i.membershipURL(c))
	if res.Status != "204 No Content" {
		return ospfFail("Delete", res.Status)
	}
	i.materialized = false
	return nil
}

// Get performs GET to retrieve the membership and the settings of the interface.
func (i *OspfInterface) Get(c *Client) error {
	i.uri = "/rest/" + c.Version + "/system/vrfs/" + ospfPath(ospfVrf(i.Vrf)) + "/ospf_routers/" + strconv.Itoa(i.InstanceTag) +
		"/areas/" + ospfPath(i.AreaID) + "/ospf_interfaces/" + ospfPath(i.InterfaceName)

	res, _ := get(c, i.membershipURL(c))
	if res.Status != "200 OK" {
		i.materialized = false
		return ospfFail("Retrieval", res.Status+i.membershipURL(c))
	}
	i.materialized = true

	res, body := get(c, i.portURL(c)+"?attributes=ospf_if_out_cost,ospf_if_type,ospf_if_shutdown,ospf_priority,ospf_bfd,ospf_intervals")
	if res.Status != "200 OK" {
		return ospfFail("Retrieval", res.Status+i.portURL(c))
	}

	cost := 0
	if value := ospfInt(body["ospf_if_out_cost"]); value != nil {
		cost = *value
	}
	i.Cost = &cost
	ifType := "none"
	if raw, ok := body["ospf_if_type"].(string); ok {
		for name, restName := range ospfInterfaceTypes {
			if restName == raw {
				ifType = name
			}
		}
	}
	i.Type = &ifType
	i.Shutdown = ospfBool(body["ospf_if_shutdown"])
	i.Priority = ospfInt(body["ospf_priority"])
	if bfd, ok := body["ospf_bfd"].(string); ok {
		i.Bfd = &bfd
	}
	intervals, _ := body["ospf_intervals"].(map[string]interface{})
	i.HelloInterval = ospfInt(intervals["hello_interval"])
	i.DeadInterval = ospfInt(intervals["dead_interval"])
	i.RetransmitInterval = ospfInt(intervals["retransmit_interval"])
	i.TransmitDelay = ospfInt(intervals["transmit_delay"])
	return nil
}

// GetStatus returns True if the interface is in the area on Client object or False if not.
func (i *OspfInterface) GetStatus() bool {
	return i.materialized
}

// GetURI returns URI of the OSPF interface.
func (i *OspfInterface) GetURI() string {
	return i.uri
}
