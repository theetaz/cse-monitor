package cse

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
)

// ErrEmptyAnnouncement means getAnnouncementById answered without a payload (CSE returns HTTP
// 204 or an empty body for some notices).
var ErrEmptyAnnouncement = errors.New("announcement has no detail payload")

// AnnouncementPayload fetches getAnnouncementById and returns the reqBaseAnnouncement object both
// decoded (for field extraction) and raw (to store, so fields can be re-extracted later without
// another request). Unlike AnnouncementByID it keeps every field, because rights issues, EGMs,
// sub-divisions and listings each use their own field names.
func (c *Client) AnnouncementPayload(ctx context.Context, announcementID int64) (map[string]any, json.RawMessage, error) {
	form := url.Values{"announcementId": {strconv.FormatInt(announcementID, 10)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"getAnnouncementById", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("post getAnnouncementById: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return nil, nil, ErrEmptyAnnouncement
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, nil, fmt.Errorf("read getAnnouncementById: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("post getAnnouncementById: http %d: %s", resp.StatusCode, strings.TrimSpace(string(body[:min(len(body), 200)])))
	}
	return DecodeAnnouncementPayload(body)
}

// DecodeAnnouncementPayload extracts reqBaseAnnouncement from a getAnnouncementById body.
func DecodeAnnouncementPayload(body []byte) (map[string]any, json.RawMessage, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, nil, ErrEmptyAnnouncement
	}
	var env struct {
		Base json.RawMessage `json:"reqBaseAnnouncement"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, nil, fmt.Errorf("decode getAnnouncementById: %w", err)
	}
	if len(env.Base) == 0 || string(env.Base) == "null" {
		return nil, nil, ErrEmptyAnnouncement
	}
	var m map[string]any
	if err := json.Unmarshal(env.Base, &m); err != nil {
		return nil, nil, fmt.Errorf("decode reqBaseAnnouncement: %w", err)
	}
	return m, env.Base, nil
}
