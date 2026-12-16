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

// The configuration objects with many optional attributes (roles, RADIUS and
// TACACS+ servers, ...) share this engine. The attributes to apply are given
// by their REST name in a Settings map: a string, int or bool value sets the
// attribute, nil clears it, and an attribute that is not in the map is left
// unchanged.

type attributeKind int

const (
	attrString attributeKind = iota
	attrInt
	attrBool
	attrIntList
	attrStringList
	// attrReference is the name of an existing object.
	attrReference
	// attrReferenceMap is a map[string]int from the name of an existing object
	// to a priority.
	attrReferenceMap
	// attrReferenceOrdered is a []string of names of existing objects, the
	// switch keeps their order as numbered keys.
	attrReferenceOrdered
	// attrOrderedList is a []string of values, the switch keeps their order as
	// numbered keys starting at firstIndex.
	attrOrderedList
	// attrIntMap is a map[string]int that is sent as it is, for the groups of
	// settings like the timers.
	attrIntMap
	// attrReferenceList is a []string of names of existing objects, sent as a
	// list of URIs and reported by the switch as a map from the name to the URI.
	attrReferenceList
)

type attributeSpec struct {
	kind attributeKind
	// choices restricts a string attribute.
	choices []string
	// collection is the REST collection of the objects a reference refers to.
	collection string
	// firstIndex is the first numbered key of an ordered list.
	firstIndex int
}

type attributeSpecs map[string]attributeSpec

func objectFail(operation, reason string) error {
	return &RequestError{StatusCode: reason, Err: errors.New(operation + " Error")}
}

func validateSettings(specs attributeSpecs, settings map[string]interface{}, operation string) error {
	for key, value := range settings {
		spec, known := specs[key]
		if !known {
			return objectFail(operation, "Unknown attribute "+key)
		}
		if value == nil {
			continue
		}
		valid := false
		switch spec.kind {
		case attrString, attrReference:
			text, ok := value.(string)
			valid = ok
			if ok && len(spec.choices) > 0 {
				valid = false
				for _, choice := range spec.choices {
					if text == choice {
						valid = true
					}
				}
			}
		case attrInt:
			_, valid = value.(int)
		case attrBool:
			_, valid = value.(bool)
		case attrIntList:
			_, valid = value.([]int)
		case attrStringList, attrReferenceOrdered, attrOrderedList, attrReferenceList:
			_, valid = value.([]string)
		case attrReferenceMap, attrIntMap:
			_, valid = value.(map[string]int)
		}
		if !valid {
			reason := "Invalid value for " + key
			if len(spec.choices) > 0 {
				reason += ", valid values are " + strings.Join(spec.choices, ", ")
			}
			return objectFail(operation, reason)
		}
	}
	return nil
}

func referenceURI(c *Client, collection, name string) string {
	return "/rest/" + c.Version + "/system/" + collection + "/" + url.PathEscape(name)
}

// settingsBody returns the settings as sent to the switch.
func settingsBody(c *Client, specs attributeSpecs, settings map[string]interface{}) map[string]interface{} {
	body := map[string]interface{}{}
	for key, value := range settings {
		spec := specs[key]
		switch typed := value.(type) {
		case string:
			if spec.kind == attrReference {
				value = referenceURI(c, spec.collection, typed)
			}
		case map[string]int:
			if spec.kind == attrReferenceMap {
				uris := map[string]int{}
				for name, priority := range typed {
					uris[referenceURI(c, spec.collection, name)] = priority
				}
				value = uris
			}
		case []string:
			if spec.kind == attrReferenceOrdered || spec.kind == attrOrderedList {
				items := map[string]string{}
				for index, name := range typed {
					if spec.kind == attrReferenceOrdered {
						name = referenceURI(c, spec.collection, name)
					}
					items[strconv.Itoa(index+spec.firstIndex)] = name
				}
				value = items
			} else if spec.kind == attrReferenceList {
				uris := []string{}
				for _, name := range typed {
					uris = append(uris, referenceURI(c, spec.collection, name))
				}
				value = uris
			}
		}
		body[key] = value
	}
	return body
}

// readSettings returns the attributes of the body that are set.
func readSettings(specs attributeSpecs, body map[string]interface{}) map[string]interface{} {
	settings := map[string]interface{}{}
	for key, spec := range specs {
		value := body[key]
		if value == nil {
			continue
		}
		switch spec.kind {
		case attrString:
			if text, ok := value.(string); ok {
				settings[key] = text
			}
		case attrInt:
			if number, ok := value.(float64); ok {
				settings[key] = int(number)
			}
		case attrBool:
			if flag, ok := value.(bool); ok {
				settings[key] = flag
			}
		case attrIntList:
			numbers := []int{}
			if items, ok := value.([]interface{}); ok {
				for _, item := range items {
					if number, ok := item.(float64); ok {
						numbers = append(numbers, int(number))
					}
				}
			}
			sort.Ints(numbers)
			settings[key] = numbers
		case attrStringList:
			names := []string{}
			if items, ok := value.([]interface{}); ok {
				for _, item := range items {
					if name, ok := item.(string); ok {
						names = append(names, name)
					}
				}
			}
			sort.Strings(names)
			settings[key] = names
		case attrReference:
			// The switch reports a reference as a name, or a map from the name to the URI.
			if refs, ok := value.(map[string]interface{}); ok {
				for name := range refs {
					settings[key] = name
				}
			} else if uri, ok := value.(string); ok {
				settings[key] = referenceName(uri)
			}
		case attrReferenceMap:
			priorities := map[string]int{}
			if refs, ok := value.(map[string]interface{}); ok {
				for uri, priority := range refs {
					if number, ok := priority.(float64); ok {
						priorities[referenceName(uri)] = int(number)
					}
				}
			}
			settings[key] = priorities
		case attrIntMap:
			numbers := map[string]int{}
			if items, ok := value.(map[string]interface{}); ok {
				for name, item := range items {
					if number, ok := item.(float64); ok {
						numbers[name] = int(number)
					}
				}
			}
			settings[key] = numbers
		case attrReferenceOrdered, attrOrderedList:
			names := []string{}
			if refs, ok := value.(map[string]interface{}); ok {
				indexes := []string{}
				for index := range refs {
					indexes = append(indexes, index)
				}
				sort.Slice(indexes, func(i, j int) bool {
					if len(indexes[i]) != len(indexes[j]) {
						return len(indexes[i]) < len(indexes[j])
					}
					return indexes[i] < indexes[j]
				})
				for _, index := range indexes {
					if item, ok := refs[index].(string); ok {
						if spec.kind == attrReferenceOrdered {
							item = referenceName(item)
						}
						names = append(names, item)
					}
				}
			}
			settings[key] = names
		case attrReferenceList:
			names := []string{}
			if refs, ok := value.(map[string]interface{}); ok {
				for name := range refs {
					names = append(names, name)
				}
			}
			sort.Strings(names)
			settings[key] = names
		}
	}
	return settings
}

// referenceName returns the name of the object a URI refers to.
func referenceName(uri string) string {
	name := uri[strings.LastIndex(uri, "/")+1:]
	if unescaped, err := url.PathUnescape(name); err == nil {
		return unescaped
	}
	return name
}

// applySettings applies the settings with PUT. The lists and maps of an object
// can only be replaced with PUT, since PATCH only adds elements, so the PUT
// carries the configuration of the object (without the keys) updated with the
// settings.
func applySettings(c *Client, objectURL string, specs attributeSpecs, settings map[string]interface{}, keys []string, operation string) error {
	body := settingsBody(c, specs, settings)
	if len(body) == 0 {
		return nil
	}

	res, current := get(c, objectURL+"?selector=configuration")
	if res.Status != "200 OK" {
		return objectFail(operation, res.Status)
	}
	putBody := map[string]interface{}{}
	for key, value := range current {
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
	for key, value := range body {
		putBody[key] = value
	}
	raw, _ := json.Marshal(putBody)
	res = put(c, objectURL, bytes.NewBuffer(raw))
	if res.Status != "200 OK" && res.Status != "204 No Content" {
		return objectFail(operation, res.Status)
	}
	return nil
}

// createObject performs POST to create the object, then applies the settings.
// A failure removes the object again.
func createObject(c *Client, collectionURL, objectURL string, postBody map[string]interface{}, specs attributeSpecs, settings map[string]interface{}, keys []string) error {
	raw, _ := json.Marshal(postBody)
	res := post(c, collectionURL, bytes.NewBuffer(raw))
	if res.Status != "201 Created" {
		return objectFail("Create", res.Status)
	}
	if err := applySettings(c, objectURL, specs, settings, keys, "Create"); err != nil {
		delete(c, objectURL)
		return err
	}
	return nil
}

// createObjectInPost sends the settings in the POST, which saves a GET and a
// PUT on the switches where each request is slow. When the switch rejects
// them in the POST, it falls back to createObject.
func createObjectInPost(c *Client, collectionURL, objectURL string, postBody map[string]interface{}, specs attributeSpecs, settings map[string]interface{}, keys []string) error {
	set := map[string]interface{}{}
	for key, value := range settings {
		if value != nil {
			set[key] = value
		}
	}
	body := settingsBody(c, specs, set)
	for key, value := range postBody {
		body[key] = value
	}
	raw, _ := json.Marshal(body)
	res := post(c, collectionURL, bytes.NewBuffer(raw))
	if res.Status == "201 Created" {
		return nil
	}
	if len(set) == 0 || !strings.HasPrefix(res.Status, "400") {
		return objectFail("Create", res.Status)
	}
	return createObject(c, collectionURL, objectURL, postBody, specs, settings, keys)
}

func deleteObject(c *Client, objectURL string) error {
	res := delete(c, objectURL)
	if res.Status != "204 No Content" {
		return objectFail("Delete", res.Status)
	}
	return nil
}

// getObject performs GET and returns the body and the attributes that are set.
func getObject(c *Client, objectURL string, specs attributeSpecs) (map[string]interface{}, map[string]interface{}, error) {
	res, body := get(c, objectURL)
	if res.Status != "200 OK" {
		return nil, nil, objectFail("Retrieval", res.Status+objectURL)
	}
	return body, readSettings(specs, body), nil
}

// patchSettings applies the settings with PATCH, for the objects that must not
// be replaced with PUT, like the interfaces and the system. The attributes of
// the object are in the nested map named attribute when it is not empty.
func patchSettings(c *Client, objectURL, attribute string, specs attributeSpecs, settings map[string]interface{}, operation string) error {
	body := settingsBody(c, specs, settings)
	if len(body) == 0 {
		return nil
	}
	if attribute != "" {
		body = map[string]interface{}{attribute: body}
	}
	raw, _ := json.Marshal(body)
	res := patch(c, objectURL, bytes.NewBuffer(raw))
	if res.Status != "204 No Content" {
		return objectFail(operation, res.Status)
	}
	return nil
}

// getAttributes performs GET of the attributes of the specs, or of the nested
// map named attribute when it is not empty, and returns the ones that are set.
func getAttributes(c *Client, objectURL, attribute string, specs attributeSpecs) (map[string]interface{}, error) {
	query := "?selector=configuration"
	if attribute != "" {
		query = "?attributes=" + attribute
	} else {
		keys := []string{}
		for key := range specs {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		query = "?selector=configuration&attributes=" + strings.Join(keys, ",")
	}
	res, body := get(c, objectURL+query)
	if res.Status != "200 OK" {
		return nil, objectFail("Retrieval", res.Status+objectURL)
	}
	if attribute != "" {
		nested, _ := body[attribute].(map[string]interface{})
		body = nested
	}
	return readSettings(specs, body), nil
}
