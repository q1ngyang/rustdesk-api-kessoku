package service

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/config"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
)

// Links are changed as a group when they share a runtime dependency. Only
// deployment-owned instance IDs are accepted. No paths or signing keys cross
// the HTTP boundary.
type ClientLinks struct {
	Relay        string
	Key          string
	Mode         string
	PublicOrigin string
	APIOrigin    string
	Rendezvous   string
	Relays       map[string]string
	WebKey       string
}
type DirectoryLinks struct {
	Enable              bool
	URL, BaseDN, BindDN string
	User                config.LdapUser
}
type CenterSwitch struct{ Enabled, Fleet bool }
type CenterLinks struct {
	Instances map[string]CenterSwitch
	Hook      bool
}
type linkOverrides struct {
	Client                 *ClientLinks
	Directory              *DirectoryLinks
	Centers                *CenterLinks
	BindCipher, HookCipher string
}
type linkHistory struct {
	Current    linkOverrides
	Previous   *linkOverrides
	Last       string
	Generation uint64
}
type LinkInput struct {
	Revision                uint64
	Scope                   string
	Value                   json.RawMessage
	Reset, Undo             bool
	Secret, Sample, Confirm string
}
type LinkState struct {
	Revision, Generation uint64
	Client               ClientLinks
	Directory            DirectoryLinks
	Centers              CenterLinks
	Last                 string
	CanUndo, HasBind     bool
	HookOrigin           string
	Applied              uint64
}
type LinkCheck struct {
	Token                           string
	Generation                      uint64
	Sample, Allowed, Admin, Enabled bool
	Preview                         LinkState
}
type LinkError struct{ Code, Field string }

func (e *LinkError) Error() string     { return e.Code }
func linkErr(code, field string) error { return &LinkError{code, field} }

func serviceHistory(m *model.SystemSetting) (linkHistory, error) {
	var envelope struct{ Services linkHistory }
	if m.WorkspaceJSON != "" {
		if err := json.Unmarshal([]byte(m.WorkspaceJSON), &envelope); err != nil {
			return linkHistory{}, err
		}
	}
	return envelope.Services, nil
}
func setHistory(m *model.SystemSetting, h linkHistory) error {
	// Convert any hour-based legacy values before marking the row migrated.
	if m.WorkspaceJSON == "" {
		if err := PatchWorkspace(m, nil, 0); err != nil {
			return err
		}
	}
	var env map[string]json.RawMessage
	if err := json.Unmarshal([]byte(m.WorkspaceJSON), &env); err != nil {
		return err
	}
	env["Services"], _ = json.Marshal(h)
	raw, err := json.Marshal(env)
	if err != nil || len(raw) > 60<<10 {
		return linkErr("LinkTooLarge", "")
	}
	m.WorkspaceJSON = string(raw)
	return nil
}

// Domain separation keeps the encryption key independent of TOTP. The root
// key stays on the existing persistent volume. Never substitute a fresh key
// for a missing backup when opening retained ciphertext.
func linkCipher(seal bool) (cipher.AEAD, error) {
	path := Config.TwoFactor.KeyFile
	if path == "" {
		return nil, errors.New("missing storage key")
	}
	key, err := storageKey(path, seal)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	derived, err := hkdf.Key(sha256.New, key, nil, "kessoku/linked-services/v1", 32)
	if err != nil {
		return nil, err
	}
	defer clear(derived)
	block, err := aes.NewCipher(derived)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
func linkSecret(seal bool, value, purpose string) (string, error) {
	if value == "" {
		return "", nil
	}
	a, err := linkCipher(seal)
	if err != nil {
		return "", linkErr("LinkStorage", "")
	}
	if seal {
		nonce := make([]byte, a.NonceSize())
		if _, err = rand.Read(nonce); err != nil {
			return "", err
		}
		return base64.StdEncoding.EncodeToString(a.Seal(nonce, nonce, []byte(value), []byte(purpose))), nil
	}
	b, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(b) < a.NonceSize() {
		return "", linkErr("LinkStorage", "")
	}
	raw, err := a.Open(nil, b[:a.NonceSize()], b[a.NonceSize():], []byte(purpose))
	if err != nil {
		return "", linkErr("LinkStorage", "")
	}
	return string(raw), nil
}
func directoryPurpose(d *DirectoryLinks) string { return "ldap\x00" + d.URL + "\x00" + d.BindDN }
func (h linkHistory) resolve(base *config.Config) (*config.Config, error) {
	c := *base
	o := h.Current
	if p := o.Client; p != nil {
		c.Rustdesk.RelayServer = p.Relay
		c.Rustdesk.Key = p.Key
		w := &c.WebClient
		w.Mode = p.Mode
		w.PublicOrigin = p.PublicOrigin
		w.APIOrigin = p.APIOrigin
		w.RendezvousWSSURL = p.Rendezvous
		w.RelayWSSURLs = p.Relays
		w.ServerPublicKey = p.WebKey
	}
	c.WebClient.ProfileGeneration = max(h.Generation, c.WebClient.ProfileGeneration)
	if p := o.Directory; p != nil {
		d := &c.Ldap
		d.Url, d.Enable, d.BaseDn, d.BindDn, d.User = p.URL, p.Enable, p.BaseDN, p.BindDN, p.User
		d.TlsVerify = true
		// A password inherited from a deployment may only be used for that
		// deployment's exact endpoint and bind identity.
		if p.URL != base.Ldap.Url || p.BindDN != base.Ldap.BindDn {
			d.BindPassword = ""
		}
		if o.BindCipher != "" {
			secret, err := linkSecret(false, o.BindCipher, directoryPurpose(p))
			if err != nil {
				return nil, err
			}
			d.BindPassword = secret
		}
	}
	if p := o.Centers; p != nil {
		c.ServerControl.Instances = append([]config.StarryInstance(nil), base.ServerControl.Instances...)
		for j, i := range c.ServerControl.Instances {
			if mode, ok := p.Instances[i.ID]; ok {
				c.ServerControl.Instances[j].Enabled = mode.Enabled
				c.ServerControl.Instances[j].FleetEnabled = mode.Fleet
			}
		}
		if !p.Hook {
			c.ServerControl.FleetWebhook = ""
		} else if o.HookCipher != "" {
			hook, err := linkSecret(false, o.HookCipher, "fleet")
			if err != nil {
				return nil, err
			}
			c.ServerControl.FleetWebhook = hook
		}
	}
	return &c, nil
}
func linkState(c *config.Config, h linkHistory, rev uint64) LinkState {
	w := c.WebClient
	d := c.Ldap
	hook := c.ServerControl.FleetWebhook
	modes := map[string]CenterSwitch{}
	for _, i := range c.ServerControl.Instances {
		modes[i.ID] = CenterSwitch{i.Enabled, i.FleetEnabled}
	}
	state := LinkState{Revision: rev, Generation: w.ProfileGeneration,
		Client:    ClientLinks{c.Rustdesk.RelayServer, strings.TrimSpace(c.Rustdesk.Key), w.EffectiveMode(), w.PublicOrigin, w.APIOrigin, w.RendezvousWSSURL, w.RelayWSSURLs, w.ServerPublicKey},
		Directory: DirectoryLinks{d.Enable, d.Url, d.BaseDn, d.BindDn, d.User},
		Centers:   CenterLinks{modes, hook != ""}, HasBind: d.BindPassword != "", Last: h.Last, CanUndo: h.Previous != nil}
	if u, err := url.Parse(hook); err == nil && u.Host != "" {
		state.HookOrigin = u.Scheme + "://" + u.Host
	}
	if AllService != nil && AllService.SystemSettingService != nil {
		if live := AllService.SystemSettingService.state.Load(); live != nil {
			state.Applied = live.revision
		}
	}
	return state
}
func (s *SystemSettingService) Links() (LinkState, error) {
	m, err := s.Get()
	if err != nil {
		return LinkState{}, err
	}
	h, err := serviceHistory(m)
	if err != nil {
		return LinkState{}, err
	}
	c, err := h.resolve(Config)
	if err != nil {
		return LinkState{}, err
	}
	return linkState(c, h, m.Revision), nil
}

func decodeLink(data []byte, dest any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if len(bytes.TrimSpace(data)) == 0 || bytes.TrimSpace(data)[0] != '{' || dec.Decode(dest) != nil || dec.Decode(new(any)) != io.EOF {
		return linkErr("LinkInvalid", "")
	}
	return nil
}
func (h *linkHistory) edit(q LinkInput, base *config.Config) error {
	prev := h.Current
	o := &h.Current
	if q.Undo {
		if q.Reset || q.Scope != h.Last || h.Previous == nil {
			return linkErr("LinkInvalid", "")
		}
		*o = *h.Previous
	} else {
		if len(q.Secret) > 4096 || strings.ContainsAny(q.Secret, "\r\n\x00") {
			return linkErr("LinkInvalid", "Secret")
		}
		switch q.Scope {
		case "Client":
			if q.Reset {
				o.Client = nil
				break
			}
			p := new(ClientLinks)
			if err := decodeLink(q.Value, p); err != nil {
				return err
			}
			o.Client = p
		case "Directory":
			if q.Reset {
				o.Directory = nil
				o.BindCipher = ""
				break
			}
			p := new(DirectoryLinks)
			if err := decodeLink(q.Value, p); err != nil {
				return err
			}
			if p.URL != base.Ldap.Url || p.BindDN != base.Ldap.BindDn {
				o.BindCipher = ""
			}
			if q.Secret != "" {
				if q.Confirm == "" {
					o.BindCipher = ""
				} else {
					secret, err := linkSecret(true, q.Secret, directoryPurpose(p))
					if err != nil {
						return err
					}
					o.BindCipher = secret
				}
			}
			o.Directory = p
		case "Centers":
			if q.Reset {
				o.Centers = nil
				o.HookCipher = ""
				break
			}
			p := new(CenterLinks)
			if err := decodeLink(q.Value, p); err != nil {
				return err
			}
			if len(p.Instances) != len(base.ServerControl.Instances) {
				return linkErr("LinkInvalid", "Instances")
			}
			for _, i := range base.ServerControl.Instances {
				mode, ok := p.Instances[i.ID]
				if !ok || mode.Fleet && !mode.Enabled {
					return linkErr("LinkInvalid", "Instances")
				}
			}
			if !p.Hook {
				o.HookCipher = ""
			} else if q.Secret != "" {
				if q.Confirm == "" {
					o.HookCipher = ""
				} else {
					secret, err := linkSecret(true, q.Secret, "fleet")
					if err != nil {
						return err
					}
					o.HookCipher = secret
				}
			} else if base.ServerControl.FleetWebhook == "" {
				return linkErr("LinkHook", "Hook")
			}
			o.Centers = p
		default:
			return linkErr("LinkInvalid", "")
		}
	}
	h.Previous = &prev
	h.Last = q.Scope
	return nil
}

func verifyClientLinks(old, c *config.Config, p WorkspacePolicy) error {
	r := c.Rustdesk
	if r.RelayServer != old.Rustdesk.RelayServer {
		host, port, err := net.SplitHostPort(r.RelayServer)
		n, e := strconv.ParseUint(port, 10, 16)
		if err != nil || e != nil || n == 0 || host == "" || len(host) > 253 || strings.ContainsAny(host, " /\\?#@\r\n\t\x00") {
			return linkErr("LinkRelay", "Relay")
		}
	}
	w := c.WebClient
	if r.Key != old.Rustdesk.Key || w.Enabled() {
		k, err := config.DecodeServerPublicKey(strings.TrimSpace(r.Key))
		if err != nil {
			return linkErr("LinkKey", "Key")
		}
		if w.Enabled() {
			wk, err := config.DecodeServerPublicKey(w.ServerPublicKey)
			if err != nil || !bytes.Equal(wk, k) {
				return linkErr("LinkMismatch", "WebKey")
			}
		}
	}
	auth := c.Auth
	auth.MaximumTokenTTL = time.Duration(p.Limit) * time.Second
	w.ConnectionTokenTTL = time.Duration(p.Connection) * time.Second
	if w.Enabled() && w.Listen == "" {
		return linkErr("LinkListen", "Mode")
	}
	err := w.Validate(auth)
	if err == nil && !w.Enabled() && !reflect.DeepEqual(w, old.WebClient) {
		err = w.ValidateEndpoints(true)
	}
	if err != nil {
		for _, pair := range [][2]string{{"server-public-key", "WebKey"}, {"public-origin", "PublicOrigin"}, {"api-origin", "APIOrigin"}, {"rendezvous-wss", "Rendezvous"}, {"relay-wss", "Relays"}, {"connection-token", "Connection"}, {"listen", "Mode"}} {
			if strings.Contains(err.Error(), pair[0]) {
				return linkErr("LinkWeb", pair[1])
			}
		}
		return linkErr("LinkWeb", "Mode")
	}
	return nil
}
func verifyDirectory(d config.Ldap, sample string, check *LinkCheck) error {

	if d.Enable && d.BindPassword == "" {
		return linkErr("LinkBind", "Secret")
	}
	if d.BindDn != "" {
		if _, err := ldap.ParseDN(d.BindDn); err != nil {
			return linkErr("LinkInvalid", "BindDN")
		}
	}
	// Validate optional attributes and syntax even for an inactive draft.
	probe := d
	probe.Enable = true
	if !d.Enable {
		if probe.BindPassword == "" {
			probe.BindPassword = "unused"
		}
		if probe.BaseDn == "" {
			probe.BaseDn = "dc=example"
		}
		if probe.BindDn == "" {
			probe.BindDn = "cn=readonly"
		}
		if probe.Url == "" {
			probe.Url = "ldaps://example.invalid"
		}
		probe.TlsVerify = true
		probe.TlsCaFile = ""
	}
	if err := probe.Validate(); err != nil {
		if strings.Contains(err.Error(), "tls-ca-file") {
			return linkErr("LinkBind", "Directory")
		}
		for _, pair := range [][2]string{{"user.base-dn", "User.BaseDn"}, {"enable-attr", "User.EnableAttr"}, {"admin-group", "User.AdminGroup"}, {"allow-group", "User.AllowGroup"}, {"username", "User.Username"}, {"email", "User.Email"}, {"first-name", "User.FirstName"}, {"last-name", "User.LastName"}, {"filter", "User.Filter"}, {"base-dn", "BaseDN"}, {"url", "URL"}} {
			if strings.Contains(err.Error(), pair[0]) {
				return linkErr("LinkInvalid", pair[1])
			}
		}
		return linkErr("LinkInvalid", "Directory")
	}
	if !d.Enable {
		return nil
	}
	ls := &LdapService{}
	conn, err := ls.connectAndBindAdmin(&d)
	if err != nil {
		return linkErr("LinkBind", "BindDN")
	}
	defer conn.Close()
	for _, base := range []string{ls.baseDnUser(&d), d.User.AllowGroup, d.User.AdminGroup} {
		if base == "" {
			continue
		}
		result, e := conn.Search(ldap.NewSearchRequest(base, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 5, false, "(objectClass=*)", []string{"1.1"}, nil))
		if e != nil || len(result.Entries) != 1 {
			return linkErr("LinkSearch", "BaseDN")
		}
	}
	if sample != "" {
		if len(sample) > 256 {
			return linkErr("LinkInvalid", "Sample")
		}
		result, e := conn.Search(ls.buildUserSearchRequest(&d, ls.filterField(ls.fieldUsername(&d), sample)))
		if e != nil || len(result.Entries) != 1 {
			return linkErr("LinkSearch", "Sample")
		}
		u := ls.userResultToLdapUser(&d, result.Entries[0])
		check.Sample = true
		check.Enabled = u.Enabled
		check.Admin = ls.isUserAdmin(&d, u)
		check.Allowed = check.Enabled && (check.Admin || d.User.AllowGroup == "" || ls.isUserInGroup(&d, u, d.User.AllowGroup))
	}
	return nil
}

func verifyCenters(ctx context.Context, old, c *config.Config) error {
	if err := c.ServerControl.Validate(); err != nil {
		if strings.Contains(err.Error(), "fleet-webhook") {
			return linkErr("LinkHook", "Hook")
		}
		return linkErr("LinkCenter", "Instances")
	}
	if hook := c.ServerControl.FleetWebhook; hook != "" {
		u, e := url.Parse(hook)
		if e != nil || u.Port() == "0" || strings.ContainsAny(hook, "\r\n\t ") {
			return linkErr("LinkHook", "Hook")
		}
	}
	probe := NewStarryControlService(c, nil, Auth)
	for j, i := range c.ServerControl.Instances {
		before := old.ServerControl.Instances[j]
		if !i.Enabled || before.Enabled && (before.FleetEnabled || !i.FleetEnabled) {
			continue
		}
		provider, err := probe.provider(i.ID, false)
		if err != nil {
			return linkErr("LinkCenter", i.ID)
		}
		if _, err = provider.Capabilities(ctx); err != nil {
			return linkErr("LinkCenter", i.ID)
		}
	}
	return nil
}

var reviewKey = func() (key [32]byte) { rand.Read(key[:]); return }()

func linkToken(q LinkInput, actor uint, stamp int64) string {
	q.Confirm = ""
	msg, _ := json.Marshal(q)
	hash := hmac.New(sha256.New, reviewKey[:])
	fmt.Fprintf(hash, "%d:%d:", actor, stamp)
	hash.Write(msg)
	return fmt.Sprintf("%d.%x", stamp, hash.Sum(nil))
}

// A confirmation is specific to the reviewed inputs, operator and database
// revision. Repeat validation on apply, including the remote dependency checks.
func (s *SystemSettingService) ChangeLinks(ctx context.Context, actor uint, requestID string, q LinkInput) (LinkCheck, error) {
	var check LinkCheck
	m, err := s.Get()
	if err != nil {
		return check, err
	}
	if m.Revision != q.Revision {
		return check, ErrPolicyConflict
	}
	if q.Confirm != "" {
		stamp, _, _ := strings.Cut(q.Confirm, ".")
		ts, e := strconv.ParseInt(stamp, 10, 64)
		age := time.Now().Unix() - ts
		if e != nil || age < 0 || age > 300 || !hmac.Equal([]byte(q.Confirm), []byte(linkToken(q, actor, ts))) {
			return check, linkErr("LinkReview", "")
		}
	}
	h, err := serviceHistory(m)
	if err != nil {
		return check, err
	}
	old, err := h.resolve(Config)
	if err != nil {
		return check, err
	}
	if err = h.edit(q, old); err != nil {
		return check, err
	}
	c, err := h.resolve(Config)
	if err != nil {
		return check, err
	}
	// A preview may check an LDAP bind or webhook URL, but must not create
	// a storage key or write the proposed credential to the settings row.
	if q.Confirm == "" && q.Secret != "" && !q.Reset && !q.Undo {
		switch q.Scope {
		case "Directory":
			c.Ldap.BindPassword = q.Secret
		case "Centers":
			if h.Current.Centers.Hook {
				c.ServerControl.FleetWebhook = q.Secret
			}
		}
	}
	p, err := WorkspaceFor(m)
	if err != nil {
		return check, err
	}
	switch q.Scope {
	case "Client":
		if !reflect.DeepEqual(c.WebClient, old.WebClient) {
			h.Generation = old.WebClient.ProfileGeneration + 1
			c.WebClient.ProfileGeneration = h.Generation
		}
		err = verifyClientLinks(old, c, p)
	case "Directory":
		if c.Ldap.Enable || h.Current.Directory != nil {
			err = verifyDirectory(c.Ldap, q.Sample, &check)
		}
	case "Centers":
		err = verifyCenters(ctx, old, c)
	default:
		return check, linkErr("LinkInvalid", "")
	}
	if err != nil {
		return check, err
	}
	if err = setHistory(m, h); err != nil {
		return check, err
	}
	check.Generation = c.WebClient.ProfileGeneration
	check.Preview = linkState(c, h, m.Revision)
	if q.Confirm == "" {
		if c.WebClient.Enabled() && !old.WebClient.Enabled() && s.PrepareWeb != nil {
			done, e := s.PrepareWeb(c.WebClient)
			if e != nil {
				return check, linkErr("LinkListen", "Mode")
			}
			done(false)
		}
		check.Token = linkToken(q, actor, time.Now().Unix())
		return check, nil
	}
	if err = s.UpdateContext(ctx, actor, requestID, m); err != nil {
		return check, err
	}
	check.Preview, err = s.Links()
	return check, err
}

// RuntimeConfig only returns published immutable snapshots. Keep deployment
// defaults intact for reset, CLI commands and independent test configurations.
func RuntimeConfig(base *config.Config) *config.Config {
	if base != nil && base == Config && AllService != nil && AllService.SystemSettingService != nil {
		if state := AllService.SystemSettingService.state.Load(); state != nil && state.runtime != nil {
			return state.runtime
		}
	}
	return base
}
func (s *StarryControlService) live() *StarryControlService {
	if s != nil && AllService != nil && AllService.StarryControlService == s && AllService.SystemSettingService != nil {
		if state := AllService.SystemSettingService.state.Load(); state != nil && state.control != nil {
			return state.control
		}
	}
	return s
}

func (s *SystemSettingService) StartWeb(prepare func(config.WebClient) (func(bool), error)) error {
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	w := RuntimeConfig(Config).WebClient
	if w.Enabled() {
		done, err := prepare(w)
		if err != nil {
			return err
		}
		done(true)
	}
	s.PrepareWeb = prepare
	return nil
}

func (s *SystemSettingService) RunFleet() func() {
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	stop := AllService.StarryControlService.live().StartFleet(DB)
	s.ReloadFleet = func(control *StarryControlService) {
		stop()
		stop = control.StartFleet(DB)
	}
	return func() {
		s.publishMu.Lock()
		defer s.publishMu.Unlock()
		s.ReloadFleet = nil
		stop()
	}
}
