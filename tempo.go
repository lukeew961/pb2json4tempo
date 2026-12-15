package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func fetchTrace(baseURL, username, password, traceID string, v2 bool) ([]byte, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("TEMPO_URL must be an absolute URL, got %q", baseURL)
	}
	u.User = nil

	path := "/api/traces/"
	if v2 {
		path = "/api/v2/traces/"
	}
	u.Path = strings.TrimRight(u.Path, "/") + path + url.PathEscape(traceID)
	u.RawQuery = ""

	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(username, password)
	req.Header.Set("Accept", "application/protobuf")

	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("trace %s not found", traceID)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tempo returned %s: %s", resp.Status, snippet(body))
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("tempo returned an empty body")
	}
	return body, nil
}

func snippet(body []byte) string {
	text := strings.TrimSpace(string(body))
	if len(text) > 512 {
		text = text[:512]
	}
	if text == "" {
		return "(empty body)"
	}
	return text
}
