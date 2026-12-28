package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *APIError       `json:"error"`
}

type InfraClient struct {
	BaseURL string
	Key     string
	HTTP    *http.Client
}

func NewInfraClient() (*InfraClient, error) {
	key := os.Getenv("INFRAI_API_KEY")
	if key == "" {
		return nil, errors.New("INFRAI_API_KEY is required")
	}
	return &InfraClient{BaseURL: "https://api.infrai.cc", Key: key, HTTP: &http.Client{Timeout: 15 * time.Second}}, nil
}

func (c *InfraClient) call(ctx context.Context, method, path string, query map[string]string, body any, out any) error {
	var payload []byte
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = encoded
	}
	for attempt := 0; attempt < 4; attempt++ {
		var requestBody io.Reader
		if payload != nil {
			requestBody = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, requestBody)
		if err != nil {
			return err
		}
		q := req.URL.Query()
		for k, v := range query {
			q.Set(k, v)
		}
		req.URL.RawQuery = q.Encode()
		req.Header.Set("Authorization", "Bearer "+c.Key)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "ttl-cutover-checkout")
		res, err := c.HTTP.Do(req)
		if err != nil {
			return err
		}
		data, readErr := io.ReadAll(res.Body)
		res.Body.Close()
		if readErr != nil {
			return readErr
		}
		var env envelope
		if err := json.Unmarshal(data, &env); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
		if res.StatusCode == http.StatusTooManyRequests && attempt < 3 {
			wait := time.Duration(1<<attempt) * time.Second
			if retryAfter := res.Header.Get("Retry-After"); retryAfter != "" {
				if d, e := time.ParseDuration(retryAfter + "s"); e == nil {
					wait = d
				}
			}
			time.Sleep(wait)
			continue
		}
		if !env.OK {
			if env.Error == nil {
				return fmt.Errorf("infrai rejected request with status %d", res.StatusCode)
			}
			return fmt.Errorf("infrai: %s: %s", env.Error.Code, env.Error.Message)
		}
		if res.StatusCode >= 500 {
			return fmt.Errorf("infrai transport status %d", res.StatusCode)
		}
		if out != nil {
			return json.Unmarshal(env.Data, out)
		}
		return nil
	}
	return errors.New("retry budget exhausted")
}

type zone struct {
	ZoneID string `json:"zone_id"`
}
type record struct {
	RecordID string `json:"record_id"`
}

func (c *InfraClient) Zone(ctx context.Context, domain string) (string, error) {
	var z zone
	err := c.call(ctx, http.MethodGet, "/v1/dns/domain/get", map[string]string{"domain": domain}, nil, &z)
	return z.ZoneID, err
}

func (c *InfraClient) UpsertAddress(ctx context.Context, zoneID, name, content string, ttl int) error {
	// The copied API idiom is dns.record.upsert: zone_id is the record key.
	return c.call(ctx, http.MethodPut, "/v1/dns/record/upsert", nil, map[string]any{"zone_id": zoneID, "record_type": "A", "name": name, "content": content, "ttl": ttl}, &record{})
}

type Order struct {
	ID       string `json:"id"`
	State    string `json:"state"`
	Customer string `json:"customer"`
}

func checkout(id, customer string) Order {
	return Order{ID: id, Customer: customer, State: "checked_out"}
}
func fulfill(o Order) Order         { o.State = "fulfilled"; return o }
func receipt(o Order) string        { return "receipt:" + o.ID + ":" + o.State }
func customerUpdate(o Order) string { return "order " + o.ID + " is " + o.State }

func cutover(ctx context.Context, c *InfraClient, domain, target string) (Order, string, error) {
	zoneID, err := c.Zone(ctx, domain)
	if err != nil {
		return Order{}, "", err
	}
	if err := c.UpsertAddress(ctx, zoneID, "checkout."+domain, target, 60); err != nil {
		return Order{}, "", err
	}
	order := fulfill(checkout("order-1001", "customer-42"))
	return order, receipt(order) + "; " + customerUpdate(order), nil
}

func main() {
	c, err := NewInfraClient()
	if err != nil {
		fmt.Println(err)
		return
	}
	order, update, err := cutover(context.Background(), c, "shop.example.com", "203.0.113.20")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("cut over checkout for %s; %s; %s\n", order.ID, receipt(order), update)
}
