package router

import (
	"fmt"
	"net"
	"regexp"
	"strings"
)

// ─── Preflight types ──────────────────────────────────────────────────────────

type InterfaceInfo struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Running bool   `json:"running"`
	Comment string `json:"comment"`
}

type PreflightResult struct {
	Interfaces     []InterfaceInfo `json:"interfaces"`
	HotspotExists  bool            `json:"hotspotExists"`
	HotspotOnIface string          `json:"hotspotOnIface"`
	HotspotName    string          `json:"hotspotName"`
	HotspotProfile string          `json:"hotspotProfile"`
	HotspotDNSName string          `json:"hotspotDnsName"`
	HotspotAddPool string          `json:"hotspotAddressPool"`
	// HotspotAddress is the hotspot interface's own IP: the login page answers
	// on it even when no dns-name is set.
	HotspotAddress string `json:"hotspotAddress"`
}

// addressIP strips the prefix length RouterOS puts on interface addresses
// ("10.5.50.1/24" -> "10.5.50.1").
func addressIP(addr string) string {
	ip, _, _ := strings.Cut(addr, "/")
	return ip
}

// ─── Setup types ──────────────────────────────────────────────────────────────

type SetupRequest struct {
	LANIface    string `json:"lanIface"`
	WANIface    string `json:"wanIface"`
	Subnet      string `json:"subnet"`
	HotspotName string `json:"hotspotName"` // user-chosen label, e.g. "myspot" -> DNS: myspot + Extension
	// Extension is the DNS TLD appended to HotspotName, e.g. ".spot". Defaults
	// to ".spot" when empty.
	Extension       string   `json:"extension,omitempty"`
	NewBridgeName   string   `json:"newBridgeName,omitempty"`
	BridgePorts     []string `json:"bridgePorts,omitempty"`
	CleanupInterval string   `json:"cleanupInterval,omitempty"`
	// Pages are Pikro's guest pages, rendered by the frontend like those of
	// Settings > Login page.
	Pages LoginPageContent `json:"pages"`
}

type SetupStepResult struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Skipped bool   `json:"skipped,omitempty"`
	Warning string `json:"warning,omitempty"` // OK, but something the user should know
}

type SetupResult struct {
	Steps   []SetupStepResult `json:"steps"`
	Success bool              `json:"success"`
}

// ─── Preflight ────────────────────────────────────────────────────────────────

// HotspotPreflight checks for existing hotspot config and lists interfaces.
func (c *Client) HotspotPreflight() (*PreflightResult, error) {
	conn, err := c.connect()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	// Fetch all interfaces
	ifaceReply, err := conn.Run("/interface/print")
	if err != nil {
		return nil, fmt.Errorf("interface/print: %w", err)
	}

	var ifaces []InterfaceInfo
	for _, s := range ifaceReply.Re {
		ifaces = append(ifaces, InterfaceInfo{
			Name:    s.Map["name"],
			Type:    s.Map["type"],
			Running: s.Map["running"] == "true",
			Comment: s.Map["comment"],
		})
	}

	// Check for existing hotspot
	hsReply, err := conn.Run("/ip/hotspot/print")
	if err != nil {
		return nil, fmt.Errorf("hotspot/print: %w", err)
	}

	result := &PreflightResult{Interfaces: ifaces}
	if len(hsReply.Re) == 0 {
		return result, nil
	}

	hs := hsReply.Re[0].Map
	result.HotspotExists = true
	result.HotspotOnIface = hs["interface"]
	result.HotspotName = hs["name"]
	result.HotspotProfile = hs["profile"]
	result.HotspotAddPool = hs["address-pool"]

	// Fetch the hotspot server profile to get dns-name
	profileName := result.HotspotProfile
	if profileName == "" {
		profileName = "default" // RouterOS default profile name
	}
	profReply, err := conn.RunArgs([]string{
		"/ip/hotspot/profile/print",
		"?name=" + profileName,
	})
	if err == nil && len(profReply.Re) > 0 {
		result.HotspotDNSName = profReply.Re[0].Map["dns-name"]
	}

	addrReply, err := conn.RunArgs([]string{
		"/ip/address/print",
		"?interface=" + result.HotspotOnIface,
	})
	if err == nil && len(addrReply.Re) > 0 {
		result.HotspotAddress = addressIP(addrReply.Re[0].Map["address"])
	}

	return result, nil
}

// ─── Setup orchestrator ───────────────────────────────────────────────────────

var validIfaceName = regexp.MustCompile(`^[a-zA-Z0-9_\-\.]+$`)
var validHotspotName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9\-]{0,61}$`)

// validExtensions are the DNS TLDs users may pick for their hotspot's login
// domain. Kept to a fixed set since these are fake/local-only TLDs resolved
// by the router's own DNS, not real ones.
var validExtensions = map[string]bool{
	".spot": true, ".hotspot": true,
}

// SetupHotspot runs all setup steps and always returns a populated SetupResult.
// It returns (nil, err) only for a connection failure or invalid subnet.
func (c *Client) SetupHotspot(req SetupRequest) (*SetupResult, error) {
	if !validIfaceName.MatchString(req.LANIface) || !validIfaceName.MatchString(req.WANIface) {
		return nil, fmt.Errorf("invalid interface name")
	}

	gw, poolStart, poolEnd, ipWithPrefix, networkAddr, err := subnetDetails(req.Subnet)
	if err != nil {
		return &SetupResult{
			Steps: []SetupStepResult{{Name: "Parse subnet", OK: false, Error: err.Error()}},
		}, nil
	}

	// Build DNS name: user label + chosen TLD
	dnsName := ""
	if req.HotspotName != "" {
		if !validHotspotName.MatchString(req.HotspotName) {
			return nil, fmt.Errorf("invalid hotspot name: use letters, numbers and hyphens only")
		}
		ext := req.Extension
		if ext == "" {
			ext = ".spot"
		}
		if !validExtensions[ext] {
			return nil, fmt.Errorf("invalid extension: must be .spot or .hotspot")
		}
		dnsName = req.HotspotName + ext
	}

	poolName := "hotspot-pool"
	profileName := "pikro-profile"
	dhcpName := "hotspot-dhcp"
	hotspotName := "hotspot1"

	var steps []SetupStepResult
	run := func(s SetupStepResult) {
		steps = append(steps, s)
	}

	// A router that already has a DHCP server bound to this interface (e.g.
	// RouterOS's own factory "defconf" server after a normal reset) must not
	// get a second, separate pool layered on top — its range would overlap
	// the existing pool on the same subnet, and the hotspot would end up
	// pointed at a pool no active DHCP server is actually issuing leases
	// from. Detect and reuse it instead. Checked before stepAssignIP so a
	// subnet mismatch is caught before adding a second, wrong IP address to
	// the interface.
	existing, hasExistingDHCP := c.existingDHCPPool(req.LANIface)
	if hasExistingDHCP && existing.subnet != networkAddr {
		return &SetupResult{
			Steps: []SetupStepResult{{
				Name: "Create DHCP network",
				Error: fmt.Sprintf(
					"%s already has a DHCP server for %s, but you entered %s — "+
						"use %s as the subnet, or remove the existing DHCP server first",
					req.LANIface, existing.subnet, networkAddr, existing.subnet,
				),
			}},
		}, nil
	}

	if req.NewBridgeName != "" {
		run(c.stepCreateBridge(req.NewBridgeName, req.BridgePorts))
	}
	run(c.stepAssignIP(req.LANIface, ipWithPrefix))

	if hasExistingDHCP {
		poolName = existing.poolName
		steps = append(steps, SetupStepResult{
			Name: "Create IP pool", OK: true, Skipped: true,
		}, SetupStepResult{
			Name: "Create DHCP network", OK: true, Skipped: true,
		}, SetupStepResult{
			Name: "Create DHCP server", OK: true, Skipped: true,
		})
	} else {
		run(c.stepCreateIPPool(poolName, poolStart, poolEnd))
		run(c.stepCreateDHCPNetwork(networkAddr, gw))
		run(c.stepCreateDHCPServer(dhcpName, req.LANIface, poolName))
	}
	run(c.stepCreateHotspotProfile(profileName, gw, dnsName))
	// Let this computer through BEFORE the hotspot goes live, or Pikro locks itself out
	run(c.stepBypassComputer(c.localIP()))
	run(c.stepEnableHotspot(hotspotName, req.LANIface, poolName, profileName))
	run(c.stepAddNATMasquerade(req.WANIface))
	run(c.stepEnableDNS())
	cleanupInterval := req.CleanupInterval
	if cleanupInterval == "" {
		cleanupInterval = defaultCleanupInterval
	}
	run(c.stepInstallCleanupScheduler(cleanupInterval))
	// Upload the custom login page last: the hotspot/ directory only exists
	// once the hotspot server is active, and if this fails, everything else
	// (network, NAT, DNS, cleanup) is already correctly configured — the
	// hotspot just falls back to RouterOS's own default login page.
	run(c.stepUploadLoginPage(profileName, req.Pages))

	success := true
	for _, s := range steps {
		if !s.OK && !s.Skipped {
			success = false
			break
		}
	}
	return &SetupResult{Steps: steps, Success: success}, nil
}

// ─── Setup steps ─────────────────────────────────────────────────────────────

// isAlreadyExists returns true for RouterOS "already have such" / "already exists" errors.
// These mean the resource is already present — we treat them as Skipped (idempotent).
func isAlreadyExists(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return containsStr(msg, "already have such") ||
		containsStr(msg, "already exists") ||
		containsStr(msg, "such network already exists") ||
		containsStr(msg, "server or relay with such interface already exists") ||
		containsStr(msg, "pool with such name exists")
}

func containsStr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// stepCreateBridge creates a new bridge interface and adds the given ports
// to it — for a bare router with no existing bridge/wlan interface to use
// as the hotspot LAN. Idempotent: an existing bridge/port with the same
// name is treated as already done, not an error.
func (c *Client) stepCreateBridge(bridgeName string, ports []string) SetupStepResult {
	name := "Create bridge"
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	defer conn.Close()

	_, err = conn.RunArgs([]string{"/interface/bridge/add", "=name=" + bridgeName})
	if err != nil && !isAlreadyExists(err) {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	bridgeAlreadyExisted := isAlreadyExists(err)

	var firstErr error
	for _, port := range ports {
		_, perr := conn.RunArgs([]string{
			"/interface/bridge/port/add",
			"=bridge=" + bridgeName,
			"=interface=" + port,
		})
		if perr != nil && !isAlreadyExists(perr) && firstErr == nil {
			firstErr = fmt.Errorf("add port %s: %w", port, perr)
		}
	}
	if firstErr != nil {
		return SetupStepResult{Name: name, Error: firstErr.Error()}
	}
	return SetupStepResult{Name: name, OK: true, Skipped: bridgeAlreadyExisted}
}

func (c *Client) stepAssignIP(iface, ipWithPrefix string) SetupStepResult {
	name := "Assign IP to LAN interface"
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	defer conn.Close()
	_, err = conn.RunArgs([]string{"/ip/address/add", "=interface=" + iface, "=address=" + ipWithPrefix})
	if err != nil {
		if isAlreadyExists(err) {
			return SetupStepResult{Name: name, OK: true, Skipped: true}
		}
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	return SetupStepResult{Name: name, OK: true}
}

func (c *Client) stepCreateIPPool(poolName, start, end string) SetupStepResult {
	name := "Create IP pool"
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	defer conn.Close()
	_, err = conn.RunArgs([]string{"/ip/pool/add", "=name=" + poolName, "=ranges=" + start + "-" + end})
	if err != nil {
		if isAlreadyExists(err) {
			return SetupStepResult{Name: name, OK: true, Skipped: true}
		}
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	return SetupStepResult{Name: name, OK: true}
}

func (c *Client) stepCreateDHCPNetwork(networkCIDR, gateway string) SetupStepResult {
	name := "Create DHCP network"
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	defer conn.Close()
	_, err = conn.RunArgs([]string{
		"/ip/dhcp-server/network/add",
		"=address=" + networkCIDR,
		"=gateway=" + gateway,
		"=dns-server=" + gateway,
	})
	if err != nil {
		if isAlreadyExists(err) {
			return SetupStepResult{Name: name, OK: true, Skipped: true}
		}
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	return SetupStepResult{Name: name, OK: true}
}

func (c *Client) stepCreateDHCPServer(dhcpName, iface, poolName string) SetupStepResult {
	name := "Create DHCP server"
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	defer conn.Close()
	_, err = conn.RunArgs([]string{
		"/ip/dhcp-server/add",
		"=name=" + dhcpName,
		"=interface=" + iface,
		"=address-pool=" + poolName,
		"=disabled=no",
	})
	if err != nil {
		if isAlreadyExists(err) {
			return SetupStepResult{Name: name, OK: true, Skipped: true}
		}
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	return SetupStepResult{Name: name, OK: true}
}

// existingDHCPServer describes a DHCP server already bound to the chosen
// LAN interface, found by existingDHCPPool.
type existingDHCPServer struct {
	poolName string
	subnet   string // e.g. "192.168.88.0/24", from the interface's own address
}

// DHCPCheckResult reports whether a DHCP server is already bound to a
// candidate LAN interface, for the setup wizard's Subnet step.
type DHCPCheckResult struct {
	Exists bool   `json:"exists"`
	Subnet string `json:"subnet,omitempty"`
}

// CheckExistingDHCP checks whether iface already has a DHCP server bound to
// it, and if so, the subnet it serves — so the setup wizard can show this to
// the user before they type a subnet, rather than failing after Run Setup.
func (c *Client) CheckExistingDHCP(iface string) (*DHCPCheckResult, error) {
	if !validIfaceName.MatchString(iface) {
		return nil, fmt.Errorf("invalid interface name")
	}
	existing, ok := c.existingDHCPPool(iface)
	if !ok {
		return &DHCPCheckResult{Exists: false}, nil
	}
	return &DHCPCheckResult{Exists: true, Subnet: existing.subnet}, nil
}

// existingDHCPPool returns the address-pool name and subnet of a DHCP server
// already bound to iface, if one exists. Connection errors are treated as
// "not found" — the normal create-new-pool path will then surface any real
// connectivity problem with its own clearer error.
func (c *Client) existingDHCPPool(iface string) (*existingDHCPServer, bool) {
	conn, err := c.connect()
	if err != nil {
		return nil, false
	}
	defer conn.Close()

	reply, err := conn.RunArgs([]string{"/ip/dhcp-server/print", "?interface=" + iface})
	if err != nil || len(reply.Re) == 0 {
		return nil, false
	}
	pool := reply.Re[0].Map["address-pool"]
	if pool == "" {
		return nil, false
	}

	// The interface's own assigned address is the authoritative subnet the
	// existing DHCP server actually serves.
	addrReply, err := conn.RunArgs([]string{"/ip/address/print", "?interface=" + iface})
	if err != nil || len(addrReply.Re) == 0 {
		return nil, false
	}
	_, ipNet, err := net.ParseCIDR(addrReply.Re[0].Map["address"])
	if err != nil {
		return nil, false
	}

	return &existingDHCPServer{poolName: pool, subnet: ipNet.String()}, true
}

func (c *Client) stepCreateHotspotProfile(profileName, gateway, dnsName string) SetupStepResult {
	name := "Create hotspot profile"
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	defer conn.Close()

	args := []string{
		"/ip/hotspot/profile/add",
		"=name=" + profileName,
		"=hotspot-address=" + gateway,
		"=login-by=cookie,http-chap,http-pap,mac-cookie",
	}
	if dnsName != "" {
		args = append(args, "=dns-name="+dnsName)
	}
	if _, err = conn.RunArgs(args); err != nil {
		if !isAlreadyExists(err) {
			return SetupStepResult{Name: name, Error: err.Error()}
		}
		// Profile exists — update dns-name and login-by so re-runs apply changes.
		// numbers= expects a positional index, not a name — resolve .id first.
		profReply, perr := conn.RunArgs([]string{
			"/ip/hotspot/profile/print",
			"?name=" + profileName,
		})
		if perr != nil || len(profReply.Re) == 0 {
			return SetupStepResult{Name: name, Error: fmt.Sprintf("hotspot profile %q not found", profileName)}
		}
		setArgs := []string{
			"/ip/hotspot/profile/set",
			"=.id=" + profReply.Re[0].Map[".id"],
			"=login-by=cookie,http-chap,http-pap,mac-cookie",
		}
		if dnsName != "" {
			setArgs = append(setArgs, "=dns-name="+dnsName)
		}
		if _, serr := conn.RunArgs(setArgs); serr != nil {
			return SetupStepResult{Name: name, Error: serr.Error()}
		}
		return SetupStepResult{Name: name, OK: true, Skipped: true}
	}
	return SetupStepResult{Name: name, OK: true}
}

// defaultCleanupInterval is how often the cleanup runs unless chosen.
const defaultCleanupInterval = "1h"

// stepInstallCleanupScheduler installs the cleanup scheduler at the given
// interval. Surfaces real failures (e.g. RouterOS 7.17+ device-mode blocking
// the scheduler) instead of masking them as skipped, so the wizard result can
// tell the user cleanup genuinely isn't protecting their vouchers yet.
func (c *Client) stepInstallCleanupScheduler(interval string) SetupStepResult {
	name := "Install cleanup scheduler"
	if err := c.InstallCleanupScheduler(interval); err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	return SetupStepResult{Name: name, OK: true}
}

// stepUploadLoginPage uploads the Pikro login page after the hotspot server
// is active (the hotspot/ directory only exists once /ip/hotspot/add has run).
func (c *Client) stepUploadLoginPage(profileName string, pages LoginPageContent) SetupStepResult {
	name := "Upload login page"
	if err := c.UploadLoginPage(profileName, pages); err != nil {
		// Non-fatal: the hotspot works with the default page if this fails.
		return SetupStepResult{Name: name, OK: true, Warning: "The hotspot keeps RouterOS's own login page: " + err.Error()}
	}
	return SetupStepResult{Name: name, OK: true}
}

// stepBypassComputer lets the computer running Pikro through the hotspot, by
// its MAC so a new DHCP address doesn't lock it out, and nobody else. Skipped
// when the router has no ARP entry for it: the computer isn't on a network
// the router serves, so the hotspot can't stop it.
func (c *Client) stepBypassComputer(computerIP string) SetupStepResult {
	name := "Let this computer through the hotspot"
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	defer conn.Close()

	arp, err := conn.RunArgs([]string{"/ip/arp/print", "?address=" + computerIP})
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	if len(arp.Re) == 0 || arp.Re[0].Map["mac-address"] == "" {
		return SetupStepResult{Name: name, OK: true, Skipped: true}
	}
	mac := arp.Re[0].Map["mac-address"]
	_, err = conn.RunArgs([]string{"/ip/hotspot/ip-binding/add", "=mac-address=" + mac, "=type=bypassed", "=comment=pikro-pc"})
	if isAlreadyExists(err) {
		return SetupStepResult{Name: name, OK: true, Skipped: true}
	}
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	return SetupStepResult{Name: name, OK: true}
}

func (c *Client) stepEnableHotspot(hotspotName, iface, poolName, profileName string) SetupStepResult {
	name := "Enable hotspot on interface"
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	defer conn.Close()
	_, err = conn.RunArgs([]string{
		"/ip/hotspot/add",
		"=name=" + hotspotName,
		"=interface=" + iface,
		"=address-pool=" + poolName,
		"=profile=" + profileName,
		"=disabled=no",
	})
	if err != nil {
		if isAlreadyExists(err) {
			return SetupStepResult{Name: name, OK: true, Skipped: true}
		}
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	return SetupStepResult{Name: name, OK: true}
}

func (c *Client) stepAddNATMasquerade(wanIface string) SetupStepResult {
	name := "Add NAT masquerade"
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	defer conn.Close()
	_, err = conn.RunArgs([]string{
		"/ip/firewall/nat/add",
		"=chain=srcnat",
		"=action=masquerade",
		"=out-interface=" + wanIface,
		"=comment=pikro-hotspot-masq",
	})
	if err != nil {
		if isAlreadyExists(err) {
			return SetupStepResult{Name: name, OK: true, Skipped: true}
		}
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	return SetupStepResult{Name: name, OK: true}
}

func (c *Client) stepEnableDNS() SetupStepResult {
	name := "Enable DNS remote requests"
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	defer conn.Close()
	_, err = conn.RunArgs([]string{"/ip/dns/set", "=allow-remote-requests=yes"})
	if err != nil {
		return SetupStepResult{Name: name, Error: err.Error()}
	}
	return SetupStepResult{Name: name, OK: true}
}

// ─── Teardown (dev/reset) ─────────────────────────────────────────────────────

type TeardownResult struct {
	Steps []SetupStepResult `json:"steps"`
}

// TeardownHotspot removes only the captive-portal layer created by Pikro:
// the hotspot server, its profile, and the NAT masquerade rule.
// It intentionally leaves IP address, DHCP server/network, IP pool, and DNS
// untouched — those are infrastructure the router needs to stay reachable.
func (c *Client) TeardownHotspot() (*TeardownResult, error) {
	var steps []SetupStepResult

	steps = append(steps, c.teardownRemove("/ip/hotspot", "name", "hotspot1", "Remove hotspot server"))
	steps = append(steps, c.teardownRemove("/ip/hotspot/profile", "name", "pikro-profile", "Remove hotspot profile"))
	steps = append(steps, c.teardownRemoveNAT("Remove NAT masquerade rule"))
	steps = append(steps, c.teardownRemoveBypass("Remove this computer's hotspot bypass"))

	return &TeardownResult{Steps: steps}, nil
}

func (c *Client) teardownRemove(path, key, val, label string) SetupStepResult {
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: label, Error: err.Error()}
	}
	defer conn.Close()

	reply, err := conn.RunArgs([]string{path + "/print", "?.id", "?" + key + "=" + val})
	if err != nil || len(reply.Re) == 0 {
		return SetupStepResult{Name: label, OK: true, Skipped: true}
	}
	id := reply.Re[0].Map[".id"]
	if _, err = conn.RunArgs([]string{path + "/remove", "=.id=" + id}); err != nil {
		return SetupStepResult{Name: label, Error: err.Error()}
	}
	return SetupStepResult{Name: label, OK: true}
}

func (c *Client) teardownRemoveNAT(label string) SetupStepResult {
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: label, Error: err.Error()}
	}
	defer conn.Close()

	reply, err := conn.RunArgs([]string{"/ip/firewall/nat/print", "?comment=pikro-hotspot-masq"})
	if err != nil || len(reply.Re) == 0 {
		return SetupStepResult{Name: label, OK: true, Skipped: true}
	}
	id := reply.Re[0].Map[".id"]
	if _, err = conn.RunArgs([]string{"/ip/firewall/nat/remove", "=.id=" + id}); err != nil {
		return SetupStepResult{Name: label, Error: err.Error()}
	}
	return SetupStepResult{Name: label, OK: true}
}

func (c *Client) teardownRemoveBypass(label string) SetupStepResult {
	conn, err := c.connect()
	if err != nil {
		return SetupStepResult{Name: label, Error: err.Error()}
	}
	defer conn.Close()

	reply, err := conn.RunArgs([]string{"/ip/hotspot/ip-binding/print", "?comment=pikro-pc"})
	if err != nil {
		return SetupStepResult{Name: label, Error: err.Error()}
	}
	for _, s := range reply.Re {
		if _, err = conn.RunArgs([]string{"/ip/hotspot/ip-binding/remove", "=.id=" + s.Map[".id"]}); err != nil {
			return SetupStepResult{Name: label, Error: err.Error()}
		}
	}
	return SetupStepResult{Name: label, OK: true}
}

// ─── Subnet helpers ───────────────────────────────────────────────────────────

// subnetDetails parses a CIDR like "192.168.88.0/24" and derives all values
// needed to configure the hotspot network. Assumes /24 or larger prefix.
func subnetDetails(cidr string) (gateway, poolStart, poolEnd, ipWithPrefix, networkAddr string, err error) {
	ip, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		return "", "", "", "", "", fmt.Errorf("invalid CIDR %q: %w", cidr, err)
	}
	_ = ip

	// Network base IP (e.g. 192.168.88.0)
	base := ipNet.IP.To4()
	if base == nil {
		return "", "", "", "", "", fmt.Errorf("only IPv4 supported")
	}

	networkAddr = ipNet.String() // "192.168.88.0/24"

	// Gateway = base + 1 (e.g. 192.168.88.1)
	gwIP := make(net.IP, 4)
	copy(gwIP, base)
	gwIP[3] = base[3] + 1
	gateway = gwIP.String()

	ones, bits := ipNet.Mask.Size()
	totalHosts := (1 << uint(bits-ones)) - 2 // excludes network + broadcast

	// Pool start = base + 2
	startIP := make(net.IP, 4)
	copy(startIP, base)
	startIP[3] = base[3] + 2
	poolStart = startIP.String()

	// Pool end = broadcast - 1
	endIP := make(net.IP, 4)
	copy(endIP, base)
	// broadcast is base | ~mask
	for i := range endIP {
		endIP[i] = base[i] | ^ipNet.Mask[i]
	}
	endIP[3]-- // one before broadcast
	poolEnd = endIP.String()

	// Sanity: need at least one host in pool
	if totalHosts < 2 {
		return "", "", "", "", "", fmt.Errorf("subnet too small")
	}

	prefix, _ := ipNet.Mask.Size()
	ipWithPrefix = fmt.Sprintf("%s/%d", gateway, prefix)

	return gateway, poolStart, poolEnd, ipWithPrefix, networkAddr, nil
}
