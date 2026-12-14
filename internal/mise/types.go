package mise

// Source describes the config file that requested a tool version.
type Source struct {
	Type string `json:"type"`
	Path string `json:"path"`
}

// ToolVersion represents a single installed or requested version of a tool.
type ToolVersion struct {
	Tool             string  `json:"-"`
	Version          string  `json:"version"`
	RequestedVersion string  `json:"requested_version"`
	InstallPath      string  `json:"install_path"`
	Source           *Source `json:"source"`
	Installed        bool    `json:"installed"`
	Active           bool    `json:"active"`
}

// ToolGroup aggregates all versions of a single tool along with outdated status.
type ToolGroup struct {
	Name          string
	Versions      []ToolVersion
	ActiveVersion string
	ActiveSource  string
	HasActive     bool
	HasMissing    bool
	Outdated      *OutdatedInfo
}

// OutdatedInfo represents an available update reported by `mise outdated --json`.
type OutdatedInfo struct {
	Name      string  `json:"name"`
	Requested string  `json:"requested"`
	Current   string  `json:"current"`
	Latest    string  `json:"latest"`
	Source    *Source `json:"source"`
}

// ConfigFile represents a loaded mise configuration file.
type ConfigFile struct {
	Path    string   `json:"path"`
	Tools   []string `json:"tools"`
	IsGlobal bool    `json:"-"`
}

// EnvVar represents an environment variable evaluated by `mise env`.
type EnvVar struct {
	Key    string
	Value  string
	Source string
	Tool   string
}

// RegistryTool represents an entry from `mise registry`.
type RegistryTool struct {
	Short   string
	Backend string
}

// UseScope controls whether `mise use` writes to project local or global config.
type UseScope string

const (
	ScopeInstallOnly UseScope = "install"
	ScopeLocal       UseScope = "local"
	ScopeGlobal      UseScope = "global"
)
