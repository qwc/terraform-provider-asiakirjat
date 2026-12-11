// Package client talks to the Asiakirjat management API (/api/manage/).
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client calls one Asiakirjat instance with a manage-scoped token.
type Client struct {
	base  string
	token string
	http  *http.Client
	// UserAgent identifies the provider in the server's request log.
	UserAgent string
}

// New returns a client for the instance at baseURL, e.g.
// https://docs.example.com or https://example.com/docs.
func New(baseURL, token string) *Client {
	return &Client{
		base:      strings.TrimRight(baseURL, "/"),
		token:     token,
		http:      &http.Client{Timeout: 60 * time.Second},
		UserAgent: "terraform-provider-asiakirjat",
	}
}

// APIError is a non-2xx answer from the server.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("asiakirjat: HTTP %d: %s", e.Status, e.Message)
}

// IsNotFound reports whether err is a 404, i.e. the object is gone.
func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+"/api/manage"+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.UserAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Error string `json:"error"`
		}
		msg := strings.TrimSpace(string(data))
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			msg = e.Error
		}
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			msg += " (check the provider's token)"
		case http.StatusForbidden:
			msg += " (the token needs the manage scope and an instance-administrator robot)"
		}
		return &APIError{Status: resp.StatusCode, Message: msg}
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("asiakirjat: decoding %s %s: %w", method, path, err)
		}
	}
	return nil
}

func idPath(kind string, id int64) string { return "/" + kind + "/" + strconv.FormatInt(id, 10) }

// lookup lists kind filtered by one query parameter and expects at most one.
func lookup[T any](ctx context.Context, c *Client, kind, param, value string) (*T, error) {
	var list []T
	if err := c.do(ctx, http.MethodGet, "/"+kind+"?"+url.Values{param: {value}}.Encode(), nil, &list); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, &APIError{Status: http.StatusNotFound, Message: fmt.Sprintf("no %s with %s %q", kind, param, value)}
	}
	return &list[0], nil
}

func forceQuery(force bool) string {
	if force {
		return "?force=true"
	}
	return ""
}
