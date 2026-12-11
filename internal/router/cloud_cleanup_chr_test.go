//go:build chr

// Connecting to Cloud turns on Pikro's cleanup, on a RouterOS test router
// (CHR). It removes and reinstalls that router's cleanup scheduler:
//
//	make chr7   # or chr6, in another terminal
//	PIKRO_CHR_ADDR=127.0.0.1:18728 go test -tags chr -run TestCloudCleanupCHR -v ./internal/router

package router

import (
	"fmt"
	"net"
	"os"
	"testing"
)

func TestCloudCleanupCHR(t *testing.T) {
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
	if err := c.RemoveCleanupScheduler(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.RemoveCleanupScheduler() })

	// Each step runs on the router as the previous one left it.
	for _, tt := range []struct {
		name         string
		before       func()
		skipped      bool
		wantInterval string
	}{
		{"missing: installed", func() {}, false, "1h"},
		{"there: kept", func() {}, true, "1h"},
		{"there with its own interval: kept", func() { c.InstallCleanupScheduler("1d") }, true, "1d"},
	} {
		tt.before()
		res := c.CloudCleanup()
		if res.Error != "" || !res.OK || res.Skipped != tt.skipped {
			t.Fatalf("%s: %+v", tt.name, res)
		}
		installed, interval, err := c.CleanupSchedulerStatus()
		if err != nil || !installed || interval != tt.wantInterval {
			t.Errorf("%s: installed %v, interval %q, %v; want %s", tt.name, installed, interval, err, tt.wantInterval)
		}
	}
}
