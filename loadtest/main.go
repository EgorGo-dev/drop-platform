package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"sync"
	"time"
)

var httpClient = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        500,
		MaxIdleConnsPerHost: 500,
	},
}

type createDropRequest struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	CodePrefix  string   `json:"code_prefix"`
	TotalCount  int      `json:"total_count"`
	Tags        []string `json:"tags"`
}

type createDropResponse struct {
	ID   json.RawMessage `json:"id"`
	Drop struct {
		ID json.RawMessage `json:"id"`
	} `json:"drop"`
}

type authRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type authResponse struct {
	Token       string `json:"token"`
	AccessToken string `json:"access_token"`
}

type claimResponse struct {
	PromoCode string `json:"promo_code"`
	Code      string `json:"code"`
}

func endpoint(base, path string) string {
	return string(bytes.TrimRight([]byte(base), "/")) + path
}

func normalizeID(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return ""
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return ""
		}
		return s
	}
	return string(raw)
}

func createDrop(baseURL, adminToken string, codes int) (string, error) {
	payload, err := json.Marshal(createDropRequest{
		Title:       "Loadtest",
		Description: "test",
		CodePrefix:  "LOAD",
		TotalCount:  codes,
		Tags:        []string{"loadtest"},
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest(http.MethodPost, endpoint(baseURL, "/api/v1/drops"), bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Admin-Token", adminToken)

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("create drop: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("create drop: status %d: %s", resp.StatusCode, bytes.TrimSpace(msg))
	}

	var out createDropResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("create drop: decode: %w", err)
	}

	id := normalizeID(out.ID)
	if id == "" {
		id = normalizeID(out.Drop.ID)
	}
	if id == "" {
		return "", fmt.Errorf("create drop: empty id in response")
	}
	return id, nil
}

func registerUser(baseURL, email string) (string, error) {
	payload, err := json.Marshal(authRequest{Email: email, Password: "password123"})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest(http.MethodPost, endpoint(baseURL, "/api/v1/auth/register"), bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, bytes.TrimSpace(msg))
	}

	var out authResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decode: %w", err)
	}

	token := out.Token
	if token == "" {
		token = out.AccessToken
	}
	if token == "" {
		return "", fmt.Errorf("empty token in response")
	}
	return token, nil
}

func registerUsers(baseURL string, users int) ([]string, error) {
	tokens := make([]string, users)
	for idx := 0; idx < users; idx++ {
		email := fmt.Sprintf("user_%d_%d@loadtest.local", time.Now().UnixNano(), idx)
		token, err := registerUser(baseURL, email)
		if err != nil {
			return nil, fmt.Errorf("register user %d: %w", idx, err)
		}
		tokens[idx] = token
	}
	return tokens, nil
}

func main() {
	baseURL := flag.String("url", "http://localhost:8080", "service base URL")
	adminToken := flag.String("admin-token", "dev-admin-token", "admin token for drop creation")
	users := flag.Int("users", 200, "number of concurrent users")
	codes := flag.Int("codes", 100, "number of promo codes in the drop")
	flag.Parse()

	if *users <= 0 {
		log.Fatal("users must be greater than zero")
	}
	if *codes <= 0 {
		log.Fatal("codes must be greater than zero")
	}

	dropID, err := createDrop(*baseURL, *adminToken, *codes)
	if err != nil {
		log.Fatal(err)
	}

	tokens, err := registerUsers(*baseURL, *users)
	if err != nil {
		log.Fatal(err)
	}

	latencies := make([]time.Duration, *users)
	statusCodes := make([]int, *users)
	uniqueCodes := make(map[string]struct{})
	var mu sync.Mutex
	var wg sync.WaitGroup
	start := make(chan struct{})
	claimURL := endpoint(*baseURL, "/api/v1/drops/"+dropID+"/claim")

	for i := 0; i < *users; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start

			reqStart := time.Now()
			req, err := http.NewRequest(http.MethodPost, claimURL, nil)
			if err != nil {
				latencies[idx] = time.Since(reqStart)
				statusCodes[idx] = 0
				return
			}
			req.Header.Set("Authorization", "Bearer "+tokens[idx])

			resp, err := httpClient.Do(req)
			if err != nil {
				latencies[idx] = time.Since(reqStart)
				statusCodes[idx] = 0
				return
			}
			defer resp.Body.Close()

			statusCodes[idx] = resp.StatusCode
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				var payload claimResponse
				if decodeErr := json.NewDecoder(resp.Body).Decode(&payload); decodeErr == nil {
					code := payload.PromoCode
					if code == "" {
						code = payload.Code
					}
					if code != "" {
						mu.Lock()
						uniqueCodes[code] = struct{}{}
						mu.Unlock()
					}
				}
			}
			_, _ = io.Copy(io.Discard, resp.Body)

			latencies[idx] = time.Since(reqStart)
		}(i)
	}

	globalStart := time.Now()
	close(start)
	wg.Wait()
	totalDuration := time.Since(globalStart)

	var success, rateLimited, netErrors, otherErrors int
	for _, status := range statusCodes {
		switch {
		case status >= 200 && status < 300:
			success++
		case status == 0:
			netErrors++
		case status == http.StatusConflict || status == http.StatusBadRequest ||
			status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable:
			rateLimited++
		default:
			otherErrors++
		}
	}

	var p95 time.Duration
	if len(latencies) > 0 {
		sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
		p95 = latencies[int(float64(len(latencies)-1)*0.95)]
	}

	unique := len(uniqueCodes)
	duplicates := success - unique
	var rps float64
	if totalDuration > 0 {
		rps = float64(*users) / totalDuration.Seconds()
	}

	fmt.Printf("RPS: %.2f\n", rps)
	fmt.Printf("p95 Latency: %d ms\n", p95.Milliseconds())
	fmt.Printf("Success (2xx): %d\n", success)
	fmt.Printf("Rate Limited / Sold Out (409/400/429/503): %d\n", rateLimited)
	fmt.Printf("Network Errors: %d\n", netErrors)
	fmt.Printf("Other Errors: %d\n", otherErrors)
	fmt.Printf("Unique Codes: %d\n", unique)
	fmt.Printf("Duplicates: %d\n", duplicates)
}
