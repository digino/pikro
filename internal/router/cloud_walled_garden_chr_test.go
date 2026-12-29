//go:build chr

// Connecting to Cloud lets hotspot guests reach Cloud before login, over http
// and https, and disconnecting takes that away, on a RouterOS test router
// (CHR). It installs and removes Cloud on that router:
//
//	make chr7   # or chr6, in another terminal
//	PIKRO_CHR_ADDR=127.0.0.1:18728 go test -tags chr -run TestCloudWalledGardenCHR -v ./internal/router

package router

import (
	"fmt"
	"net"
	"os"
	"testing"
)

func TestCloudWalledGardenCHR(t *testing.T) {
	addr := os.Getenv("PIKRO_CHR_ADDR")
	if addr == "" {
		t.Skip("PIKRO_CHR_ADDR not set")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	if host != "127.0.0.1" && host != "localhost" {
		t.Fatalf("%s is not a router on this machine: this test rewrites the router it runs on", addr)
	}
	var port int
	fmt.Sscan(portStr, &port)
	c := NewClient(host, port, "admin", os.Getenv("PIKRO_CHR_PASS"), false)
	t.Cleanup(func() { c.CloudRemove() })

	const cloudHost = "cloud.example.test"
	count := func(path string) int {
		conn, err := c.connect()
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		r, err := conn.RunArgs([]string{path + "/print", "?comment=" + CloudComment, "?dst-host=" + cloudHost})
		if err != nil {
			t.Fatal(err)
		}
		return len(r.Re)
	}

	// Each step runs on the router as the previous one left it; installing
	// twice must not leave two entries.
	for _, tt := range []struct {
		name string
		run  func() error
		want int
	}{
		{"installed", func() error { return stepErr(c.CloudInstall(":log info test", cloudHost)) }, 1},
		{"installed again", func() error { return stepErr(c.CloudInstall(":log info test", cloudHost)) }, 1},
		{"removed", c.CloudRemove, 0},
	} {
		if err := tt.run(); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		for _, path := range []string{"/ip/hotspot/walled-garden", "/ip/hotspot/walled-garden/ip"} {
			if got := count(path); got != tt.want {
				t.Errorf("%s: %d entries in %s, want %d", tt.name, got, path, tt.want)
			}
		}
	}
}

func stepErr(r SetupStepResult) error {
	if r.Error != "" {
		return fmt.Errorf("%s", r.Error)
	}
	return nil
}
