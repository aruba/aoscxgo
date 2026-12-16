package aoscxgo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

// A custom error struct
type RequestError struct {
	StatusCode string

	Err error
}

// A custom error string
func (r *RequestError) Error() string {
	return fmt.Sprintf("Status : %v\nError %v", r.StatusCode, r.Err)
}

// send performs the request. On a transport error (network, TLS, timeout) it
// returns the error together with a response whose Status describes it, so
// callers that only inspect the response report the failure instead of
// crashing on a nil response.
func send(client *Client, req *http.Request) (*http.Response, error) {
	res, err := client.Transport.RoundTrip(req)
	if err != nil {
		return &http.Response{
			Status: "request failed: " + err.Error(),
			Header: http.Header{},
			Body:   http.NoBody,
		}, err
	}
	return res, nil
}

// delete performs DELETE to the given URL and returns the response.
func delete(client *Client, url string) *http.Response {
	req, _ := http.NewRequest("DELETE", url, nil)
	req.Header.Set("accept", "*/*")
	req.Header.Set("x-csrf-token", client.Csrf)
	req.Close = false

	req.AddCookie(client.Cookie)
	res, _ := send(client, req)

	return res
}

// get performs GET to the given URL and returns the data response.
func get(client *Client, url string) (*http.Response, map[string]interface{}) {
	req, _ := http.NewRequest("GET", url, nil)

	req.Header.Set("accept", "*/*")
	req.Header.Set("x-csrf-token", client.Csrf)
	req.Close = false
	req.AddCookie(client.Cookie)
	res, err := send(client, req)

	body := make(map[string]interface{})
	if err == nil {
		json.NewDecoder(res.Body).Decode(&body)
	}

	return res, body
}

// get performs GET to the given URL and returns the data response.
func get_accept_text(client *Client, url string) (*http.Response, error) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Accept", "text/plain")
	// req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("x-csrf-token", client.Csrf)
	req.Close = false
	req.AddCookie(client.Cookie)
	return send(client, req)
}

// get performs GET to the given URL and returns the data response.
func post(client *Client, url string, json_body *bytes.Buffer) *http.Response {
	req, _ := http.NewRequest("POST", url, json_body)
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("x-csrf-token", client.Csrf)
	req.Close = false

	req.AddCookie(client.Cookie)
	res, _ := send(client, req)

	return res
}

// put performs PUT to the given URL and returns the response.
func put(client *Client, url string, json_body *bytes.Buffer) *http.Response {
	req, _ := http.NewRequest("PUT", url, json_body)
	req.Header.Set("accept", "*/*")
	req.Header.Set("x-csrf-token", client.Csrf)
	req.Close = false

	req.AddCookie(client.Cookie)
	res, _ := send(client, req)

	return res
}

// patch performs PATCH to the given URL and returns the response.
func patch(client *Client, url string, json_body *bytes.Buffer) *http.Response {
	req, _ := http.NewRequest("PATCH", url, json_body)
	req.Header.Set("accept", "*/*")
	req.Header.Set("x-csrf-token", client.Csrf)
	req.Close = false

	req.AddCookie(client.Cookie)
	res, _ := send(client, req)

	return res
}
