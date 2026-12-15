package proxy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Mode controls how mise and uv subprocesses route network traffic.
type Mode string

const (
	ModeSystem Mode = "system"
	ModeManual Mode = "manual"
	ModeDirect Mode = "direct"

	DefaultNoProxy = "localhost,127.0.0.1,::1,.local"
)

// Config holds the user's proxy preference.
type Config struct {
	Mode      Mode
	ManualURL string
	NoProxy   string
}

// SystemProxy holds parsed macOS `scutil --proxy` settings.
type SystemProxy struct {
	HTTPEnable  bool
	HTTPProxy   string
	HTTPPort    int
	HTTPSEnable bool
	HTTPSProxy  string
	HTTPSPort   int
	SOCKSEnable bool
	SOCKSProxy  string
	SOCKSPort   int
	PACEnable   bool
	PACURL      string
	Exceptions  []string
}

// Resolved represents the effective proxy environment variables and display summary.
type Resolved struct {
	EnvPairs   []string
	SourceDesc string
	PACWarning string
	HTTPProxy  string
	HTTPSProxy string
	AllProxy   string
	NoProxy    string
}

var (
	currentMu  sync.RWMutex
	currentCfg = Config{Mode: ModeSystem, NoProxy: DefaultNoProxy}
)

// SetCurrent sets the process-wide proxy config read by mise and uv subprocesses.
func SetCurrent(cfg Config) {
	if cfg.Mode == "" {
		cfg.Mode = ModeSystem
	}
	if strings.TrimSpace(cfg.NoProxy) == "" {
		cfg.NoProxy = DefaultNoProxy
	}
	currentMu.Lock()
	currentCfg = cfg
	currentMu.Unlock()
}

// Current returns the active process-wide proxy config.
func Current() Config {
	currentMu.RLock()
	cfg := currentCfg
	currentMu.RUnlock()
	if cfg.Mode == "" {
		cfg.Mode = ModeSystem
	}
	if strings.TrimSpace(cfg.NoProxy) == "" {
		cfg.NoProxy = DefaultNoProxy
	}
	return cfg
}

// ValidateManualURL verifies that raw is a valid http/https/socks5/socks5h proxy URL with a valid port.
func ValidateManualURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("代理地址不能为空")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("代理 URL 格式无效: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return fmt.Errorf("不支持的代理协议 %q（仅支持 http / https / socks5 / socks5h）", u.Scheme)
	}
	if u.Hostname() == "" {
		return fmt.Errorf("代理地址缺少主机名")
	}
	if p := u.Port(); p != "" {
		port, err := strconv.Atoi(p)
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("代理端口无效: %q", p)
		}
	}
	return nil
}

// Redact masks any password embedded in a proxy URL (e.g. http://user:***@host:port).
func Redact(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return raw
	}
	if _, hasPass := u.User.Password(); !hasPass {
		return raw
	}
	user := u.User.Username()
	// Build manually so "***" is not percent-encoded
	var b strings.Builder
	if u.Scheme != "" {
		b.WriteString(u.Scheme)
		b.WriteString("://")
	}
	b.WriteString(user)
	b.WriteString(":***@")
	b.WriteString(u.Host)
	if u.Path != "" {
		b.WriteString(u.Path)
	}
	if u.RawQuery != "" {
		b.WriteByte('?')
		b.WriteString(u.RawQuery)
	}
	return b.String()
}

// ParseScutilProxy parses macOS `scutil --proxy` output into a SystemProxy struct.
func ParseScutilProxy(output string) SystemProxy {
	var sp SystemProxy
	inExceptions := false
	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if inExceptions {
			if line == "}" {
				inExceptions = false
				continue
			}
			if idx := strings.IndexByte(line, ':'); idx >= 0 {
				val := strings.TrimSpace(line[idx+1:])
				if val != "" {
					sp.Exceptions = append(sp.Exceptions, val)
				}
			}
			continue
		}
		if strings.HasPrefix(line, "ExceptionsList") && strings.Contains(line, "{") {
			inExceptions = true
			continue
		}
		idx := strings.IndexByte(line, ':')
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		switch key {
		case "HTTPEnable":
			sp.HTTPEnable = val == "1"
		case "HTTPProxy":
			sp.HTTPProxy = val
		case "HTTPPort":
			sp.HTTPPort, _ = strconv.Atoi(val)
		case "HTTPSEnable":
			sp.HTTPSEnable = val == "1"
		case "HTTPSProxy":
			sp.HTTPSProxy = val
		case "HTTPSPort":
			sp.HTTPSPort, _ = strconv.Atoi(val)
		case "SOCKSEnable":
			sp.SOCKSEnable = val == "1"
		case "SOCKSProxy":
			sp.SOCKSProxy = val
		case "SOCKSPort":
			sp.SOCKSPort, _ = strconv.Atoi(val)
		case "ProxyAutoConfigEnable":
			sp.PACEnable = val == "1"
		case "ProxyAutoConfigURLString":
			sp.PACURL = val
		}
	}
	return sp
}

// ReadSystemProxy queries macOS `scutil --proxy` live (non-blocking 2s timeout).
// On Windows/Linux or on failure it returns a zero SystemProxy.
func ReadSystemProxy() SystemProxy {
	if runtime.GOOS != "darwin" {
		return SystemProxy{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "scutil", "--proxy").Output()
	if err != nil {
		return SystemProxy{}
	}
	return ParseScutilProxy(string(out))
}

// Resolve computes the effective proxy env pairs and human-readable description.
func Resolve(cfg Config, sys SystemProxy, inheritedEnv []string) Resolved {
	return resolveForOS(cfg, sys, inheritedEnv, runtime.GOOS)
}

func resolveForOS(cfg Config, sys SystemProxy, inheritedEnv []string, goos string) Resolved {
	mode := cfg.Mode
	if mode == "" {
		mode = ModeSystem
	}

	switch mode {
	case ModeDirect:
		return Resolved{
			SourceDesc: "直连（不使用代理）",
		}

	case ModeManual:
		raw := strings.TrimSpace(cfg.ManualURL)
		if err := ValidateManualURL(raw); err != nil {
			return Resolved{
				SourceDesc: "手动代理配置无效（当前直连）",
			}
		}
		noProxy := strings.TrimSpace(cfg.NoProxy)
		if noProxy == "" {
			noProxy = DefaultNoProxy
		}
		u, _ := url.Parse(raw)
		scheme := strings.ToLower(u.Scheme)
		res := Resolved{
			HTTPProxy:  raw,
			HTTPSProxy: raw,
			NoProxy:    noProxy,
			SourceDesc: "手动 " + Redact(raw),
		}
		if scheme == "socks5" || scheme == "socks5h" {
			res.AllProxy = raw
		}
		res.EnvPairs = buildEnvPairs(res)
		return res

	default: // ModeSystem
		var pacWarn string
		if goos == "darwin" {
			if sys.PACEnable {
				pacWarn = "系统使用 PAC 自动代理，无法自动转换，请改用手动模式"
			} else {
				var httpURL, httpsURL, socksURL string
				if sys.HTTPEnable && sys.HTTPProxy != "" && sys.HTTPPort > 0 {
					httpURL = formatHostPort("http", sys.HTTPProxy, sys.HTTPPort)
				}
				if sys.HTTPSEnable && sys.HTTPSProxy != "" && sys.HTTPSPort > 0 {
					httpsURL = formatHostPort("http", sys.HTTPSProxy, sys.HTTPSPort)
				}
				if sys.SOCKSEnable && sys.SOCKSProxy != "" && sys.SOCKSPort > 0 {
					socksURL = formatHostPort("socks5h", sys.SOCKSProxy, sys.SOCKSPort)
				}
				if httpURL != "" || httpsURL != "" || socksURL != "" {
					res := Resolved{
						HTTPProxy:  httpURL,
						HTTPSProxy: httpsURL,
						AllProxy:   socksURL,
					}
					// If only one of HTTP/HTTPS is enabled, mirror it to the other so downloads don't silently go direct.
					if res.HTTPProxy == "" {
						if res.HTTPSProxy != "" {
							res.HTTPProxy = res.HTTPSProxy
						} else if socksURL != "" {
							res.HTTPProxy = socksURL
						}
					}
					if res.HTTPSProxy == "" {
						if res.HTTPProxy != "" {
							res.HTTPSProxy = res.HTTPProxy
						} else if socksURL != "" {
							res.HTTPSProxy = socksURL
						}
					}
					res.NoProxy = mergeNoProxy(sys.Exceptions, DefaultNoProxy)
					res.EnvPairs = buildEnvPairs(res)
					res.SourceDesc = describeSystemProxy(httpURL, httpsURL, socksURL)
					return res
				}
			}
		}

		// Fallback to inherited environment proxy variables
		inh := extractInheritedProxy(inheritedEnv)
		if inh.HTTPProxy != "" || inh.HTTPSProxy != "" || inh.AllProxy != "" {
			inh.EnvPairs = buildEnvPairs(inh)
			primary := inh.HTTPSProxy
			if primary == "" {
				primary = inh.HTTPProxy
			}
			if primary == "" {
				primary = inh.AllProxy
			}
			inh.SourceDesc = "环境变量 " + Redact(primary)
			inh.PACWarning = pacWarn
			return inh
		}

		desc := "直连（未检测到系统或环境变量代理）"
		if goos != "darwin" {
			desc = "直连（跟随环境变量；当前平台暂不读取系统代理）"
		}
		return Resolved{
			SourceDesc: desc,
			PACWarning: pacWarn,
		}
	}
}

func mergeNoProxy(exceptions []string, defaults string) string {
	var out []string
	seen := make(map[string]bool)
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}
	for _, ex := range exceptions {
		add(ex)
	}
	for _, d := range strings.Split(defaults, ",") {
		add(d)
	}
	return strings.Join(out, ",")
}

func formatHostPort(scheme, host string, port int) string {
	return fmt.Sprintf("%s://%s", scheme, net.JoinHostPort(host, strconv.Itoa(port)))
}

func describeSystemProxy(httpURL, httpsURL, socksURL string) string {
	switch {
	case httpURL != "" && httpsURL != "" && httpURL != httpsURL:
		return fmt.Sprintf("系统代理 HTTP %s / HTTPS %s", Redact(httpURL), Redact(httpsURL))
	case httpsURL != "":
		return "系统代理 " + Redact(httpsURL)
	case httpURL != "":
		return "系统代理 " + Redact(httpURL)
	default:
		return "系统代理 " + Redact(socksURL)
	}
}

func extractInheritedProxy(env []string) Resolved {
	get := func(keys ...string) string {
		for _, k := range keys {
			for _, kv := range env {
				eq := strings.IndexByte(kv, '=')
				if eq > 0 && kv[:eq] == k {
					if v := strings.TrimSpace(kv[eq+1:]); v != "" {
						return v
					}
				}
			}
		}
		return ""
	}
	return Resolved{
		HTTPProxy:  get("HTTP_PROXY", "http_proxy"),
		HTTPSProxy: get("HTTPS_PROXY", "https_proxy"),
		AllProxy:   get("ALL_PROXY", "all_proxy"),
		NoProxy:    get("NO_PROXY", "no_proxy"),
	}
}

func buildEnvPairs(r Resolved) []string {
	var pairs []string
	if r.HTTPProxy != "" {
		pairs = append(pairs, "HTTP_PROXY="+r.HTTPProxy, "http_proxy="+r.HTTPProxy)
	}
	if r.HTTPSProxy != "" {
		pairs = append(pairs, "HTTPS_PROXY="+r.HTTPSProxy, "https_proxy="+r.HTTPSProxy)
	}
	if r.AllProxy != "" {
		pairs = append(pairs, "ALL_PROXY="+r.AllProxy, "all_proxy="+r.AllProxy)
	}
	if r.NoProxy != "" {
		pairs = append(pairs, "NO_PROXY="+r.NoProxy, "no_proxy="+r.NoProxy)
	}
	return pairs
}

// IsProxyEnvKey reports whether an env key is a proxy variable (case-insensitive).
func IsProxyEnvKey(key string) bool {
	u := strings.ToUpper(key)
	return u == "HTTP_PROXY" || u == "HTTPS_PROXY" || u == "ALL_PROXY" || u == "NO_PROXY"
}

// ApplyToEnv strips existing proxy vars from baseEnv and injects the live resolved proxy vars.
func ApplyToEnv(baseEnv []string, cfg Config) []string {
	var sys SystemProxy
	if cfg.Mode == "" || cfg.Mode == ModeSystem {
		sys = ReadSystemProxy()
	}
	resolved := Resolve(cfg, sys, baseEnv)
	out := make([]string, 0, len(baseEnv)+len(resolved.EnvPairs))
	for _, kv := range baseEnv {
		eq := strings.IndexByte(kv, '=')
		if eq > 0 && IsProxyEnvKey(kv[:eq]) {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, resolved.EnvPairs...)
	return out
}

// TestConnection tests connectivity to https://github.com through the resolved proxy (8s timeout).
// For SOCKS5 proxies, falls back to TCP dial of the proxy host:port and notes port-only check.
func TestConnection(ctx context.Context, resolved Resolved) (time.Duration, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	start := time.Now()
	proxyStr := resolved.HTTPSProxy
	if proxyStr == "" {
		proxyStr = resolved.HTTPProxy
	}
	if proxyStr == "" {
		proxyStr = resolved.AllProxy
	}

	if proxyStr != "" {
		u, err := url.Parse(proxyStr)
		if err != nil {
			return time.Since(start), "", fmt.Errorf("代理地址无效: %w", err)
		}
		scheme := strings.ToLower(u.Scheme)
		if scheme == "socks5" || scheme == "socks5h" {
			dialer := &net.Dialer{Timeout: 8 * time.Second}
			conn, err := dialer.DialContext(ctx, "tcp", u.Host)
			elapsed := time.Since(start)
			if err != nil {
				return elapsed, "", fmt.Errorf("无法连接 SOCKS5 代理 %s: %w", u.Host, err)
			}
			_ = conn.Close()
			return elapsed, "SOCKS5 代理端口连通（仅测试端口连通性）", nil
		}

		tr := &http.Transport{
			Proxy: http.ProxyURL(u),
		}
		defer tr.CloseIdleConnections()
		client := &http.Client{Transport: tr, Timeout: 8 * time.Second}
		req, _ := http.NewRequestWithContext(ctx, http.MethodHead, "https://github.com", nil)
		resp, err := client.Do(req)
		elapsed := time.Since(start)
		if err != nil {
			return elapsed, "", err
		}
		_ = resp.Body.Close()
		return elapsed, fmt.Sprintf("HTTP %d（经 %s）", resp.StatusCode, Redact(proxyStr)), nil
	}

	// Direct connection
	tr := &http.Transport{Proxy: nil}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 8 * time.Second}
	req, _ := http.NewRequestWithContext(ctx, http.MethodHead, "https://github.com", nil)
	resp, err := client.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		return elapsed, "", err
	}
	_ = resp.Body.Close()
	return elapsed, fmt.Sprintf("HTTP %d（直连）", resp.StatusCode), nil
}
