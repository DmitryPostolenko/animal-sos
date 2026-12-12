package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

var httpClient = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{MaxIdleConns: clients, MaxIdleConnsPerHost: clients},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type reply struct {
	status  int
	body    []byte
	cache   string
	latency time.Duration
	ended   time.Time
}

func call(ctx context.Context, method, path, token, ifMatch string, body any) (reply, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return reply{}, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, api+path, reader)
	if err != nil {
		return reply{}, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if method == "POST" {
		req.Header.Set("Idempotency-Key", newID())
	}
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	start := time.Now()
	res, err := httpClient.Do(req)
	if err != nil {
		return reply{}, errors.New("local HTTP request failed")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	end := time.Now()
	return reply{res.StatusCode, data, res.Header.Get("Cache-Control"), end.Sub(start), end}, err
}

func (r reply) expect(status int) error {
	if r.status == status {
		return nil
	}
	var problem struct{ Error struct{ Code string } }
	json.Unmarshal(r.body, &problem)
	return fmt.Errorf("HTTP %d (%s), want %d", r.status, problem.Error.Code, status)
}
