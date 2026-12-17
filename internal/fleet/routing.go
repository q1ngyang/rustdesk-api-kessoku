package fleet

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Routing contains the operator-owned part of the v2 snapshot. Never persist
// addresses, counters, or key material supplied by a preview or an import.
type Routing struct {
	Policy Policy          `json:"policy"`
	Sites  map[string]Site `json:"sites"`
}
type Site struct {
	Continent string   `json:"continent,omitempty"`
	Country   string   `json:"country,omitempty"`
	CityID    uint32   `json:"city_id,omitempty"`
	ASNs      []uint32 `json:"asns,omitempty"`
}
type Policy struct {
	Providers []Network      `json:"providers"`
	Forbid    []Forbidden    `json:"forbid"`
	Rules     []DirectedRule `json:"rules"`
	Default   string         `json:"default"`
}
type Network struct {
	ID   string   `json:"id"`
	ASNs []uint32 `json:"asns"`
}
type Forbidden struct {
	Nodes []string   `json:"nodes,omitempty"`
	Site  Conditions `json:"site,omitempty"`
}
type DirectedRule struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Direction  string      `json:"direction"`
	Controller Side        `json:"controller"`
	Target     Side        `json:"target"`
	Relations  []string    `json:"relations"`
	Groups     []NodeGroup `json:"groups"`
	OnEmpty    string      `json:"on_empty"`
}
type Side struct {
	Include Conditions `json:"include,omitempty"`
	Exclude Conditions `json:"exclude,omitempty"`
}
type Conditions map[string][]any
type NodeGroup struct {
	Strategy string   `json:"strategy"`
	Nodes    []string `json:"nodes"`
}
type MemberV2 struct {
	Member
	Site Site `json:"site"`
}
type SnapshotV2 struct {
	CenterID     string     `json:"center_id"`
	BaseRevision uint64     `json:"base_revision"`
	Revision     uint64     `json:"revision"`
	SentAt       int64      `json:"sent_at"`
	LeaseSeconds int        `json:"lease_seconds"`
	Members      []MemberV2 `json:"members"`
	Policy       Policy     `json:"policy"`
}
type AckV2 struct {
	Ack
	SentAt        int64    `json:"sent_at"`
	PolicyVersion int      `json:"policy_version"`
	Warnings      []string `json:"warnings"`
}
type CapabilitiesV2 struct {
	CenterID       string            `json:"center_id"`
	Versions       []int             `json:"versions"`
	ActiveVersion  int               `json:"active_version"`
	Revision       uint64            `json:"revision"`
	SyncEnabled    bool              `json:"sync_enabled"`
	Features       []string          `json:"features"`
	Fields         []string          `json:"fields"`
	Databases      map[string]string `json:"databases"`
	GeoSnapshotID  string            `json:"geo_snapshot_id"`
	QualitySources []string          `json:"quality_sources"`
	Transports     []string          `json:"transports"`
	BrowserManaged bool              `json:"browser_managed"`
	Limits         struct {
		Members     int `json:"members"`
		Rules       int `json:"rules"`
		PolicyBytes int `json:"policy_bytes"`
		BodyBytes   int `json:"body_bytes"`
	} `json:"limits"`
}
type Validation struct {
	CenterID       string   `json:"center_id"`
	BaseRevision   uint64   `json:"base_revision"`
	Valid          bool     `json:"valid"`
	Warnings       []string `json:"warnings"`
	RequiredFields []string `json:"required_fields"`
}
type GeoAgent interface {
	Syncer
	CapabilitiesV2(context.Context) (CapabilitiesV2, error)
	ValidateV2(context.Context, SnapshotV2) (Validation, error)
	SyncV2(context.Context, SnapshotV2) (AckV2, error)
	SimulateV2(context.Context, SimulationV2) (Explanation, error)
	Decisions(context.Context, int, string) (DecisionList, error)
}

type GeoError struct {
	Status    int
	Code      string
	Path      string
	Retryable bool
}

func (e *GeoError) Error() string   { return e.Code + " " + e.Path }
func policyError(path string) error { return &GeoError{422, "POLICY_INVALID", path, false} }

// Reject duplicate keys, nulls, alternate spellings and lossy decoding (e.g.
// a misspelled exclusion or an explicitly empty filter disappearing via omitempty).
func DecodeGeo(b []byte, dst any) error {
	if !utf8.Valid(b) {
		return policyError("")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var check func(string, int) error
	check = func(path string, depth int) error {
		x, err := dec.Token()
		if err != nil || x == nil || depth > 20 {
			return policyError(path)
		}
		switch x {
		case json.Delim('{'):
			keys := map[string]bool{}
			for dec.More() {
				key, e := dec.Token()
				k, ok := key.(string)
				if e != nil || !ok || keys[k] || len(k) > 80 {
					return policyError(path)
				}
				keys[k] = true
				if e = check(path+"/"+pointerPart(k), depth+1); e != nil {
					return e
				}
			}
			_, err = dec.Token()
		case json.Delim('['):
			for i := 0; dec.More(); i++ {
				if e := check(fmt.Sprintf("%s/%d", path, i), depth+1); e != nil {
					return e
				}
			}
			_, err = dec.Token()
		default:
			if n, ok := x.(json.Number); ok && strings.ContainsAny(n.String(), ".eE") {
				return policyError(path)
			}
		}
		if err != nil {
			return policyError(path)
		}
		return nil
	}
	if e := check("", 0); e != nil {
		return e
	}
	if _, e := dec.Token(); !errors.Is(e, io.EOF) {
		return policyError("")
	}
	if e := json.Unmarshal(b, dst); e != nil {
		var t *json.UnmarshalTypeError
		if errors.As(e, &t) {
			return policyError("/" + strings.ReplaceAll(t.Field, ".", "/"))
		}
		return policyError("")
	}
	encoded, e := json.Marshal(dst)
	if e != nil {
		return policyError("")
	}
	// Compare the original keys, accepting omitted optional zero-valued fields.
	var input, output any
	if json.Unmarshal(b, &input) != nil || json.Unmarshal(encoded, &output) != nil {
		return policyError("")
	}
	// If a field is required on the typed wire, require it at the
	// HTTP boundary too. In particular, a missing side cannot become {}.
	return preserved(input, output, "")
}
func pointerPart(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}

func preserved(input, output any, path string) error {
	switch v := input.(type) {
	case map[string]any:
		m, _ := output.(map[string]any)
		for k := range m {
			if _, ok := v[k]; !ok {
				return policyError(path + "/" + k)
			}
		}
		for k, x := range v {
			if _, ok := m[k]; !ok {
				return &GeoError{422, "FIELD_UNSUPPORTED", path + "/" + pointerPart(k), false}
			}
			if err := preserved(x, m[k], path+"/"+pointerPart(k)); err != nil {
				return err
			}
		}
	case []any:
		a, _ := output.([]any)
		if a == nil || len(a) != len(v) {
			return policyError(path)
		}
		for i, x := range v {
			if err := preserved(x, a[i], fmt.Sprintf("%s/%d", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

var routeID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")

func oneOf(s string, values ...string) bool { return slices.Contains(values, s) }
func fallback(action string) bool           { return oneOf(action, "stop", "auto", "static", "auto_static") }
func numbers(ns []uint32, used map[uint32]bool) bool {
	for _, n := range ns {
		if n == 0 || used[n] {
			return false
		}
		used[n] = true
	}
	return true
}
func (r Routing) validate(members []Member, cap CapabilitiesV2) error {
	p := r.Policy
	if r.Sites == nil || p.Providers == nil || p.Forbid == nil || p.Rules == nil || !fallback(p.Default) {
		return policyError("/policy")
	}
	encoded, _ := json.Marshal(p)
	if len(p.Rules) > min(128, cap.Limits.Rules) || len(encoded) > min(60000, cap.Limits.PolicyBytes) || len(members) > min(256, cap.Limits.Members) {
		return &GeoError{413, "CONFIG_TOO_LARGE", "/policy", false}
	}
	ids := map[string]bool{}
	for _, m := range members {
		if !m.Checking {
			ids[m.ID] = true
		}
	}
	for id, s := range r.Sites {
		if !ids[id] {
			return &GeoError{422, "NODE_REFERENCE_INVALID", "/sites/" + pointerPart(id), false}
		}
		if !numbers(s.ASNs, map[uint32]bool{}) {
			return policyError("/sites/" + pointerPart(id) + "/asns")
		}
	}
	providers := map[string]bool{}
	asns := map[uint32]bool{}
	for i, g := range p.Providers {
		path := fmt.Sprintf("/policy/providers/%d", i)
		if !routeID.MatchString(g.ID) || providers[g.ID] {
			return policyError(path + "/id")
		}
		if len(g.ASNs) == 0 || !numbers(g.ASNs, asns) {
			return policyError(path + "/asns")
		}
		providers[g.ID] = true
	}
	validateConditions := func(c Conditions, path string, site bool) error {
		if c != nil && len(c) == 0 {
			return policyError(path)
		}
		for key, list := range c {
			ptr := path + "/" + pointerPart(key)
			if len(list) == 0 {
				return policyError(ptr)
			}
			seen := map[any]bool{}
			for _, v := range list {
				str, _ := v.(string)
				n, _ := v.(float64)
				good := false
				switch key {
				case "country":
					good = iso.MatchString(str)
				case "continent":
					good = oneOf(str, "AF", "AN", "AS", "EU", "NA", "OC", "SA")
				case "city_id", "asn":
					good = n > 0 && n <= 4294967295 && float64(uint32(n)) == n
				case "provider":
					good = providers[str]
				case "org":
					good = !site && textOK(str, 256) && strings.TrimSpace(str) != ""
				default:
					return &GeoError{422, "FIELD_UNSUPPORTED", ptr, false}
				}
				if !good || seen[v] {
					return policyError(ptr)
				}
				seen[v] = true
			}
		}
		return nil
	}
	refs := func(list []string, seen map[string]bool, path string) error {
		if len(list) == 0 {
			return policyError(path)
		}
		for i, id := range list {
			if !ids[id] || seen[id] {
				return &GeoError{422, "NODE_REFERENCE_INVALID", fmt.Sprintf("%s/%d", path, i), false}
			}
			seen[id] = true
		}
		return nil
	}
	for i, f := range p.Forbid {
		ptr := fmt.Sprintf("/policy/forbid/%d", i)
		if (f.Nodes != nil) == (f.Site != nil) {
			return policyError(ptr)
		}
		if f.Nodes != nil {
			if err := refs(f.Nodes, map[string]bool{}, ptr+"/nodes"); err != nil {
				return err
			}
		} else if err := validateConditions(f.Site, ptr+"/site", true); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for i, rule := range p.Rules {
		ptr := fmt.Sprintf("/policy/rules/%d", i)
		if seen[rule.ID] || !routeID.MatchString(rule.ID) {
			return policyError(ptr + "/id")
		}
		seen[rule.ID] = true
		if strings.TrimSpace(rule.Name) == "" || len(rule.Name) > 256 || strings.IndexFunc(rule.Name, unicode.IsControl) >= 0 {
			return policyError(ptr + "/name")
		}
		if !oneOf(rule.Direction, "forward", "bidirectional") || !fallback(rule.OnEmpty) || rule.Relations == nil {
			return policyError(ptr)
		}
		guarded := false
		for name, side := range map[string]Side{"controller": rule.Controller, "target": rule.Target} {
			for kind, c := range map[string]Conditions{"include": side.Include, "exclude": side.Exclude} {
				if c != nil {
					guarded = true
				}
				if err := validateConditions(c, ptr+"/"+name+"/"+kind, false); err != nil {
					return err
				}
			}
		}
		for j, rel := range rule.Relations {
			if !oneOf(rel, "same_city", "same_country", "same_continent", "same_asn", "same_provider") || rel == "same_provider" && len(providers) == 0 || slices.Contains(rule.Relations[:j], rel) {
				return policyError(ptr + "/relations")
			}
		}
		if !guarded && len(rule.Relations) == 0 {
			return policyError(ptr + "/relations")
		}
		if len(rule.Groups) == 0 {
			return policyError(ptr + "/groups")
		}
		used := map[string]bool{}
		for j, g := range rule.Groups {
			path := fmt.Sprintf("%s/groups/%d", ptr, j)
			if !oneOf(g.Strategy, "priority", "weighted", "quality") {
				return policyError(path + "/strategy")
			}
			if err := refs(g.Nodes, used, path+"/nodes"); err != nil {
				return err
			}
		}
	}
	return nil
}

// Conservative operator-side check for rolling maintenance. HBBS remains
// authoritative for admission, geographic matching and final placement.
func (r Routing) blocked(id string) bool {
	site := r.Sites[id]
	for _, f := range r.Policy.Forbid {
		if slices.Contains(f.Nodes, id) {
			return true
		}
		if f.Site == nil {
			continue
		}
		possible := true
		for k, values := range f.Site {
			match := false
			switch k {
			case "country":
				match = site.Country == "" || slices.Contains(values, any(site.Country))
			case "continent":
				match = site.Continent == "" || slices.Contains(values, any(site.Continent))
			case "city_id":
				match = site.CityID == 0 || slices.Contains(values, any(float64(site.CityID)))
			case "asn", "provider":
				match = len(site.ASNs) == 0
				for _, n := range site.ASNs {
					if k == "asn" {
						match = match || slices.Contains(values, any(float64(n)))
						continue
					}
					mapped := false
					for _, p := range r.Policy.Providers {
						if slices.Contains(p.ASNs, n) {
							mapped = true
							match = match || slices.Contains(values, any(p.ID))
						}
					}
					match = match || !mapped
				}
			}
			if !match {
				possible = false
				break
			}
		}
		if possible {
			return true
		}
	}
	return false
}
