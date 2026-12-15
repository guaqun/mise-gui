package app

import "github.com/egoist/mygo/ui"

// Shared 24-unit line icons inherit the control's foreground in either theme.
func lineIcon(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" d="` + path + `"/></svg>`))
}

var (
	iconFolder   = lineIcon("M3 19V5Q3 4 4 4H9L12 7H20Q21 7 21 8V19Q21 20 20 20H4Q3 20 3 19ZM3 10H21")
	iconSwitch   = lineIcon("M8 9L12 5L16 9M8 15L12 19L16 15")
	iconTools    = lineIcon("M12 2L21 7V17L12 22L3 17V7ZM3 7L12 12L21 7M12 12V22M7.5 4.5L16.5 9.5")
	iconConfig   = lineIcon("M14 2H6Q4 2 4 4V20Q4 22 6 22H18Q20 22 20 20V8L14 2V8H20M8 12H16M8 16H13")
	iconEnv      = lineIcon("M6 4H4Q2 4 2 6V10L1 12L2 14V18Q2 20 4 20H6M18 4H20Q22 4 22 6V10L23 12L22 14V18Q22 20 20 20H18M8 10H16M8 14H16")
	iconHealth   = lineIcon("M2 12H7L10 4L14 20L17 12H22")
	iconPython   = lineIcon("M9 3H15M10 3V10L4 19Q3 21 6 21H18Q21 21 20 19L14 10V3M7 15H17")
	iconSettings = lineIcon("M3 6H7M11 6H21M3 18H7M11 18H21M3 12H13M17 12H21M7 6A2 2 0 1 0 11 6A2 2 0 1 0 7 6M13 12A2 2 0 1 0 17 12A2 2 0 1 0 13 12M7 18A2 2 0 1 0 11 18A2 2 0 1 0 7 18")
	iconRefresh  = lineIcon("M21 4V10H15M3 20V14H9M21 10A9 9 0 0 0 4 8M3 14A9 9 0 0 0 20 16")
	iconLogs     = lineIcon("M4 4H20Q22 4 22 6V18Q22 20 20 20H4Q2 20 2 18V6Q2 4 4 4ZM6 9L9 12L6 15M13 15H18")
	iconNext     = lineIcon("M9 6L15 12L9 18")
	iconDown     = lineIcon("M6 9L12 15L18 9")
	iconPlus     = lineIcon("M5 12H19M12 5V19")
)
