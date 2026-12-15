package proxy

import (
	"slices"
	"strings"
	"testing"
)

func TestParseScutilProxy(t *testing.T) {
	// 1. Separate HTTP + HTTPS + ExceptionsList
	scutilHTTP := `<dictionary> {
  ExceptionsList : <array> {
    0 : 127.0.0.1
    1 : localhost
    2 : *.local
  }
  HTTPEnable : 1
  HTTPPort : 7897
  HTTPProxy : 127.0.0.1
  HTTPSEnable : 1
  HTTPSPort : 7898
  HTTPSProxy : 127.0.0.1
  SOCKSEnable : 0
}`
	sp := ParseScutilProxy(scutilHTTP)
	if !sp.HTTPEnable || sp.HTTPProxy != "127.0.0.1" || sp.HTTPPort != 7897 {
		t.Errorf("HTTP = %+v", sp)
	}
	if !sp.HTTPSEnable || sp.HTTPSProxy != "127.0.0.1" || sp.HTTPSPort != 7898 {
		t.Errorf("HTTPS = %+v", sp)
	}
	if !slices.Equal(sp.Exceptions, []string{"127.0.0.1", "localhost", "*.local"}) {
		t.Errorf("Exceptions = %v", sp.Exceptions)
	}

	// 2. SOCKS only
	scutilSOCKS := `<dictionary> {
  HTTPEnable : 0
  HTTPSEnable : 0
  SOCKSEnable : 1
  SOCKSProxy : 127.0.0.1
  SOCKSPort : 7891
}`
	spSocks := ParseScutilProxy(scutilSOCKS)
	if !spSocks.SOCKSEnable || spSocks.SOCKSProxy != "127.0.0.1" || spSocks.SOCKSPort != 7891 {
		t.Errorf("SOCKS = %+v", spSocks)
	}

	// 3. PAC enabled
	scutilPAC := `<dictionary> {
  ProxyAutoConfigEnable : 1
  ProxyAutoConfigURLString : http://127.0.0.1:7890/pac
}`
	spPAC := ParseScutilProxy(scutilPAC)
	if !spPAC.PACEnable || spPAC.PACURL != "http://127.0.0.1:7890/pac" {
		t.Errorf("PAC = %+v", spPAC)
	}

	// 4. All disabled
	spNone := ParseScutilProxy("<dictionary> {\n  HTTPEnable : 0\n  HTTPSEnable : 0\n}\n")
	if spNone.HTTPEnable || spNone.HTTPSEnable || spNone.SOCKSEnable || spNone.PACEnable {
		t.Errorf("expected all disabled: %+v", spNone)
	}
}

func TestResolveThreeModes(t *testing.T) {
	inherited := []string{"HTTP_PROXY=http://env-proxy:8080", "HTTPS_PROXY=http://env-proxy:8080"}
	sys := SystemProxy{
		HTTPEnable:  true,
		HTTPProxy:   "127.0.0.1",
		HTTPPort:    7897,
		HTTPSEnable: true,
		HTTPSProxy:  "127.0.0.1",
		HTTPSPort:   7898,
		Exceptions:  []string{"localhost", "127.0.0.1"},
	}

	// Manual mode overrides both system and inherited
	rManual := resolveForOS(Config{Mode: ModeManual, ManualURL: "http://user:secret@127.0.0.1:9000", NoProxy: "localhost"}, sys, inherited, "darwin")
	if rManual.HTTPProxy != "http://user:secret@127.0.0.1:9000" || rManual.HTTPSProxy != "http://user:secret@127.0.0.1:9000" {
		t.Errorf("manual = %+v", rManual)
	}
	if strings.Contains(rManual.SourceDesc, "secret") || !strings.Contains(rManual.SourceDesc, "user:***@") {
		t.Errorf("manual SourceDesc leaked password: %q", rManual.SourceDesc)
	}
	if !slices.Contains(rManual.EnvPairs, "http_proxy=http://user:secret@127.0.0.1:9000") || !slices.Contains(rManual.EnvPairs, "HTTP_PROXY=http://user:secret@127.0.0.1:9000") {
		t.Errorf("expected both upper and lower case env pairs: %v", rManual.EnvPairs)
	}

	// System mode on darwin keeps HTTP and HTTPS separate and merges ExceptionsList with DefaultNoProxy
	rSys := resolveForOS(Config{Mode: ModeSystem}, sys, inherited, "darwin")
	if rSys.HTTPProxy != "http://127.0.0.1:7897" || rSys.HTTPSProxy != "http://127.0.0.1:7898" {
		t.Errorf("system separate HTTP/HTTPS = %+v", rSys)
	}
	if !strings.Contains(rSys.NoProxy, "127.0.0.1") || !strings.Contains(rSys.NoProxy, "::1") || !strings.Contains(rSys.NoProxy, ".local") {
		t.Errorf("expected ExceptionsList merged with defaults, got NoProxy=%q", rSys.NoProxy)
	}

	// System mode with HTTP only fills HTTPS too
	rHTTPOnly := resolveForOS(Config{Mode: ModeSystem}, SystemProxy{HTTPEnable: true, HTTPProxy: "127.0.0.1", HTTPPort: 7897}, nil, "darwin")
	if rHTTPOnly.HTTPProxy != "http://127.0.0.1:7897" || rHTTPOnly.HTTPSProxy != "http://127.0.0.1:7897" {
		t.Errorf("HTTP-only system proxy should mirror to HTTPS: %+v", rHTTPOnly)
	}

	// System mode with PAC warns and falls back to inherited env
	rPAC := resolveForOS(Config{Mode: ModeSystem}, SystemProxy{PACEnable: true}, inherited, "darwin")
	if rPAC.PACWarning == "" || rPAC.HTTPProxy != "http://env-proxy:8080" {
		t.Errorf("PAC fallback = %+v", rPAC)
	}

	// Direct mode strips all proxies
	rDirect := resolveForOS(Config{Mode: ModeDirect}, sys, inherited, "darwin")
	if len(rDirect.EnvPairs) != 0 || rDirect.HTTPProxy != "" {
		t.Errorf("direct should have no proxy pairs: %+v", rDirect)
	}
	applied := ApplyToEnv(append([]string{"HOME=/Users/demo"}, inherited...), Config{Mode: ModeDirect})
	for _, kv := range applied {
		if strings.Contains(strings.ToUpper(kv), "PROXY") {
			t.Errorf("direct ApplyToEnv did not strip proxy var: %q", kv)
		}
	}
}

func TestRedactAndValidateManualURL(t *testing.T) {
	if got := Redact("http://alice:s3cr3t@127.0.0.1:7897"); got != "http://alice:***@127.0.0.1:7897" {
		t.Errorf("Redact = %q", got)
	}
	if got := Redact("http://127.0.0.1:7897"); got != "http://127.0.0.1:7897" {
		t.Errorf("Redact(no auth) = %q", got)
	}

	for _, ok := range []string{"http://127.0.0.1:7897", "https://proxy.example.com:8443", "socks5://127.0.0.1:1080", "socks5h://u:p@127.0.0.1:1080"} {
		if err := ValidateManualURL(ok); err != nil {
			t.Errorf("ValidateManualURL(%q) unexpected err: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "127.0.0.1:7897", "ftp://127.0.0.1:21", "http://127.0.0.1:99999", "http://:7897"} {
		if err := ValidateManualURL(bad); err == nil {
			t.Errorf("ValidateManualURL(%q) expected error, got nil", bad)
		}
	}
}
