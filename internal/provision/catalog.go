package provision

import "slices"

// Category groups the tools that are offered together.
type Category string

// The categories, in the order they are offered.
const (
	Languages  Category = "Languages"
	BuildTools Category = "Build tools"
	Agents     Category = "AI tooling"
	Services   Category = "Containers and browsers"
)

// Categories are all categories, in the order they are offered.
var Categories = []Category{Languages, BuildTools, Agents, Services}

// Java is the ID of the tool that the build tools need.
const Java = "java"

// Tool is something that can be installed in an instance. To add one that mise can
// install, add it to catalog. Any other also needs its own block in the template.
type Tool struct {
	ID       string // what presets call it, so never change it
	Label    string
	Category Category
	Default  bool   // whether it is selected unless the user says otherwise
	Requires string // the ID of a tool it does not work without, or ""

	// Mise and Version are the tool's name in mise's registry and the version to
	// ask for. Mise is "" if the template installs the tool itself.
	Mise, Version string
	// Apt are the Debian packages that a tool from mise needs.
	Apt []string
}

// catalog holds every tool, in the order they are offered and installed.
//
// "latest" and "lts" stand for the newest version when the instance first boots.
// Which Java is "lts" is part of mise, so that moves with mise's own version.
var catalog = []Tool{
	{ID: "node", Label: "Node.js", Category: Languages, Default: true, Mise: "node", Version: "lts"},
	{ID: "python", Label: "Python", Category: Languages, Default: true, Mise: "python", Version: "latest"},
	{ID: "go", Label: "Go", Category: Languages, Default: true, Mise: "go", Version: "latest"},
	// Java needs fontconfig and a font to render text.
	{ID: Java, Label: "Java", Category: Languages, Default: true, Mise: "java", Version: "lts", Apt: []string{"fontconfig", "fonts-dejavu-core"}},

	{ID: "maven", Label: "Maven", Category: BuildTools, Default: true, Requires: Java, Mise: "maven", Version: "3.10.3"},
	{ID: "gradle", Label: "Gradle", Category: BuildTools, Default: true, Requires: Java, Mise: "gradle", Version: "9.9.4"},

	{ID: "claude-code", Label: "Claude Code", Category: Agents, Default: true, Mise: "claude", Version: "latest"},
	{ID: "opencode", Label: "OpenCode", Category: Agents, Default: true, Mise: "opencode", Version: "latest"},
	{ID: "codex", Label: "Codex", Category: Agents, Mise: "codex", Version: "latest"},
	{ID: "pi", Label: "Pi", Category: Agents, Mise: "pi", Version: "latest"},
	{ID: "antigravity", Label: "Antigravity CLI", Category: Agents, Mise: "antigravity-cli", Version: "latest"},

	{ID: "docker", Label: "Docker", Category: Services, Default: true},
	{ID: "chromium", Label: "Chromium", Category: Services, Default: true},
}

// Tools returns the tools in category, in the order they are offered.
func Tools(category Category) []Tool {
	var tools []Tool
	for _, t := range catalog {
		if t.Category == category {
			tools = append(tools, t)
		}
	}
	return tools
}

func find(id string) (Tool, bool) {
	i := slices.IndexFunc(catalog, func(t Tool) bool { return t.ID == id })
	if i < 0 {
		return Tool{}, false
	}
	return catalog[i], true
}
