// Package esi looks up character names and portraits from the public EVE APIs.
package esi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	namesURL    = "https://esi.evetech.net/latest/universe/names/"
	portraitURL = "https://images.evetech.net/characters/%s/portrait?size=128"
	userAgent   = "lost-ui (github.com/Gotarr/lost-ui)"
)

// Client caches lookups for the lifetime of the app.
type Client struct {
	http      *http.Client
	mu        sync.Mutex
	names     map[string]string
	portraits map[string][]byte
}

func New() *Client {
	return &Client{
		http:      &http.Client{Timeout: 15 * time.Second},
		names:     map[string]string{},
		portraits: map[string][]byte{},
	}
}

// Names resolves character IDs to names. IDs that cannot be resolved are left out.
func (c *Client) Names(ids []string) map[string]string {
	out := map[string]string{}
	var missing []string
	c.mu.Lock()
	for _, id := range ids {
		if n, ok := c.names[id]; ok {
			out[id] = n
		} else {
			missing = append(missing, id)
		}
	}
	c.mu.Unlock()

	// ESI rejects the whole batch if one ID is invalid, so fall back to single lookups.
	found, err := c.lookup(missing)
	if err != nil {
		found = map[string]string{}
		for _, id := range missing {
			if r, err := c.lookup([]string{id}); err == nil {
				found[id] = r[id]
			}
		}
	}
	c.mu.Lock()
	for id, n := range found {
		c.names[id] = n
		out[id] = n
	}
	c.mu.Unlock()
	return out
}

func (c *Client) lookup(ids []string) (map[string]string, error) {
	out := map[string]string{}
	for len(ids) > 0 {
		n := min(len(ids), 1000) // ESI limit per request
		nums := make([]int64, 0, n)
		for _, id := range ids[:n] {
			v, err := strconv.ParseInt(id, 10, 64)
			if err != nil {
				return nil, err
			}
			nums = append(nums, v)
		}
		ids = ids[n:]
		body, _ := json.Marshal(nums)
		req, _ := http.NewRequest(http.MethodPost, namesURL, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", userAgent)
		resp, err := c.http.Do(req)
		if err != nil {
			return nil, err
		}
		var res []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		}
		err = decode(resp, &res)
		if err != nil {
			return nil, err
		}
		for _, r := range res {
			out[strconv.FormatInt(r.ID, 10)] = r.Name
		}
	}
	return out, nil
}

func decode(resp *http.Response, v any) error {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("esi: %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// Portrait returns the 128px portrait JPEG of a character.
func (c *Client) Portrait(id string) ([]byte, error) {
	c.mu.Lock()
	b, ok := c.portraits[id]
	c.mu.Unlock()
	if ok {
		return b, nil
	}
	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf(portraitURL, id), nil)
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("portrait %s: %s", id, resp.Status)
	}
	b, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.portraits[id] = b
	c.mu.Unlock()
	return b, nil
}
