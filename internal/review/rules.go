package review

import (
	"path"
	"strings"
)

// Level says how little it takes for a file to do harm. A lower one is more
// serious, apart from None.
type Level int

// The levels, from the most serious to the least, except that None comes first:
// it is the zero value, for files with nothing to point out.
const (
	None     Level = iota
	ByItself       // git, a shell, an editor or an agent may act on it unasked
	WhenUsed       // it runs once you install, build, test, open or push something
	NotShown       // its contents cannot be reviewed
)

// String returns the level's name in JSON output, which is part of paddock's API.
func (l Level) String() string {
	return [...]string{"none", "by_itself", "when_used", "not_shown"}[l]
}

// Title describes the level to people.
func (l Level) Title() string {
	return [...]string{
		"Other files",
		"Can run or take effect by themselves",
		"Run or take effect when you install, build, test, open or push",
		"Contents cannot be shown",
	}[l]
}

// rule flags files by name. Its patterns are those of path.Match, in lower case:
// names are folded first, as macOS's file systems usually do.
type rule struct {
	level  Level
	reason string
	names  string // patterns for the file's name
	parts  string // patterns for the name of the file or of any folder it is in
	paths  string // the ends of paths, of more than one part, or folders in them
}

const reasonHooks = "git hooks"

// rules is a guide to what deserves a closer look. It cannot be complete: a file
// that it does not flag may do harm too.
var rules = []rule{
	{ByItself, reasonHooks, ".pre-commit-config.y*ml .pre-commit-hooks.y*ml lefthook.y*ml .lefthook.y*ml lefthook.toml .lefthook.toml lefthook.json .lefthook.json lefthook-local.* .lefthook-local.* .huskyrc* .lintstagedrc*", ".husky .githooks .lefthook", ""},
	{ByItself, "git settings: filters, submodules and where files come from", ".gitmodules .gitattributes .lfsconfig .gitconfig", "", ""},
	{ByItself, "loaded when you enter the folder", ".envrc .envrc.* mise.toml .mise.toml mise.*.toml .mise.*.toml .tool-versions .nvmrc .node-version .python-version .ruby-version .java-version .sdkmanrc devbox.json .autoenv .autoenv.zsh", ".mise .direnv", ".config/mise mise/config.toml"},
	{ByItself, "environment variables that tools load", ".env .env.*", "", ""},
	{ByItself, "editor or IDE settings", ".nvim.lua .nvimrc .exrc .vimrc .dir-locals.el *.code-workspace *.sublime-project", ".vscode .idea .devcontainer .devcontainer.json .zed .fleet .vim .run *.xcodeproj *.xcworkspace", ""},
	{ByItself, "instructions or settings for AI agents", "claude.md claude.local.md agents.md agents.override.md gemini.md skill.md .mcp.json mcp.json .cursorrules .windsurfrules .clinerules opencode.json opencode.jsonc .aider*", ".claude .cursor .codex .gemini .windsurf .opencode .clinerules .roo .continue .agents", ".github/copilot-instructions.md .github/instructions .github/prompts .github/agents .github/skills"},

	{WhenUsed, "JavaScript packages: scripts and dependencies", "package.json package-lock.json npm-shrinkwrap.json pnpm-lock.yaml pnpm-workspace.yaml .pnpmfile.cjs .pnpmfile.mjs yarn.lock bun.lock bun.lockb bunfig.toml .npmrc .yarnrc .yarnrc.yml .pnp.* deno.json* deno.lock", "node_modules .yarn", ""},
	{WhenUsed, "Python packages: scripts and dependencies", "pyproject.toml setup.py setup.cfg requirements*.txt constraints*.txt pipfile pipfile.lock poetry.lock uv.lock uv.toml pdm.lock pip.conf .pypirc", "", ""},
	{WhenUsed, "code that Python loads by itself", "conftest.py sitecustomize.py usercustomize.py *.pth manage.py", "", ""},
	{WhenUsed, "packages: scripts, dependencies and where they come from", "gemfile gemfile.lock *.gemspec cargo.toml cargo.lock build.rs rust-toolchain* go.mod go.sum go.work go.work.sum composer.json composer.lock mix.exs mix.lock podfile podfile.lock brewfile package.swift package.resolved flake.nix flake.lock default.nix shell.nix *.csproj *.fsproj *.vbproj *.sln *.props *.targets nuget.config", "vendor .cargo .bundle", ""},
	{WhenUsed, "Gradle or Maven build", "*.gradle *.gradle.kts gradle.properties gradlew gradlew.bat pom.xml mvnw mvnw.cmd", "buildsrc .mvn", "gradle/wrapper gradle/libs.versions.toml"},
	{WhenUsed, "build or task definitions", "makefile gnumakefile makefile.* *.mk justfile .justfile *.just taskfile.y*ml taskfile.dist.y*ml rakefile *.rake guardfile procfile procfile.* vagrantfile cmakelists.txt cmakepresets.json *.cmake build build.bazel workspace workspace.bazel module.bazel .bazelrc *.bzl sconstruct sconscript meson.build configure configure.ac tox.ini noxfile.py", "", ""},
	{WhenUsed, "settings that linters, bundlers and test runners run or load", "*.config.js *.config.cjs *.config.mjs *.config.ts *.config.cts *.config.mts .pylintrc .eslintrc* .babelrc* .prettierrc* .stylelintrc* .mocharc* .rspec .golangci.*", "", ""},
	{WhenUsed, "shell script", "*.sh *.bash *.zsh *.fish *.ksh *.command", "", ""},
	{WhenUsed, "script, app or installer for macOS or Windows", "*.ps1 *.bat *.cmd *.vbs *.exe *.applescript *.scpt *.dmg *.plist *.mobileconfig", "*.app *.pkg *.workflow", ""},
	{WhenUsed, "container definitions", "dockerfile dockerfile.* *.dockerfile containerfile containerfile.* .dockerignore compose.y*ml compose.*.y*ml docker-compose.y*ml docker-compose.*.y*ml docker-bake.*", "", ""},
	{WhenUsed, "CI, which may run with your repository's secrets", ".gitlab-ci.yml jenkinsfile jenkinsfile.* .travis.yml azure-pipelines.y*ml bitbucket-pipelines.yml .drone.yml .woodpecker* appveyor.yml .appveyor.yml action.y*ml", ".github .gitlab .gitlab-ci .circleci .buildkite .teamcity .woodpecker", ""},
	{WhenUsed, "deployment or infrastructure", "*.tf *.tfvars *.tf.json .terraform.lock.hcl terragrunt.hcl pulumi.y*ml pulumi.*.y*ml chart.yaml helmfile.y*ml kustomization.y*ml ansible.cfg serverless.y*ml fly.toml vercel.json netlify.toml wrangler.*", "k8s", ""},
	{WhenUsed, "releases, or who must approve changes", "codeowners renovate.json* .renovaterc* .releaserc* .goreleaser.y*ml", "", ""},
	{WhenUsed, "credentials", "*.pem *.key *.p12 *.pfx id_rsa* id_ed25519* id_ecdsa* .netrc .git-credentials .htpasswd", ".aws .kube .ssh .gnupg", ""},
}

// matcher finds the rules that match a word. Most patterns are plain names, which
// it looks up instead of trying each.
type matcher struct {
	plain map[string][]int
	globs []glob
}

type glob struct {
	pattern string
	rule    int
}

func newMatcher(patterns func(rule) string) matcher {
	m := matcher{plain: map[string][]int{}}
	for i, r := range rules {
		for _, p := range strings.Fields(patterns(r)) {
			if strings.ContainsAny(p, `*?[\`) {
				m.globs = append(m.globs, glob{p, i})
			} else {
				m.plain[p] = append(m.plain[p], i)
			}
		}
	}
	return m
}

func (m matcher) match(word string, found func(rule int)) {
	for _, i := range m.plain[word] {
		found(i)
	}
	for _, g := range m.globs {
		// Match only fails for malformed patterns, which a test checks for.
		if ok, _ := path.Match(g.pattern, word); ok {
			found(g.rule)
		}
	}
}

var (
	nameMatcher = newMatcher(func(r rule) string { return r.names })
	partMatcher = newMatcher(func(r rule) string { return r.parts })
)

// matchRules returns the rules that flag a file for its name, in order.
func matchRules(file string) []rule {
	file = fold(file)
	matched := make([]bool, len(rules))
	found := func(i int) { matched[i] = true }
	nameMatcher.match(path.Base(file), found)
	for part := range strings.SplitSeq(file, "/") {
		partMatcher.match(part, found)
	}
	for i, r := range rules {
		for _, p := range strings.Fields(r.paths) {
			if strings.Contains("/"+file+"/", "/"+p+"/") {
				matched[i] = true
			}
		}
	}
	var out []rule
	for i, ok := range matched {
		if ok {
			out = append(out, rules[i])
		}
	}
	return out
}
