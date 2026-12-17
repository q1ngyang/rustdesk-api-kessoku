package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

//go:embed setup/index.html
var setupTemplate string

//go:embed setup/locales/*.json
var setupTranslations embed.FS

// Embed the translations in the bootstrap page. There may be no Internet
// connection or running API when the administrator chooses a language.
var setupPage = renderSetupPage()

func renderSetupPage() []byte {
	locales := make(map[string]json.RawMessage)
	entries, err := setupTranslations.ReadDir("setup/locales")
	if err != nil {
		panic(err)
	}
	for _, entry := range entries {
		data, err := setupTranslations.ReadFile("setup/locales/" + entry.Name())
		if err != nil {
			panic(err)
		}
		locales[strings.TrimSuffix(entry.Name(), ".json")] = data
	}
	encoded, err := json.Marshal(locales)
	if err != nil {
		panic(err)
	}
	sources, err := json.Marshal(defaultSetupSources())
	if err != nil {
		panic(err)
	}
	return []byte(strings.NewReplacer("__SETUP_LOCALES__", string(encoded), "__GEO_SOURCES__", string(sources)).Replace(setupTemplate))
}

//go:embed setup/brand.svg
var setupBrand []byte

//go:embed setup/brand-dark.svg
var setupBrandDark []byte

type setupServer struct {
	home, bin, assets, exe, live string
	mu                           sync.Mutex
	host, session                string
	until                        time.Time
	initial                      net.Listener
	gateway                      http.Handler
	installed                    bool
	group                        []*siteProcess
}

func init() {
	addSetup = func(root *cobra.Command) {
		var home string
		var rescue bool
		setup := &cobra.Command{Use: "setup", Short: "Start guided installation or run the managed single-host site", Args: cobra.NoArgs,
			RunE: func(_ *cobra.Command, _ []string) error {
				exe, e := os.Executable()
				if e != nil {
					return e
				}
				base, e := filepath.Abs(home)
				if e != nil {
					return e
				}
				if e = os.MkdirAll(base, 0700); e != nil {
					return e
				}
				s := &setupServer{exe: exe, home: base, live: filepath.Join(base, "live"), bin: filepath.Dir(exe), assets: filepath.Join(filepath.Dir(exe), "resources")}
				return s.serve(rescue)
			}}
		setup.PersistentFlags().StringVar(&home, "home", "./deployment", "persistent site directory")
		setup.Flags().BoolVar(&rescue, "rescue", false, "reopen HTTP on loopback for SSH recovery only")
		setup.AddCommand(&cobra.Command{Use: "code", Short: "Print a new 15-minute single-use code for this site", Args: cobra.NoArgs,
			RunE: func(c *cobra.Command, _ []string) error {
				code := rand.Text()
				if e := putFile(filepath.Join(home, ".code"), []byte(code)); e != nil {
					return e
				}
				fmt.Fprintln(c.OutOrStdout(), code)
				return nil
			}})
		setup.AddCommand(offlineExport(&home))
		root.AddCommand(setup)
	}
}

func setupEntry(host string, rescue, installed bool) string {
	switch {
	case rescue && installed:
		return "SSH recovery only at http://127.0.0.1:21114/dash/"
	case host != "":
		return "Open https://" + host + "/_setup/ for setup or maintenance"
	case rescue:
		return "Open http://127.0.0.1:21114/ through an SSH tunnel to configure HTTPS"
	default:
		return "Open http://<server-ip>:21114/ to configure HTTPS"
	}
}

func (s *setupServer) serve(rescue bool) error {
	guard, e := os.OpenFile(filepath.Join(s.home, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer guard.Close()
	if syscall.Flock(int(guard.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return errors.New("setup already running")
	}
	back, e := net.Listen("tcp", "127.0.0.1:21124")
	if e != nil {
		return e
	}
	defer back.Close()
	raw, e := os.ReadFile(filepath.Join(s.home, "https.host"))
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	s.host = string(raw)
	if e == nil && !validSite(s.host) {
		return errors.New("invalid https.host")
	}
	_, e = os.Stat(s.live)
	if e == nil {
		if s.host == "" {
			return errors.New("https.host missing")
		}
		if e = s.start(true); e != nil {
			return e
		}
		s.installed = true
	} else if !os.IsNotExist(e) {
		return e
	}
	defer s.stop()
	u, _ := url.Parse("http://127.0.0.1:21126")
	s.gateway = setupGateway(u)
	serve := func(l net.Listener, handler http.Handler) *http.Server {
		h := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second, ReadTimeout: 30 * time.Minute, MaxHeaderBytes: 32 << 10}
		go func() {
			if err := h.Serve(l); err != nil && !errors.Is(err, net.ErrClosed) && !errors.Is(err, http.ErrServerClosed) {
				log.Print(err)
			}
		}()
		return h
	}
	entry := setupEntry(s.host, rescue, s.installed)
	if s.host == "" || rescue {
		addr := ":21114"
		if rescue {
			addr = "127.0.0.1:21114"
		}
		l, e := net.Listen("tcp", addr)
		if e != nil {
			return e
		}
		if !rescue {
			s.initial = l
		}
		pub := serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			s.mu.Lock()
			installed := s.installed
			s.mu.Unlock()
			if rescue && installed && !strings.HasPrefix(r.URL.Path, "/_setup/") {
				h, _, _ := net.SplitHostPort(r.Host)
				if h != "127.0.0.1" && h != "localhost" {
					http.Error(w, "Use an SSH tunnel to localhost", 403)
					return
				}
				// Rescue mode has no upstream reverse proxy.
				r.Header.Del("X-Forwarded-Proto")
				r.Header.Del("X-Forwarded-For")
				s.gateway.ServeHTTP(w, r)
				return
			}
			if r.Method != "GET" {
				http.Error(w, "Use HTTPS", 403)
				return
			}
			setupStatic(w, r)
		}))
		defer pub.Close()
	}
	srv := serve(back, s)
	defer srv.Close()
	log.Printf("Guided setup. %s. HTTPS upstream 127.0.0.1:21124. Generate a code with %s setup code --home %q", entry, s.exe, s.home)
	ctx, done := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer done()
	tick := time.NewTicker(4 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			s.mu.Lock()
			s.stop()
			s.mu.Unlock()
			return nil
		case <-tick.C:
			if !s.mu.TryLock() {
				continue
			}
			for _, p := range s.group {
				select {
				case <-p.done:
					log.Printf("%s exited, restarting", p.name)
					if e := p.run(); e != nil {
						log.Print(e)
					}
				default:
				}
			}
			s.mu.Unlock()
		}
	}
}

func setupStatic(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self' https:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if r.URL.Path == "/_setup/brand.svg" || r.URL.Path == "/_setup/brand-dark.svg" {
		w.Header().Set("Content-Type", "image/svg+xml")
		if r.URL.Path == "/_setup/brand-dark.svg" {
			w.Write(setupBrandDark)
		} else {
			w.Write(setupBrand)
		}
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(setupPage)
}
func (s *setupServer) verify(code string) bool {
	path := filepath.Join(s.home, ".code")
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || time.Since(st.ModTime()) > 15*time.Minute {
		return false
	}
	b, e := io.ReadAll(io.LimitReader(f, 128))
	return e == nil && len(b) >= 20 && subtle.ConstantTimeCompare(b, []byte(code)) == 1 && os.Remove(path) == nil
}
func (s *setupServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/_setup/open" {
		control := http.NewResponseController(w)
		_ = control.SetReadDeadline(time.Now().Add(10 * time.Second))
	}
	host := strings.ToLower(strings.TrimSuffix(r.Host, ":443"))
	if !validSite(host) || r.Header.Get("X-Forwarded-Proto") != "https" {
		http.Error(w, "HTTPS_PROXY", 403)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.host != "" && s.host != host {
		http.Error(w, "DOMAIN", 403)
		return
	}
	path := r.URL.Path
	if path == "/_setup/ready" && r.Method == "GET" {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, "kessoku-https:"+host)
		return
	}
	if !strings.HasPrefix(path, "/_setup/") && s.installed {
		if path == "/" {
			http.Redirect(w, r, "/dash/", 302)
			return
		}
		s.mu.Unlock()
		defer s.mu.Lock()
		s.gateway.ServeHTTP(w, r)
		return
	}
	if r.Method == "GET" && (path == "/" || path == "/_setup/" || path == "/_setup/brand.svg" || path == "/_setup/brand-dark.svg") {
		setupStatic(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "POST" || r.Header.Get("Origin") != "https://"+host {
		http.Error(w, "ORIGIN", 403)
		return
	}
	if path == "/_setup/open" {
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 128))
		if e != nil || !s.verify(strings.TrimSpace(string(b))) {
			http.Error(w, "CODE", 403)
			return
		}
		if e = putFile(filepath.Join(s.home, "https.host"), []byte(host)); e != nil {
			http.Error(w, "STORAGE", 500)
			return
		}
		s.host = host
		if s.initial != nil {
			s.initial.Close()
			s.initial = nil
		}
		s.session = rand.Text()
		s.until = time.Now().Add(20 * time.Minute)
		http.SetCookie(w, &http.Cookie{Name: "__Host-setup", Value: s.session, Secure: true, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 1200})
	} else if c, e := r.Cookie("__Host-setup"); e != nil || s.session == "" || c.Value != s.session || time.Now().After(s.until) {
		http.Error(w, "CODE", 403)
		return
	}
	switch path {
	case "/_setup/open", "/_setup/state":
	case "/_setup/install", "/_setup/restore":
		if s.installed {
			http.Error(w, "INSTALLED", 409)
			return
		}
		err := s.install(r, w, path == "/_setup/restore")
		if err != nil {
			log.Printf("setup: %v", err)
			http.Error(w, setupReason(err), 400)
			return
		}
	case "/_setup/backup":
		if !s.installed {
			http.Error(w, "EMPTY", 409)
			return
		}
		s.sendBackup(w, r)
		return
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	plan, _ := loadPlan(s.live)
	json.NewEncoder(w).Encode(map[string]any{"installed": s.installed, "site": plan, "docker": inContainer(), "checks": s.checks(plan)})
}
func inContainer() bool { _, e := os.Stat("/.dockerenv"); return e == nil }
func setupReason(e error) string {
	switch e.Error() {
	case "MMDB_URL", "MMDB", "DOMAIN", "ADMIN", "MODE", "PUBLIC_KEY", "SERVER_NAME", "MIGRATE", "STARRY_BIN", "ARCHIVE", "PORT", "START", "START_AGENT", "START_API", "START_HBBS", "START_HBBR", "ASSETS":
		return e.Error()
	}
	return "STORAGE"
}

// The guided HTTPS listener is bound exclusively to loopback. Its outer
// proxy sets X-Forwarded-For to the socket peer. Rewrite, unlike Director,
// runs after the proxy has removed old forwarding headers. Changing the
// outbound request's RemoteAddr would still forward the loopback address.
func setupGateway(target *url.URL) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.Out.Host = r.In.Host
		r.Out.Header.Del("X-Real-IP")
		r.SetXForwarded()
		host, _, err := net.SplitHostPort(r.In.RemoteAddr)
		if err != nil || !net.ParseIP(host).IsLoopback() || r.In.Header.Get("X-Forwarded-Proto") != "https" {
			return
		}
		r.Out.Header.Set("X-Forwarded-Proto", "https")
		chain := r.In.Header.Values("X-Forwarded-For")
		if len(chain) == 0 {
			return
		}
		last := chain[len(chain)-1]
		if client := net.ParseIP(strings.TrimSpace(last[strings.LastIndexByte(last, ',')+1:])); client != nil {
			r.Out.Header.Set("X-Forwarded-For", client.String())
		}
	}}
}
