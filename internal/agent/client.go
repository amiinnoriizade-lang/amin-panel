package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	base  string
	token string
	http  *http.Client
}

type envelope struct {
	Success bool            `json:"success"`
	Msg     string          `json:"msg"`
	Obj     json.RawMessage `json:"obj"`
}

func NewClient(address string, port int, useTLS bool, token string) (*Client, error) {
	host := strings.TrimSpace(address)
	if net.ParseIP(host) == nil || port < 1 || port > 65535 || len(token) < 32 {
		return nil, errors.New("invalid agent endpoint or token")
	}
	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	return &Client{
		base: scheme + "://" + net.JoinHostPort(host, strconv.Itoa(port)),
		token: token,
		http: &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (c *Client) request(method, path string, body json.RawMessage) (json.RawMessage, error) {
	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out envelope
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("agent returned invalid JSON (HTTP %d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !out.Success {
		message := strings.TrimSpace(out.Msg)
		if message == "" {
			message = "agent request failed"
		}
		return nil, fmt.Errorf("agent HTTP %d: %s", resp.StatusCode, message)
	}
	if len(out.Obj) == 0 || string(out.Obj) == "null" {
		return json.RawMessage("{}"), nil
	}
	return out.Obj, nil
}

func (c *Client) Capabilities() (json.RawMessage, error) {
	return c.request(http.MethodGet, "/api/v1/capabilities", nil)
}

func (c *Client) System() (json.RawMessage, error) {
	return c.request(http.MethodGet, "/api/v1/system", nil)
}

func (c *Client) ListInbounds() (json.RawMessage, error) {
	return c.request(http.MethodGet, "/api/v1/inbounds", nil)
}

func (c *Client) AddInbound(inbound json.RawMessage) error {
	if !json.Valid(inbound) {
		return errors.New("inbound must be valid JSON")
	}
	_, err := c.request(http.MethodPost, "/api/v1/inbounds", inbound)
	return err
}

func (c *Client) DeleteInbound(tag string) error {
	if !validTag(tag) {
		return errors.New("invalid inbound tag")
	}
	_, err := c.request(http.MethodDelete, "/api/v1/inbounds/"+url.PathEscape(tag), nil)
	return err
}

func (c *Client) AddClient(tag string, client json.RawMessage) error {
	if !validTag(tag) || !json.Valid(client) {
		return errors.New("invalid inbound tag or client JSON")
	}
	_, err := c.request(http.MethodPost, "/api/v1/inbounds/"+url.PathEscape(tag)+"/clients", client)
	return err
}

func (c *Client) DeleteClient(tag, email string) error {
	if !validTag(tag) || strings.TrimSpace(email) == "" || len(email) > 128 || strings.ContainsAny(email, "\r\n") {
		return errors.New("invalid inbound tag or client email")
	}
	query := url.Values{}
	query.Set("email", email)
	_, err := c.request(http.MethodDelete, "/api/v1/inbounds/"+url.PathEscape(tag)+"/clients?"+query.Encode(), nil)
	return err
}

func validTag(tag string) bool {
	if len(tag) < 1 || len(tag) > 64 {
		return false
	}
	for _, r := range tag {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '.' || r == '-') {
			return false
		}
	}
	return true
}
