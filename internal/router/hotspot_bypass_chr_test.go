//go:build chr

// Letting the technician's computer through the hotspot, on a RouterOS test
// router (CHR). It also tears down Pikro's hotspot setup on that router:
//
//	make chr7   # or chr6, in another terminal
//	PIKRO_CHR_ADDR=127.0.0.1:18728 PIKRO_CHR_PASS=<admin password> \
//	  go test -tags chr -run TestBypassComputerCHR -v ./internal/router

package router

import (
	"fmt"
	"net"
	"os"
	"testing"
)

func TestBypassComputerCHR(t *testing.T) {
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
	conn, err := c.connect()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	bindings := func() []map[string]string {
		r, err := conn.Run("/ip/hotspot/ip-binding/print", "?comment=pikro-pc")
		if err != nil {
			t.Fatal(err)
		}
		var out []map[string]string
		for _, s := range r.Re {
			out = append(out, s.Map)
		}
		return out
	}

	cases := []struct {
		name, ip    string
		wantBinding bool
	}{
		// QEMU's gateway: the router sees the API coming from it, so it has an ARP entry.
		{"computer on a router network", "10.0.2.2", true},
		{"computer the router can't see", "198.51.100.7", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c.TeardownHotspot()
			step := c.stepBypassComputer(tc.ip)
			if !step.OK {
				t.Fatalf("step failed: %+v", step)
			}
			got := bindings()
			if !tc.wantBinding {
				if len(got) != 0 || !step.Skipped {
					t.Fatalf("want no binding and a skipped step, got %v %+v", got, step)
				}
				return
			}
			if len(got) != 1 || got[0]["type"] != "bypassed" || got[0]["mac-address"] == "" {
				t.Fatalf("want one bypassed binding by MAC, got %v", got)
			}
			if again := c.stepBypassComputer(tc.ip); !again.OK || !again.Skipped || len(bindings()) != 1 {
				t.Fatalf("second run should be skipped without a second binding: %+v %v", again, bindings())
			}
			c.TeardownHotspot()
			if got := bindings(); len(got) != 0 {
				t.Fatalf("teardown left %v", got)
			}
		})
	}
}
