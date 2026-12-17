// Package fleet manages operator-approved Relay identities separately from
// static Starry YAML. Only the authenticated centre can acknowledge routing.
package fleet

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleetstats"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrConflict = errors.New("revision changed, refresh and retry")
	ErrMissing  = errors.New("unknown relay")
	ErrDenied   = errors.New("pairing expired, consumed, revoked or signature invalid")
	ErrInvalid  = errors.New("invalid fleet request")
)

func invalid(msg string) error { return fmt.Errorf("%w: %s", ErrInvalid, msg) }

type Check struct {
	Feature string `json:"feature"`
	OK      bool   `json:"ok"`
	Reason  string `json:"reason"`
}
type Rule struct {
	Name      string   `json:"name"`
	Countries []string `json:"countries"`
	Nodes     []string `json:"nodes"`
	Strategy  string   `json:"strategy"`
}
type Center struct {
	Routing        *Routing  `json:"routing,omitempty" gorm:"serializer:json"`
	PreviousRoute  *Routing  `json:"previous_routing,omitempty" gorm:"serializer:json"`
	Draft          *GeoDraft `json:"routing_draft,omitempty" gorm:"serializer:json"`
	RouteConfirmed bool      `json:"v2_confirmed"`
	RouteWarnings  []string  `json:"route_warnings,omitempty" gorm:"serializer:json"`

	Rollout        *Rollout   `json:"rollout,omitempty" gorm:"serializer:json;type:text"`
	ID             string     `gorm:"primaryKey;size:64" json:"-"`
	Revision       uint64     `json:"revision"`
	SyncedRevision uint64     `json:"synced_revision"`
	Geo            []Rule     `gorm:"serializer:json;type:text" json:"geo"`
	SyncError      string     `json:"sync_error"`
	UpdatedAt      time.Time  `json:"updated_at"`
	LastSync       *time.Time `json:"last_sync"`
	ServerKey      string     `json:"-"`
}
type Settings struct {
	Name       string `json:"name"`
	Region     string `json:"region"`
	Weight     int    `json:"weight"`
	ResetDay   int    `json:"reset_day"`
	Timezone   string `json:"timezone"`
	QuotaBytes int64  `json:"quota_bytes"`
}
type Spec struct {
	Settings `gorm:"embedded"`
	Address  string   `json:"address"`
	WSSURL   string   `json:"wss_url"`
	Features []string `gorm:"serializer:json;type:text" json:"features"`
}
type Limits struct {
	MaxSessions   int `json:"max_sessions"`
	BandwidthMbps int `json:"bandwidth_mbps"`
	SingleMbps    int `json:"single_mbps"`
}
type Command struct {
	RollbackVerified bool   `json:"rollback_verified,omitempty"`
	Process          string `json:"checked_process,omitempty"`
	ValidUntil       int64  `json:"valid_until,omitempty"`
	Single           bool   `json:"single,omitempty"`
	ID               string `json:"id"`
	Action           string `json:"action"`
	State            string `json:"state"`
	Reason           string `json:"reason,omitempty"`
	Version          string `json:"version,omitempty"`
	Limits
	Until     *time.Time `json:"until,omitempty"`
	ExpiresAt time.Time  `json:"expires_at"`
}

// Remember used identities even after a node is removed. No key or
// pairing code material is needed to reject a re-used identity.
type Identity struct {
	CenterID    string `gorm:"size:64;primaryKey"`
	Fingerprint string `gorm:"size:64;primaryKey"`
}

func (Identity) TableName() string { return "fleet_identities" }

type Node struct {
	DeletedAt        *time.Time `gorm:"index" json:"deleted_at,omitempty"`
	CheckUntil       *time.Time `json:"check_until,omitempty"`
	ID               string     `gorm:"primaryKey;size:36" json:"id"`
	CenterID         string     `gorm:"size:64;index" json:"-"`
	Spec             `gorm:"embedded"`
	Limits           `gorm:"embedded"`
	State            string            `json:"state"`
	Generation       uint64            `json:"generation"`
	CodeHash         string            `json:"-"`
	CodeExpiry       *time.Time        `json:"expires_at,omitempty"`
	PublicKey        string            `json:"-"`
	Counter          uint64            `json:"-"`
	LocalOK          bool              `json:"-"`
	LocalChecks      []Check           `gorm:"serializer:json;type:text" json:"-"`
	LastSeen         *time.Time        `json:"last_seen"`
	Checks           []Check           `gorm:"serializer:json;type:text" json:"checks"`
	Version          string            `json:"version"`
	Online           bool              `json:"online"`
	Draining         bool              `json:"draining"`
	MaintenanceUntil *time.Time        `json:"maintenance_until"`
	Command          *Command          `gorm:"serializer:json;type:text" json:"command,omitempty"`
	Sample           fleetstats.Sample `gorm:"serializer:json;type:text" json:"sample"`
	AlertCycle       string            `json:"-"`
}
type Event struct {
	ID       uint64    `gorm:"primaryKey" json:"id"`
	CenterID string    `gorm:"size:64;index" json:"-"`
	NodeID   string    `json:"node_id"`
	Actor    uint      `json:"actor"`
	At       time.Time `gorm:"index" json:"at"`
	Kind     string    `json:"kind"`
	Message  string    `json:"message"`
	Alert    bool      `gorm:"index" json:"-"`
}
type Log struct {
	NodeID string    `gorm:"primaryKey;size:36" json:"-"`
	Lines  []string  `gorm:"serializer:json;type:text" json:"lines"`
	At     time.Time `json:"at"`
}

func (Center) TableName() string { return "fleet_centers" }
func (Node) TableName() string   { return "fleet_nodes" }
func (Event) TableName() string  { return "fleet_events" }
func (Log) TableName() string    { return "fleet_log_snapshots" }
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&Center{}, &Node{}, &Event{}, &Log{}, &Identity{}); err != nil {
		return err
	}
	return fleetstats.Migrate(db)
}

type View struct {
	Center
	Enabled bool                          `json:"enabled"`
	Nodes   []Node                        `json:"nodes"`
	Usage   map[string]fleetstats.Traffic `json:"usage,omitempty"`
	Events  []Event                       `json:"events"`
}
type Hub struct {
	DB       *gorm.DB
	CenterID string
}
type change struct {
	*Center
	db    *gorm.DB
	now   time.Time
	actor uint
}

func (h Hub) update(now time.Time, actor uint, rev *uint64, fn func(*change) error) error {
	return h.DB.Transaction(func(db *gorm.DB) error {
		c := Center{ID: h.CenterID, Geo: []Rule{}}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&c).Error; err != nil {
			return err
		}
		if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&c, "id = ?", h.CenterID).Error; err != nil {
			return err
		}
		if rev != nil && *rev != c.Revision {
			return ErrConflict
		}
		before := c.Revision
		if err := fn(&change{&c, db, now.UTC(), actor}); err != nil {
			return err
		}
		if rev != nil {
			c.Revision++
		}
		if before == c.Revision && rev == nil && actor == 0 {
			// Keep the last successful snapshot timestamp independent of node reports.
			return db.Omit("UpdatedAt").Save(&c).Error
		}
		return db.Save(&c).Error
	})
}
func (c *change) event(node, kind, msg string, alert bool) error {
	return c.db.Create(&Event{CenterID: c.ID, NodeID: node, Kind: kind, At: c.now, Actor: c.actor, Message: msg, Alert: alert}).Error
}
func (h Hub) Node(id string) (Node, error) {
	var n Node
	err := h.DB.First(&n, "center_id = ? AND id = ?", h.CenterID, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrMissing
	}
	return n, err
}

// Usage is optional on operator views. The sync and lease loops never
// perform billing queries. Deleted nodes are excluded even when re-pairable.
func (h Hub) LoadRecentTraffic(v *View, now time.Time) error {
	var ids []string
	for _, n := range v.Nodes {
		if n.State == "active" && slices.Contains(n.Features, "metrics") {
			ids = append(ids, n.ID)
		}
	}
	usage, err := fleetstats.Last30DaysBatch(h.DB, ids, now)
	if err == nil {
		v.Usage = usage
	}
	return err
}

func (h Hub) LoadUsage(v *View, now time.Time) error {
	type cycle struct {
		day  int
		zone string
	}
	groups := make(map[cycle][]string)
	for _, n := range v.Nodes {
		if n.State != "active" || !slices.Contains(n.Features, "metrics") {
			continue
		}
		key := cycle{n.ResetDay, n.Timezone}
		groups[key] = append(groups[key], n.ID)
	}
	v.Usage = make(map[string]fleetstats.Traffic)
	for k, ids := range groups {
		totals, err := fleetstats.CurrentBatch(h.DB, ids, now, k.day, k.zone)
		if err != nil {
			return err
		}
		for id, row := range totals {
			v.Usage[id] = row
		}
	}
	return nil
}

func (h Hub) View() (v View, err error) {
	v.Enabled = true
	v.Geo = []Rule{}
	v.Nodes = []Node{}
	v.Events = []Event{}
	err = h.DB.Transaction(func(db *gorm.DB) error {
		if err := db.Clauses(clause.Locking{Strength: "SHARE"}).First(&v.Center, "id = ?", h.CenterID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if err := db.Where("center_id = ? AND state <> ?", h.CenterID, "deleted").Order("name, id").Find(&v.Nodes).Error; err != nil {
			return err
		}
		var revoked []Node
		if err := db.Where("center_id = ? AND state = ?", h.CenterID, "deleted").Order("deleted_at DESC").Limit(100).Find(&revoked).Error; err != nil {
			return err
		}
		v.Nodes = append(v.Nodes, revoked...)
		return db.Where("center_id = ?", h.CenterID).Order("id DESC").Limit(100).Find(&v.Events).Error
	})
	return
}

var dnsLabel = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")

func address(raw string) (string, error) {
	if strings.IndexFunc(raw, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return "", invalid("address contains whitespace or non-ASCII characters")
	}
	raw = strings.ToLower(raw)
	host, port, err := net.SplitHostPort(raw)
	if err != nil {
		host = raw
		port = "21117"
	}
	p, e := strconv.Atoi(port)
	if e != nil || p < 1 || p > 65535 || strconv.Itoa(p) != port || len(host) > 253 {
		return "", invalid("invalid address or port")
	}
	if ip, e := netip.ParseAddr(host); e == nil {
		if ip.Zone() != "" || ip.IsMulticast() || ip.IsUnspecified() {
			return "", invalid("invalid IP")
		}
		host = ip.Unmap().String()
	} else {
		if strings.Trim(host, "0123456789.") == "" {
			return "", invalid("invalid IP")
		}
		for _, s := range strings.Split(host, ".") {
			if !dnsLabel.MatchString(s) {
				return "", invalid("invalid host")
			}
		}
	}
	return net.JoinHostPort(host, port), nil
}
func textOK(s string, max int) bool {
	return s != "" && len(s) <= max && strings.TrimSpace(s) == s && strings.IndexFunc(s, unicode.IsControl) < 0
}
func (s *Settings) valid() error {
	if s.ResetDay == 0 {
		s.ResetDay = 1
	}
	if s.Timezone == "" {
		s.Timezone = "UTC"
	}
	if s.Weight == 0 {
		s.Weight = 1
	}
	if !textOK(s.Name, 100) || s.Region != "" && !textOK(s.Region, 80) || s.Weight < 1 || s.Weight > 100 || s.QuotaBytes < 0 || s.QuotaBytes > 1<<53 || len(s.Timezone) > 80 || fleetstats.Validate(s.ResetDay, s.Timezone) != nil {
		return invalid("name, region, weight, quota, reset day or timezone")
	}
	return nil
}
func (s *Spec) validate() error {
	if err := s.Settings.valid(); err != nil {
		return err
	}
	a, err := address(s.Address)
	if err != nil {
		return err
	}
	s.Address = a
	if !slices.Contains(s.Features, "native") || !slices.Contains(s.Features, "metrics") {
		return invalid("native and metrics required")
	}
	if slices.Contains(s.Features, "upgrade") && !slices.Contains(s.Features, "drain") {
		return invalid("upgrade requires drain")
	}
	for i, x := range s.Features {
		if !slices.Contains([]string{"native", "metrics", "system", "logs", "wss", "limits", "drain", "service", "upgrade"}, x) || slices.Contains(s.Features[:i], x) {
			return invalid("unknown or duplicate feature")
		}
	}
	if slices.Contains(s.Features, "wss") {
		u, e := url.Parse(s.WSSURL)
		if e != nil || u.Scheme != "wss" || u.User != nil || u.Path != "/ws/relay" || u.RawPath != "" || s.WSSURL != "wss://"+u.Host+"/ws/relay" {
			return invalid("expected wss://host/ws/relay")
		}
		if _, err = address(u.Host); err != nil {
			return err
		}
	} else if s.WSSURL != "" {
		return invalid("enable wss first")
	}
	return nil
}
