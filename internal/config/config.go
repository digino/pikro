package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ProfileMeta stores Pikro-only metadata for a hotspot user profile.
// These fields are not sent to RouterOS — they are used for ticket display,
// pricing, and computing expiry comments written onto individual users.
type ProfileMeta struct {
	Validity string `json:"validity"` // duration shorthand, e.g. "1d", "4h", "1w"
	Price    string `json:"price"`
}

var validityPartRe = regexp.MustCompile(`(\d+)([wdhm])`)

// ValiditySecs converts a shorthand validity string (e.g. "1d", "2h30m", "1w")
// to seconds. Returns 0 if blank or unparseable.
func ValiditySecs(s string) int64 {
	var total int64
	for _, m := range validityPartRe.FindAllStringSubmatch(s, -1) {
		n, _ := strconv.ParseInt(m[1], 10, 64)
		switch m[2] {
		case "w":
			total += n * 7 * 86400
		case "d":
			total += n * 86400
		case "h":
			total += n * 3600
		case "m":
			total += n * 60
		}
	}
	return total
}

// ValidityString is the inverse of ValiditySecs, in days, hours and minutes
// ("7d", not "1w", like Pikro's own validity presets). "" for 0.
func ValidityString(secs int64) string {
	var b strings.Builder
	for _, u := range []struct {
		unit string
		secs int64
	}{{"d", 86400}, {"h", 3600}, {"m", 60}} {
		if n := secs / u.secs; n > 0 {
			fmt.Fprintf(&b, "%d%s", n, u.unit)
			secs %= u.secs
		}
	}
	return b.String()
}

// Mode is how the uploaded login page asks for a voucher: "code" or
// "password"; "" with no Pikro page. Pages saved before the login-mode choice
// only stored a design: the "voucher" design was the code-only one.
func (lp *LoginPageSettings) Mode() string {
	switch {
	case lp == nil:
		return ""
	case lp.LoginMode != "":
		return lp.LoginMode
	case lp.Template != "" && lp.Template != "voucher":
		return "password"
	}
	return "code"
}

type LoginPageSettings struct {
	Title      string     `json:"title,omitempty"`
	Subtitle   string     `json:"subtitle,omitempty"`
	Template   string     `json:"template,omitempty"`  // legacy "minimal" | "voucher" | "card", superseded by LoginMode
	LoginMode  string     `json:"loginMode,omitempty"` // "code" | "password"
	Language   string     `json:"language,omitempty"`  // "en" | "fr"
	ShowPrices bool       `json:"showPrices,omitempty"`
	Accent     string     `json:"accent,omitempty"`     // button colour, "#rrggbb"
	Background string     `json:"background,omitempty"` // "light" | "tint" | "dark"
	Contact    string     `json:"contact,omitempty"`    // short line under the login button
	UploadedAt *time.Time `json:"uploadedAt,omitempty"`
}

type HotspotSettings struct {
	HotspotName  string                 `json:"hotspotName"`
	Currency     string                 `json:"currency"`
	ProfileMetas map[string]ProfileMeta `json:"profileMetas,omitempty"`
	LoginPage    *LoginPageSettings     `json:"loginPage,omitempty"`
}

type RouterProfile struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Host            string           `json:"host"`
	Port            int              `json:"port"`
	Username        string           `json:"username"`
	Password        string           `json:"password"`
	UseTLS          bool             `json:"useTls"`
	MAC             string           `json:"mac,omitempty"` // filled from discovery or the first connection
	HotspotSettings *HotspotSettings `json:"hotspotSettings,omitempty"`
	Cloud           *CloudLink       `json:"cloud,omitempty"`
}

// CloudLink is what the technician chose when connecting the router to Pikro
// Cloud. Cloud holds it, not the router, so it is kept here to pre-fill
// "Change plans".
type CloudLink struct {
	OwnerPhone string   `json:"ownerPhone"`
	Profiles   []string `json:"profiles"`
	// PayoutOperator is the owner's payout operator code.
	PayoutOperator string `json:"payoutOperator,omitempty"`
}

// SetCloudLink records a router's Cloud link; nil forgets it (disconnected).
func SetCloudLink(routerID string, link *CloudLink) error {
	cfg, err := Load()
	if err != nil {
		return err
	}
	for i := range cfg.Routers {
		if cfg.Routers[i].ID == routerID {
			cfg.Routers[i].Cloud = link
			return Save(cfg)
		}
	}
	return fmt.Errorf("router %s not found", routerID)
}

// CloudSession is the certified technician signed in to Pikro Cloud from
// this computer. Token is a bearer token for Cloud: keep it out of the browser.
type CloudSession struct {
	Token     string    `json:"token"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type Config struct {
	Routers []RouterProfile `json:"routers"`
	Cloud   *CloudSession   `json:"cloud,omitempty"`
}

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".pikro.json")
}

func Load() (*Config, error) {
	data, err := os.ReadFile(configPath())
	if os.IsNotExist(err) {
		return &Config{Routers: []RouterProfile{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func Save(cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), data, 0600)
}
