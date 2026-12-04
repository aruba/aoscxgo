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

func evpnPath(s string) string {
	return url.PathEscape(s)
}

func evpnFail(operation, reason string) error {
	return &RequestError{StatusCode: reason, Err: errors.New(operation + " Error")}
}

func evpnInt(value interface{}) *int {
	number, ok := value.(float64)
	if !ok {
		return nil
	}
	result := int(number)
	return &result
}

func evpnBool(value interface{}) *bool {
	flag, ok := value.(bool)
	if !ok {
		return nil
	}
	return &flag
}

func evpnStrings(value interface{}) []string {
	items, _ := value.([]interface{})
	result := []string{}
	for _, item := range items {
		if text, ok := item.(string); ok {
			result = append(result, text)
		}
	}
	sort.Strings(result)
	return result
}

// evpnSuppression converts a suppression mode to the switch value, where
// global removes the override of the global setting.
func evpnSuppression(mode string) interface{} {
	if mode == "global" || mode == "" {
		return nil
	}
	return mode
}

func evpnSuppressionMode(value interface{}) *string {
	mode, ok := value.(string)
	if !ok || mode == "" {
		mode = "global"
	}
	return &mode
}

func evpnValidMode(mode *string) bool {
	return mode == nil || *mode == "enable" || *mode == "disable" || *mode == "global"
}

// evpnApply applies the body to the object. The lists of an object can only be
// replaced with PUT, since PATCH only adds elements, so the PUT carries the
// configuration of the object (without its key) updated with the body.
// evpnEnsure creates the global EVPN configuration when the switch does not
// have it yet: system/evpn answers 404 until EVPN is configured.
func evpnEnsure(c *Client) error {
	url := "https://" + c.Hostname + "/rest/" + c.Version + "/system/evpn"
	res, _ := get(c, url+"?depth=0")
	if res.Status != "404 Not Found" {
		return nil
	}
	res = post(c, url, bytes.NewBuffer([]byte("{}")))
	if res.Status != "201 Created" {
		return evpnFail("Create", res.Status)
	}
	return nil
}

func evpnApply(c *Client, url string, keys []string, body map[string]interface{}, replaces bool, operation string) error {
	if len(body) == 0 {
		return nil
	}
	if !replaces {
		patchBody, _ := json.Marshal(body)
		res := patch(c, url, bytes.NewBuffer(patchBody))
		if res.Status != "204 No Content" {
			return evpnFail(operation, res.Status)
		}
		return nil
	}

	res, current := get(c, url+"?selector=configuration")
	if res.Status != "200 OK" {
		return evpnFail(operation, res.Status)
	}
	merged := map[string]interface{}{}
	for key, value := range current {
		merged[key] = value
	}
	for key, value := range body {
		if nested, ok := value.(map[string]interface{}); ok && key == "redistribute" {
			if existing, ok := merged[key].(map[string]interface{}); ok {
				combined := map[string]interface{}{}
				for name, item := range existing {
					combined[name] = item
				}
				for name, item := range nested {
					combined[name] = item
				}
				value = combined
			}
		}
		merged[key] = value
	}
	putBody := map[string]interface{}{}
	for key, value := range merged {
		skip := false
		for _, name := range keys {
			if key == name {
				skip = true
			}
		}
		if !skip {
			putBody[key] = value
		}
	}
	raw, _ := json.Marshal(putBody)
	res = put(c, url, bytes.NewBuffer(raw))
	if res.Status != "200 OK" && res.Status != "204 No Content" {
		return evpnFail(operation, res.Status)
	}
	return nil
}

// Evpn is the global EVPN configuration of the switch, like the Ansible
// collection aoscx_evpn module. It exists on every switch, so it cannot be
// created or deleted. Optional settings that are nil are not changed.
type Evpn struct {
	ArpSuppression         *bool `json:"arp_suppression_enable"`
	NdSuppression          *bool `json:"nd_suppression_enable"`
	ArpSuppressionExtended *bool `json:"arp_suppression_extended_enable"`
	NdSuppressionExtended  *bool `json:"nd_suppression_extended_enable"`
	MacMoveCount           *int  `json:"mac_move_count"`
	// MacMoveTimer is in seconds.
	MacMoveTimer         *int  `json:"mac_move_timer"`
	RedistributeLocalMac *bool `json:"redistribute_local_mac"`
	RedistributeLocalSvi *bool `json:"redistribute_local_svi"`

	EvpnDetails map[string]interface{} `json:"details"`
}

func (e *Evpn) evpnURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/evpn"
}

func (e *Evpn) settings() map[string]interface{} {
	body := map[string]interface{}{}
	if e.ArpSuppression != nil {
		body["arp_suppression_enable"] = *e.ArpSuppression
	}
	if e.NdSuppression != nil {
		body["nd_suppression_enable"] = *e.NdSuppression
	}
	if e.ArpSuppressionExtended != nil {
		body["arp_suppression_extended_enable"] = *e.ArpSuppressionExtended
	}
	if e.NdSuppressionExtended != nil {
		body["nd_suppression_extended_enable"] = *e.NdSuppressionExtended
	}
	if e.MacMoveCount != nil {
		body["mac_move_count"] = *e.MacMoveCount
	}
	if e.MacMoveTimer != nil {
		body["mac_move_timer"] = *e.MacMoveTimer
	}
	redistribute := map[string]interface{}{}
	if e.RedistributeLocalMac != nil {
		redistribute["local-mac"] = *e.RedistributeLocalMac
	}
	if e.RedistributeLocalSvi != nil {
		redistribute["local-svi"] = *e.RedistributeLocalSvi
	}
	if len(redistribute) > 0 {
		body["redistribute"] = redistribute
	}
	return body
}

// Update performs PATCH with the settings of the global EVPN configuration.
func (e *Evpn) Update(c *Client) error {
	if err := evpnEnsure(c); err != nil {
		return err
	}
	return evpnApply(c, e.evpnURL(c), nil, e.settings(), false, "Update")
}

// Get performs GET to retrieve the global EVPN configuration.
func (e *Evpn) Get(c *Client) error {
	res, body := get(c, e.evpnURL(c)+"?selector=configuration")
	if res.Status != "200 OK" {
		return evpnFail("Retrieval", res.Status+e.evpnURL(c))
	}
	e.EvpnDetails = body
	e.ArpSuppression = evpnBool(body["arp_suppression_enable"])
	e.NdSuppression = evpnBool(body["nd_suppression_enable"])
	e.ArpSuppressionExtended = evpnBool(body["arp_suppression_extended_enable"])
	e.NdSuppressionExtended = evpnBool(body["nd_suppression_extended_enable"])
	e.MacMoveCount = evpnInt(body["mac_move_count"])
	e.MacMoveTimer = evpnInt(body["mac_move_timer"])
	redistribute, _ := body["redistribute"].(map[string]interface{})
	e.RedistributeLocalMac = evpnBool(redistribute["local-mac"])
	e.RedistributeLocalSvi = evpnBool(redistribute["local-svi"])
	return nil
}

// EvpnVlan is the EVPN configuration of a VLAN, like the Ansible collection
// aoscx_evpn_vlan module. Optional settings that are nil are not changed.
type EvpnVlan struct {

	// Vlan is the ID of the VLAN, which must exist.
	Vlan int `json:"vlan"`

	// Rd is the route distinguisher, auto or ASN:NN or IP:NN, empty to remove it.
	Rd *string `json:"rd"`
	// ImportRouteTargets and ExportRouteTargets replace the route targets (or
	// auto) when they are not nil.
	ImportRouteTargets []string `json:"import_route_targets"`
	ExportRouteTargets []string `json:"export_route_targets"`
	RedistributeHost   *bool    `json:"redistribute_host_route"`
	RedistributeType5  *bool    `json:"redistribute_type_5"`

	// The suppression modes are enable, disable or global (use the global setting).
	ArpSuppression         *string `json:"arp_suppression"`
	ArpSuppressionExtended *string `json:"arp_suppression_extended"`
	NdSuppression          *string `json:"nd_suppression"`
	NdSuppressionExtended  *string `json:"nd_suppression_extended"`
	// The exemptions replace the excluded addresses when they are not nil.
	ArpSuppressionExempt         []string `json:"arp_suppression_exclude"`
	ArpSuppressionExtendedExempt []string `json:"arp_suppression_extended_exclude"`
	NdSuppressionExempt          []string `json:"nd_suppression_exclude"`
	NdSuppressionExtendedExempt  []string `json:"nd_suppression_extended_exclude"`

	EvpnVlanDetails map[string]interface{} `json:"details"`

	materialized bool
	uri          string
}

func (v *EvpnVlan) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/evpn/evpn_vlans"
}

func (v *EvpnVlan) vlanURL(c *Client) string {
	return v.collectionURL(c) + "/" + strconv.Itoa(v.Vlan)
}

func (v *EvpnVlan) validate(operation string) error {
	if v.Vlan < 1 || v.Vlan > 4094 {
		return evpnFail(operation, "Invalid Vlan, must be between 1 and 4094")
	}
	for _, mode := range []*string{v.ArpSuppression, v.ArpSuppressionExtended, v.NdSuppression, v.NdSuppressionExtended} {
		if !evpnValidMode(mode) {
			return evpnFail(operation, "Invalid suppression mode "+*mode)
		}
	}
	return nil
}

// settings returns the body, and whether it contains lists to replace.
func (v *EvpnVlan) settings() (map[string]interface{}, bool) {
	body := map[string]interface{}{}
	replaces := false
	if v.Rd != nil {
		if *v.Rd == "" {
			body["rd"] = nil
		} else {
			body["rd"] = *v.Rd
		}
	}
	lists := map[string][]string{
		"import_route_targets":                  v.ImportRouteTargets,
		"export_route_targets":                  v.ExportRouteTargets,
		"arp_suppression_ip_exemption":          v.ArpSuppressionExempt,
		"arp_suppression_extended_ip_exemption": v.ArpSuppressionExtendedExempt,
		"nd_suppression_ip_exemption":           v.NdSuppressionExempt,
		"nd_suppression_extended_ip_exemption":  v.NdSuppressionExtendedExempt,
	}
	for key, list := range lists {
		if list != nil {
			body[key] = list
			replaces = true
		}
	}
	redistribute := map[string]interface{}{}
	if v.RedistributeHost != nil {
		redistribute["host-route"] = *v.RedistributeHost
	}
	if v.RedistributeType5 != nil {
		redistribute["type-5"] = *v.RedistributeType5
	}
	if len(redistribute) > 0 {
		body["redistribute"] = redistribute
	}
	modes := map[string]*string{
		"arp_suppression_config":          v.ArpSuppression,
		"arp_suppression_extended_config": v.ArpSuppressionExtended,
		"nd_suppression_config":           v.NdSuppression,
		"nd_suppression_extended_config":  v.NdSuppressionExtended,
	}
	for key, mode := range modes {
		if mode != nil {
			body[key] = evpnSuppression(*mode)
		}
	}
	return body, replaces
}

// Create performs POST to create the EVPN VLAN, then applies the settings.
func (v *EvpnVlan) Create(c *Client) error {
	if err := v.validate("Create"); err != nil {
		return err
	}
	v.uri = "/rest/" + c.Version + "/system/evpn/evpn_vlans/" + strconv.Itoa(v.Vlan)
	if err := evpnEnsure(c); err != nil {
		return err
	}

	postBody, _ := json.Marshal(map[string]interface{}{"vlan": "/rest/" + c.Version + "/system/vlans/" + strconv.Itoa(v.Vlan)})
	res := post(c, v.collectionURL(c), bytes.NewBuffer(postBody))
	if res.Status != "201 Created" {
		return evpnFail("Create", res.Status)
	}
	v.materialized = true

	if err := v.Update(c); err != nil {
		delete(c, v.vlanURL(c))
		v.materialized = false
		return err
	}
	return nil
}

// Update applies the settings of the EVPN VLAN.
func (v *EvpnVlan) Update(c *Client) error {
	if err := v.validate("Update"); err != nil {
		return err
	}
	body, replaces := v.settings()
	return evpnApply(c, v.vlanURL(c), []string{"vlan"}, body, replaces, "Update")
}

// Delete performs DELETE to remove the EVPN VLAN.
func (v *EvpnVlan) Delete(c *Client) error {
	res := delete(c, v.vlanURL(c))
	if res.Status != "204 No Content" {
		return evpnFail("Delete", res.Status)
	}
	v.materialized = false
	return nil
}

// Get performs GET to retrieve the EVPN VLAN for the given Client object.
func (v *EvpnVlan) Get(c *Client) error {
	v.uri = "/rest/" + c.Version + "/system/evpn/evpn_vlans/" + strconv.Itoa(v.Vlan)

	res, body := get(c, v.vlanURL(c)+"?selector=configuration")
	if res.Status != "200 OK" {
		v.materialized = false
		return evpnFail("Retrieval", res.Status+v.vlanURL(c))
	}
	v.EvpnVlanDetails = body
	v.materialized = true

	rd, _ := body["rd"].(string)
	v.Rd = &rd
	v.ImportRouteTargets = evpnStrings(body["import_route_targets"])
	v.ExportRouteTargets = evpnStrings(body["export_route_targets"])
	redistribute, _ := body["redistribute"].(map[string]interface{})
	v.RedistributeHost = evpnBool(redistribute["host-route"])
	v.RedistributeType5 = evpnBool(redistribute["type-5"])
	v.ArpSuppression = evpnSuppressionMode(body["arp_suppression_config"])
	v.ArpSuppressionExtended = evpnSuppressionMode(body["arp_suppression_extended_config"])
	v.NdSuppression = evpnSuppressionMode(body["nd_suppression_config"])
	v.NdSuppressionExtended = evpnSuppressionMode(body["nd_suppression_extended_config"])
	v.ArpSuppressionExempt = evpnStrings(body["arp_suppression_ip_exemption"])
	v.ArpSuppressionExtendedExempt = evpnStrings(body["arp_suppression_extended_ip_exemption"])
	v.NdSuppressionExempt = evpnStrings(body["nd_suppression_ip_exemption"])
	v.NdSuppressionExtendedExempt = evpnStrings(body["nd_suppression_extended_ip_exemption"])
	return nil
}

// GetStatus returns True if the EVPN VLAN exists on Client object or False if not.
func (v *EvpnVlan) GetStatus() bool {
	return v.materialized
}

// GetURI returns URI of the EVPN VLAN.
func (v *EvpnVlan) GetURI() string {
	return v.uri
}

// EvpnVlanAwareBundle is an EVPN VLAN-aware bundle, like the Ansible
// collection aoscx_evpn_vlan_aware_bundle module. Optional settings that are
// nil are not changed.
type EvpnVlanAwareBundle struct {
	BundleName string `json:"bundle_name"`

	Rd                 *string  `json:"rd"`
	ImportRouteTargets []string `json:"import_route_targets"`
	ExportRouteTargets []string `json:"export_route_targets"`
	RedistributeHost   *bool    `json:"redistribute_host_route"`
	RedistributeType5  *bool    `json:"redistribute_type_5"`
	Disable            *bool    `json:"disable"`
	// VlanEthernetTags maps the VLAN IDs of the bundle to their Ethernet tag.
	// It replaces the VLANs of the bundle when it is not nil.
	VlanEthernetTags map[int]int `json:"vlan_ethernet_tags"`

	EvpnVlanAwareBundleDetails map[string]interface{} `json:"details"`

	materialized bool
	uri          string
}

func (b *EvpnVlanAwareBundle) collectionURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/evpn/evpn_vlan_aware_bundles"
}

func (b *EvpnVlanAwareBundle) bundleURL(c *Client) string {
	return b.collectionURL(c) + "/" + evpnPath(b.BundleName)
}

func (b *EvpnVlanAwareBundle) validate(operation string) error {
	if b.BundleName == "" {
		return evpnFail(operation, "Missing Required Value BundleName")
	}
	return nil
}

func (b *EvpnVlanAwareBundle) settings(c *Client) (map[string]interface{}, bool) {
	body := map[string]interface{}{}
	replaces := false
	if b.Rd != nil {
		if *b.Rd == "" {
			body["rd"] = nil
		} else {
			body["rd"] = *b.Rd
		}
	}
	if b.ImportRouteTargets != nil {
		body["import_route_targets"] = b.ImportRouteTargets
		replaces = true
	}
	if b.ExportRouteTargets != nil {
		body["export_route_targets"] = b.ExportRouteTargets
		replaces = true
	}
	redistribute := map[string]interface{}{}
	if b.RedistributeHost != nil {
		redistribute["host-route"] = *b.RedistributeHost
	}
	if b.RedistributeType5 != nil {
		redistribute["type-5"] = *b.RedistributeType5
	}
	if len(redistribute) > 0 {
		body["redistribute"] = redistribute
	}
	if b.Disable != nil {
		body["disable"] = *b.Disable
	}
	if b.VlanEthernetTags != nil {
		tags := map[string]interface{}{}
		for vlan, tag := range b.VlanEthernetTags {
			tags["/rest/"+c.Version+"/system/vlans/"+strconv.Itoa(vlan)] = tag
		}
		body["vlan_ethernet_tags"] = tags
		replaces = true
	}
	return body, replaces
}

// Create performs POST to create the bundle, then applies the settings.
func (b *EvpnVlanAwareBundle) Create(c *Client) error {
	if err := b.validate("Create"); err != nil {
		return err
	}
	b.uri = "/rest/" + c.Version + "/system/evpn/evpn_vlan_aware_bundles/" + evpnPath(b.BundleName)
	if err := evpnEnsure(c); err != nil {
		return err
	}

	postBody, _ := json.Marshal(map[string]interface{}{"bundle_name": b.BundleName})
	res := post(c, b.collectionURL(c), bytes.NewBuffer(postBody))
	if res.Status != "201 Created" {
		return evpnFail("Create", res.Status)
	}
	b.materialized = true

	if err := b.Update(c); err != nil {
		delete(c, b.bundleURL(c))
		b.materialized = false
		return err
	}
	return nil
}

// Update applies the settings of the bundle.
func (b *EvpnVlanAwareBundle) Update(c *Client) error {
	if err := b.validate("Update"); err != nil {
		return err
	}
	body, replaces := b.settings(c)
	return evpnApply(c, b.bundleURL(c), []string{"bundle_name"}, body, replaces, "Update")
}

// Delete performs DELETE to remove the bundle.
func (b *EvpnVlanAwareBundle) Delete(c *Client) error {
	res := delete(c, b.bundleURL(c))
	if res.Status != "204 No Content" {
		return evpnFail("Delete", res.Status)
	}
	b.materialized = false
	return nil
}

// Get performs GET to retrieve the bundle for the given Client object.
func (b *EvpnVlanAwareBundle) Get(c *Client) error {
	b.uri = "/rest/" + c.Version + "/system/evpn/evpn_vlan_aware_bundles/" + evpnPath(b.BundleName)

	res, body := get(c, b.bundleURL(c)+"?selector=configuration")
	if res.Status != "200 OK" {
		b.materialized = false
		return evpnFail("Retrieval", res.Status+b.bundleURL(c))
	}
	b.EvpnVlanAwareBundleDetails = body
	b.materialized = true

	rd, _ := body["rd"].(string)
	b.Rd = &rd
	b.ImportRouteTargets = evpnStrings(body["import_route_targets"])
	b.ExportRouteTargets = evpnStrings(body["export_route_targets"])
	redistribute, _ := body["redistribute"].(map[string]interface{})
	b.RedistributeHost = evpnBool(redistribute["host-route"])
	b.RedistributeType5 = evpnBool(redistribute["type-5"])
	b.Disable = evpnBool(body["disable"])
	b.VlanEthernetTags = map[int]int{}
	tags, _ := body["vlan_ethernet_tags"].(map[string]interface{})
	for uri, tag := range tags {
		vlan, err := strconv.Atoi(uri[strings.LastIndex(uri, "/")+1:])
		number, ok := tag.(float64)
		if err == nil && ok {
			b.VlanEthernetTags[vlan] = int(number)
		}
	}
	return nil
}

// GetStatus returns True if the bundle exists on Client object or False if not.
func (b *EvpnVlanAwareBundle) GetStatus() bool {
	return b.materialized
}

// GetURI returns URI of the bundle.
func (b *EvpnVlanAwareBundle) GetURI() string {
	return b.uri
}
