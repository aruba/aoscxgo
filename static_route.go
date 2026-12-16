package aoscxgo

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
)

// StaticRoute is a static route with one next hop, like the Ansible collection
// aoscx_static_route module and pyaoscx. The next hop has the ID 0.
type StaticRoute struct {

	// Connection properties.
	Vrf    string `json:"vrf"`
	Prefix string `json:"prefix"`

	// Type is forward, blackhole or reject. The default is forward.
	Type string `json:"type"`
	// Distance is the administrative distance. The default is 1.
	Distance         int    `json:"distance"`
	NextHopIP        string `json:"ip_address"`
	NextHopInterface string `json:"port"`

	StaticRouteDetails map[string]interface{} `json:"details"`

	materialized bool
	uri          string
}

const staticRouteNexthopID = 0

func staticRoutePath(s string) string {
	return url.PathEscape(s)
}

func (s *StaticRoute) vrfName() string {
	if s.Vrf == "" {
		return "default"
	}
	return s.Vrf
}

func (s *StaticRoute) baseURL(c *Client) string {
	return "https://" + c.Hostname + "/rest/" + c.Version + "/system/vrfs/" + staticRoutePath(s.vrfName()) + "/static_routes"
}

func (s *StaticRoute) routeURL(c *Client) string {
	return s.baseURL(c) + "/" + staticRoutePath(s.Prefix)
}

func (s *StaticRoute) nexthopURL(c *Client) string {
	return s.routeURL(c) + "/static_nexthops"
}

func (s *StaticRoute) validate(operation string) error {
	if s.Prefix == "" {
		return &RequestError{
			StatusCode: "Missing Required Value Prefix",
			Err:        errors.New(operation + " Error"),
		}
	}
	if s.Type != "" && !staticRouteIn(s.Type, "forward", "blackhole", "reject") {
		return &RequestError{
			StatusCode: "Invalid Type " + s.Type + ", must be forward, blackhole or reject",
			Err:        errors.New(operation + " Error"),
		}
	}
	if s.Distance < 0 || s.Distance > 255 {
		return &RequestError{
			StatusCode: "Invalid Distance, must be between 1 and 255",
			Err:        errors.New(operation + " Error"),
		}
	}
	if (s.Type == "" || s.Type == "forward") && s.NextHopIP == "" && s.NextHopInterface == "" {
		return &RequestError{
			StatusCode: "A forward route needs a next hop IP address or interface",
			Err:        errors.New(operation + " Error"),
		}
	}
	return nil
}

func staticRouteIn(value string, allowed ...string) bool {
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}

// Create performs POST to create the static route and its next hop on the given Client object.
func (s *StaticRoute) Create(c *Client) error {
	if err := s.validate("Create"); err != nil {
		return err
	}

	s.uri = "/rest/" + c.Version + "/system/vrfs/" + staticRoutePath(s.vrfName()) + "/static_routes/" + staticRoutePath(s.Prefix)

	postBody, _ := json.Marshal(map[string]interface{}{
		"prefix": s.Prefix,
		"vrf":    "/rest/" + c.Version + "/system/vrfs/" + staticRoutePath(s.vrfName()),
	})

	res := post(c, s.baseURL(c), bytes.NewBuffer(postBody))

	if res.Status != "201 Created" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Create Error"),
		}
	}

	s.materialized = true

	if err := s.createNexthop(c); err != nil {
		// Do not leave a route without next hop behind.
		delete(c, s.routeURL(c))
		s.materialized = false
		return err
	}

	return nil
}

// Update replaces the next hop of the static route, because the type and the
// IP address of a next hop cannot be modified.
func (s *StaticRoute) Update(c *Client) error {
	if err := s.validate("Update"); err != nil {
		return err
	}

	res := delete(c, s.nexthopURL(c)+"/0")
	if res.Status != "204 No Content" && res.Status != "404 Not Found" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Update Error"),
		}
	}

	return s.createNexthop(c)
}

// createNexthop performs POST to create the next hop of the route.
func (s *StaticRoute) createNexthop(c *Client) error {
	route_type := s.Type
	if route_type == "" {
		route_type = "forward"
	}
	distance := s.Distance
	if distance == 0 {
		distance = 1
	}

	nexthop := map[string]interface{}{
		"id":       staticRouteNexthopID,
		"type":     route_type,
		"distance": distance,
	}
	if s.NextHopIP != "" {
		nexthop["ip_address"] = s.NextHopIP
	}
	if s.NextHopInterface != "" {
		nexthop["port"] = "/rest/" + c.Version + "/system/interfaces/" + staticRoutePath(s.NextHopInterface)
	}

	postBody, _ := json.Marshal(nexthop)
	res := post(c, s.nexthopURL(c), bytes.NewBuffer(postBody))

	// Newer API versions call a blackhole route nullroute.
	if res.Status == "400 Bad Request" && route_type == "blackhole" {
		nexthop["type"] = "nullroute"
		postBody, _ = json.Marshal(nexthop)
		res = post(c, s.nexthopURL(c), bytes.NewBuffer(postBody))
	}

	if res.Status != "201 Created" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Create Error"),
		}
	}

	return nil
}

// Delete performs DELETE to remove the static route from the given Client object.
func (s *StaticRoute) Delete(c *Client) error {
	res := delete(c, s.routeURL(c))

	if res.Status != "204 No Content" {
		return &RequestError{
			StatusCode: res.Status,
			Err:        errors.New("Delete Error"),
		}
	}

	s.materialized = false

	return nil
}

// Get performs GET to retrieve the static route and its next hop for the given Client object.
func (s *StaticRoute) Get(c *Client) error {
	s.uri = "/rest/" + c.Version + "/system/vrfs/" + staticRoutePath(s.vrfName()) + "/static_routes/" + staticRoutePath(s.Prefix)

	res, body := get(c, s.routeURL(c))

	if res.Status != "200 OK" {
		s.materialized = false
		return &RequestError{
			StatusCode: res.Status + s.routeURL(c),
			Err:        errors.New("Retrieval Error"),
		}
	}

	s.StaticRouteDetails = body

	s.materialized = true
	s.Type, s.NextHopIP, s.NextHopInterface, s.Distance = "", "", "", 0

	res, nexthop := get(c, s.nexthopURL(c)+"/0")
	if res.Status == "404 Not Found" {
		// A route without next hop was modified outside of this library.
		return nil
	}
	if res.Status != "200 OK" {
		return &RequestError{
			StatusCode: res.Status + s.nexthopURL(c) + "/0",
			Err:        errors.New("Retrieval Error"),
		}
	}

	s.Type, _ = nexthop["type"].(string)
	if s.Type == "nullroute" {
		s.Type = "blackhole"
	}
	s.NextHopIP, _ = nexthop["ip_address"].(string)
	if distance, ok := nexthop["distance"].(float64); ok {
		s.Distance = int(distance)
	}

	// The switch reports the interface as a map from its name to its URI.
	if ports, ok := nexthop["port"].(map[string]interface{}); ok {
		names := []string{}
		for name := range ports {
			names = append(names, name)
		}
		sort.Strings(names)
		if len(names) > 0 {
			s.NextHopInterface = names[0]
		}
	}

	return nil
}

// GetStatus returns True if the static route exists on Client object or False if not.
func (s *StaticRoute) GetStatus() bool {
	return s.materialized
}

// GetURI returns URI of the static route.
func (s *StaticRoute) GetURI() string {
	return s.uri
}
