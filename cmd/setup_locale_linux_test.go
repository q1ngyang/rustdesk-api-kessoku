package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// Check the page served by the binary, including the bootstrap HTTP route,
// without depending on admin-web resources or an already running API.
func TestSetupEmbeddedLanguages(t *testing.T) {
	_, body, ok := bytes.Cut(setupPage, []byte("const locales="))
	if !ok || bytes.Contains(body, []byte("__SETUP_LOCALES__")) {
		t.Fatal("missing setup translations")
	}
	var bundle map[string]map[string]string
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(&bundle); err != nil {
		t.Fatal(err)
	}
	languages := []string{"zh-CN", "zh-TW", "en", "ja", "ko", "fr", "es", "ru"}
	if len(bundle) != len(languages) || len(bundle["en"]) == 0 {
		t.Fatal("unexpected language bundle")
	}
	for _, match := range regexp.MustCompile(`data-t="(\w+)"|\bt\('(\w+)'\)|throw Error\('(\w+)'\)`).FindAllStringSubmatch(setupTemplate, -1) {
		key := strings.Join(match[1:], "")
		if bundle["en"][key] == "" {
			t.Errorf("unknown setup label %s", key)
		}
	}
	for _, locale := range languages {
		words := bundle[locale]
		if len(words) != len(bundle["en"]) || !strings.Contains(setupTemplate, `<option value="`+locale+`">`) {
			t.Errorf("missing or incomplete setup language %s", locale)
		}
		for key, ref := range bundle["en"] {
			if strings.TrimSpace(words[key]) == "" || strings.Count(words[key], "{host}") != strings.Count(ref, "{host}") {
				t.Errorf("invalid setup translation %s/%s", locale, key)
			}
		}
	}
}

func TestSetupProxyForwardsSecureWebSocketScheme(t *testing.T) {
	// Trusted WSS signalling requires its own X-Forwarded-Proto. A working
	// /_setup/ready response on the regular HTTP location cannot prove it.
	_, ws, ok := strings.Cut(setupTemplate, "const ws=")
	ws, _, end := strings.Cut(ws, "const body=")
	if !ok || !end || strings.Count(ws, "proxy_set_header X-Forwarded-Proto https;") != 1 ||
		!strings.Contains(ws, "proxy_set_header Upgrade $http_upgrade;") ||
		!strings.Contains(ws, "proxy_set_header X-Forwarded-For $remote_addr;") {
		t.Fatal("nginx and control panel templates must preserve trusted WSS and client address")
	}
}

func TestSetupSourceModes(t *testing.T) {
	p := sitePlan{Mode: "local", GeoDownload: true}
	defaults, e := setupSources(p)
	if e != nil || len(defaults) != 3 {
		t.Fatal(e)
	}
	for _, value := range defaults {
		if !bytes.Contains(setupPage, []byte(value)) {
			t.Fatal("different defaults")
		}
	}
	p.GeoSources = defaults
	p.GeoSources["city"] = "https://cdn.example.org/map?kind=city"
	got, e := setupSources(p)
	if e != nil || got["city"] != p.GeoSources["city"] {
		t.Fatal(e)
	}
	for _, v := range []string{"", "http://example.com/city", "https://user@example.org/x", "https://example.org/#frag", "https://example.org:90000/x", "https://example.org/a b", "https://example.org/\u200b"} {
		p.GeoSources["city"] = v
		if _, e := setupSources(p); e == nil {
			t.Errorf("accepted invalid URL %q", v)
		}
	}
	p.GeoDownload = false
	if _, e := setupSources(p); e == nil {
		t.Error("upload with urls")
	}
	p.GeoSources = nil
	if src, e := setupSources(p); e != nil || src != nil {
		t.Error("no download expected")
	}
	if bytes.Equal(setupBrand, setupBrandDark) || !bytes.Contains(setupPage, []byte("brand-dark.svg")) {
		t.Fatal("theme logos")
	}
}
