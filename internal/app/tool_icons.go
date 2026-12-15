package app

import (
	"embed"
	"strings"
	"sync"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed toolicons/*.png
var toolIconsFS embed.FS

var toolIconAliases = map[string]string{
	"nodejs":     "node",
	"golang":     "go",
	"cargo":      "rust",
	"kubernetes": "kubectl",
	"denojs":     "deno",
	"tauri-apps": "tauri",
}

var (
	toolBitmapMu    sync.Mutex
	toolBitmapCache = make(map[string]*ui.Bitmap)
	toolIconTileBg  = s.LightDark(s.Hex("#f3f4f6"), s.Hex("#26262a"))
)

// stripBackendAndVersion removes a leading backend prefix (e.g. "npm:", "github:", "go:")
// and any trailing "@version" while preserving a leading npm "@scope/..." prefix.
func stripBackendAndVersion(name string) (backend, rest string) {
	n := strings.TrimSpace(name)
	if colon := strings.IndexByte(n, ':'); colon > 0 {
		backend = strings.ToLower(n[:colon])
		n = n[colon+1:]
	}
	// Strip trailing "@version" only when "@" is after index 0 (never stripping "@scope").
	if lastAt := strings.LastIndexByte(n, '@'); lastAt > 0 {
		n = n[:lastAt]
	}
	return backend, n
}

// normalizeToolIconKey extracts the canonical lowercase icon lookup key from a mise tool spec.
// Examples:
//   - "npm:@gltf-transform/cli" -> "gltf-transform"
//   - "npm:@tauri-apps/cli"     -> "tauri"
//   - "npm:pm2"                 -> "pm2"
//   - "github:cli/cli"          -> "cli"
//   - "go:golang.org/x/tools/gopls" -> "gopls"
//   - "typescript@5"            -> "typescript"
func normalizeToolIconKey(name string) string {
	_, rest := stripBackendAndVersion(name)
	low := strings.ToLower(rest)
	var key string
	switch {
	case strings.HasPrefix(low, "@"):
		// Scoped npm package: @scope/pkg -> scope (without @)
		afterAt := low[1:]
		if slash := strings.IndexByte(afterAt, '/'); slash >= 0 {
			key = afterAt[:slash]
		} else {
			key = afterAt
		}
	case strings.Contains(low, "/"):
		key = low[strings.LastIndexByte(low, '/')+1:]
	default:
		key = low
	}
	if alias, ok := toolIconAliases[key]; ok {
		return alias
	}
	return key
}

// toolDisplayName returns a concise display name without backend prefix for grouped tool rows.
// Full spec (e.g. "npm:@tauri-apps/cli") should be shown in tooltips and used for CLI actions.
func toolDisplayName(fullName string) string {
	backend, rest := stripBackendAndVersion(fullName)
	if backend == "" {
		return rest
	}
	if strings.HasPrefix(rest, "@") {
		afterAt := rest[1:]
		if slash := strings.IndexByte(afterAt, '/'); slash >= 0 {
			scope := afterAt[:slash]
			pkg := afterAt[slash+1:]
			lowScope := strings.ToLower(scope)
			if alias, ok := toolIconAliases[lowScope]; ok {
				scope = alias
			}
			if pkg == "" || strings.EqualFold(pkg, "cli") {
				return scope
			}
			return scope + "/" + pkg
		}
		return afterAt
	}
	if strings.Contains(rest, "/") {
		return rest[strings.LastIndexByte(rest, '/')+1:]
	}
	return rest
}

// toolMonogram returns 2 uppercase alphanumeric characters from the tool's display name for fallback badges.
func toolMonogram(fullName string) string {
	disp := toolDisplayName(fullName)
	var chars []rune
	for _, r := range disp {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			chars = append(chars, unicode.ToUpper(r))
			if len(chars) == 2 {
				break
			}
		}
	}
	if len(chars) == 0 {
		return "TL"
	}
	return string(chars)
}

// loadToolBitmap decodes and caches the embedded 64x64 PNG for tool name (returns nil if unavailable).
func loadToolBitmap(name string) *ui.Bitmap {
	key := normalizeToolIconKey(name)
	if key == "" {
		return nil
	}
	toolBitmapMu.Lock()
	if bmp, ok := toolBitmapCache[key]; ok {
		toolBitmapMu.Unlock()
		return bmp
	}
	toolBitmapMu.Unlock()

	data, err := toolIconsFS.ReadFile("toolicons/" + key + ".png")
	if err != nil {
		toolBitmapMu.Lock()
		toolBitmapCache[key] = nil
		toolBitmapMu.Unlock()
		return nil
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		toolBitmapMu.Lock()
		toolBitmapCache[key] = nil
		toolBitmapMu.Unlock()
		return nil
	}
	toolBitmapMu.Lock()
	toolBitmapCache[key] = bmp
	toolBitmapMu.Unlock()
	return bmp
}

// toolBadge renders a 32x32 neutral rounded tile with the 22x22 embedded official tool icon,
// falling back to a clean 2-letter monogram derived from the display name.
func toolBadge(name string) {
	if bmp := loadToolBitmap(name); bmp != nil {
		ui.Box().Style(
			s.Width(32),
			s.Height(32),
			s.Radius(8),
			s.Background(toolIconTileBg),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Image(bmp).Fit(ui.Contain).Style(s.Width(22), s.Height(22))
		})
		return
	}

	ui.Box().Style(
		s.Width(32),
		s.Height(32),
		s.Radius(8),
		s.Background(toolIconTileBg),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Text(toolMonogram(name)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
	})
}
