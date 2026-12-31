package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"hubleys/internal/envconfig"
)

// hubleys-healthcheck is a minimal binary that checks the health of a running
// hubleys server. Used as Docker HEALTHCHECK CMD in scratch-based images
// where curl is unavailable.
//
// Exit code 0 = healthy, 1 = unhealthy.
func main() {
	envCfg, err := envconfig.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: config error: %v\n", err)
		os.Exit(1)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "http://localhost:3000/healthcheck", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: building request: %v\n", err)
		os.Exit(1)
	}
	// The user middleware requires the userid header.
	req.Header.Set(envCfg.HTTPHeaderUserID, "healthcheck")

	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: request failed: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "healthcheck: status %d\n", resp.StatusCode)
		os.Exit(1)
	}
	os.Exit(0)
}
