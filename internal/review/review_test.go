package review

import (
	"errors"
	"path"
	"regexp"
	"strings"
	"testing"
)

const h1, h2 = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"

func TestParse(t *testing.T) {
	in := ":100644 100755 " + h1 + " " + h2 + " M\x00a\tb\n\x00" +
		":100644 100644 " + h1 + " " + h2 + " R090\x00:old\x00new\x00" +
		":000000 100644 " + h1 + " " + h2 + " A\x00bin\x00" +
		"3\t1\ta\tb\n\x00" + "1\t0\t\x00:old\x00new\x00" + "-\t-\tbin\x00"
	got, err := parse(strings.NewReader(in))
	if err != nil || len(got) != 3 {
		t.Fatalf("parse = %+v, %v, want 3 changes", got, err)
	}
	if c := got[0]; c.Path != "a\tb\n" || c.Added != 3 || c.Deleted != 1 || c.NewMode != modeExecutable {
		t.Errorf("first change = %+v", c)
	}
	if c := got[1]; c.OldPath != ":old" || c.Path != "new" || c.Status != "R" || c.Added != 1 {
		t.Errorf("rename = %+v", c)
	}
	if c := got[2]; !c.Binary || c.Path != "bin" {
		t.Errorf("binary = %+v", c)
	}

	// Every way of cutting it short must be noticed, but for having no changes.
	for i := 1; i < len(in); i++ {
		if _, err := parse(strings.NewReader(in[:i])); !errors.Is(err, errDiff) {
			t.Errorf("parse of the first %d bytes = %v, want errDiff", i, err)
		}
	}
	if got, err := parse(strings.NewReader("")); len(got) != 0 || err != nil {
		t.Errorf("parse of nothing = %v, %v", got, err)
	}
}

func TestRules(t *testing.T) {
	for _, r := range rules {
		for _, p := range strings.Fields(r.names + " " + r.parts + " " + r.paths) {
			if _, err := path.Match(p, ""); err != nil {
				t.Errorf("%s: pattern %q: %v", r.reason, p, err)
			}
			if p != strings.ToLower(p) {
				t.Errorf("%s: pattern %q is not in lower case, so it matches nothing", r.reason, p)
			}
		}
	}

	// All that the first version of paddock flagged by name, then the rest.
	byItself := `.envrc mise.toml .mise.toml .tool-versions .nvmrc .python-version .mise/x
		.vscode/x .idea/x .claude/x .cursor/x .husky/x .githooks/x .devcontainer/x CLAUDE.md AGENTS.md
		.pre-commit-config.yaml lefthook.yml .gitmodules .lfsconfig .gitattributes

		.lefthook.yaml lefthook-local.yml .mcp.json .cursorrules .codex/x .gemini/x .windsurf/x .zed/x
		opencode.json .opencode/x .envrc.local .env .env.local devbox.json .direnv/x mise.dev.toml
		.config/mise/config.toml .autoenv .vim/x .nvim.lua .exrc .vimrc .dir-locals.el .fleet/x
		a.code-workspace a.sublime-project A.xcodeproj/project.pbxproj A.xcworkspace/x .run/x
		CLAUDE.local.md GEMINI.md .github/copilot-instructions.md .clinerules .clinerules/x .roo/x
		.continue/x .aider.conf.yml .agents/x SKILL.md`
	whenUsed := `package.json package-lock.json npm-shrinkwrap.json pnpm-lock.yaml yarn.lock bun.lock
		bun.lockb .npmrc .yarnrc .yarnrc.yml pyproject.toml setup.py setup.cfg requirements.txt Pipfile
		Pipfile.lock poetry.lock uv.lock pdm.lock conftest.py Gemfile Gemfile.lock Rakefile Cargo.toml
		Cargo.lock build.rs go.mod go.sum build.gradle build.gradle.kts pom.xml Makefile GNUmakefile
		Justfile justfile Taskfile.yml Taskfile.yaml a.sh a.bash a.zsh .github/x .gitlab-ci/x .circleci/x
		.gitlab-ci.yml Jenkinsfile .travis.yml azure-pipelines.yml bitbucket-pipelines.yml Dockerfile
		Containerfile compose.yml compose.yaml docker-compose.yml docker-compose.yaml Dockerfile.dev
		dev.Dockerfile

		gradlew mvnw gradle/wrapper/gradle-wrapper.jar .mvn/x settings.gradle settings.gradle.kts .yarn/x
		.pnpmfile.cjs .cargo/config.toml vite.config.js a.config.cjs a.config.mjs a.config.ts
		CMakeLists.txt tox.ini noxfile.py a.gemspec Package.swift flake.nix a.fish a.command
		requirements-dev.txt constraints.txt compose.prod.yml docker-compose.prod.yaml Jenkinsfile.prod
		Makefile.inc a.mk a.just a.gradle go.work vendor/a/b.go node_modules/a/b.js .pnp.cjs
		pnpm-workspace.yaml bunfig.toml deno.json deno.jsonc .bundle/config composer.json composer.lock
		mix.exs Podfile Brewfile pip.conf .pypirc gradle.properties init.gradle buildSrc/x
		rust-toolchain.toml a.csproj Directory.Build.props a.targets nuget.config sitecustomize.py
		usercustomize.py a.pth manage.py .pylintrc .eslintrc.json .babelrc .mocharc.yml .rspec Guardfile
		Procfile Vagrantfile BUILD BUILD.bazel WORKSPACE MODULE.bazel .bazelrc a.bzl SConstruct
		meson.build configure a.cmake a.ps1 a.bat a.cmd a.applescript a.scpt A.app/Contents/x a.pkg a.dmg
		A.workflow/x a.plist a.mobileconfig a.tf a.tfvars .terraform.lock.hcl Pulumi.yaml Chart.yaml
		k8s/x ansible.cfg serverless.yml .buildkite/x .drone.yml .woodpecker.yml .teamcity/x action.yml
		CODEOWNERS renovate.json .releaserc .goreleaser.yaml a.pem a.key id_rsa id_ed25519.pub .netrc
		.aws/x .kube/x .ssh/x .gnupg/x`
	check := func(file string, want Level) {
		t.Helper()
		f := File{Change: Change{Path: file, OldMode: "100644", NewMode: "100644"}}
		f.checkNames("")
		if f.Level != want {
			t.Errorf("level of %q = %v (%q), want %v", file, f.Level, f.Reasons, want)
		}
	}
	for want, list := range map[Level]string{
		ByItself: byItself, WhenUsed: whenUsed,
		None: "main.go README.md src/build/x src/environment.ts docs/configure.md husky/x app/keys.go monkey.go",
	} {
		for _, file := range strings.Fields(list) {
			for _, f := range []string{file, "deep/er/" + file, strings.ToUpper(file)} {
				check(f, want)
			}
		}
	}
	check("a\u200b.go", ByItself)
	// macOS takes U+017F for "s" and U+212A for "k".
	check(".v\u017fcode/tasks.json", ByItself)
	check(".hu\u017f\u212ay/pre-commit", ByItself)
	check("pac\u212aage.j\u017fon", WhenUsed)
}

func TestCheckNames(t *testing.T) {
	f := File{Change: Change{OldPath: ".husky/pre-commit", Path: "notes.txt", NewMode: "100644"}}
	f.checkNames("")
	if f.Level != ByItself || !f.Hook {
		t.Errorf("a file renamed from .husky = %+v, want it flagged as a hook", f)
	}
	f = File{Change: Change{Path: "Tools/Hooks/post-merge", OldMode: "100644", NewMode: modeNone}}
	f.checkNames("tools/hooks")
	if f.Level != ByItself || !f.Hook {
		t.Errorf("a file deleted from the user's hooks = %+v, want it flagged as a hook", f)
	}
}

func TestDescribeTarget(t *testing.T) {
	for _, tc := range []struct {
		file, target string
		outside      bool
	}{
		{"a/link", "../b", false},
		{"a/link", "../../b", true},
		{"link", "..", true},
		{"link", "/etc/passwd", true},
		{"link", "..b", false},
		{"a/link", "b/../../c", false},
	} {
		if got := describeTarget(tc.file, tc.target); strings.Contains(got, "outside") != tc.outside {
			t.Errorf("describeTarget(%q, %q) = %q, want outside: %t", tc.file, tc.target, got, tc.outside)
		}
	}
}

func TestColorWriter(t *testing.T) {
	long := strings.Repeat("x", 200)
	patch := "diff --git a/a b/a\n--- a/a\n+++ b/a\n" +
		"@@ -1,3 +1,3 @@ func\n one\n--- a/fake\n-" + long + "\n+@@ -1 +1 @@\n+two\n\\ No newline at end of file\n" +
		"diff --git a/b b/b " + long + "\n@@ -0,0 +1 @@\n+new\n"
	b := func(s string) string { return bold + s + reset + "\n" }
	want := b("diff --git a/a b/a") + b("--- a/a") + b("+++ b/a") +
		cyan + "@@ -1,3 +1,3 @@ func" + reset + "\n one\n" + red + "--- a/fake" + reset + "\n" + red + "-" + long + reset + "\n" +
		green + "+@@ -1 +1 @@" + reset + "\n" + green + "+two" + reset + "\n\\ No newline at end of file\n" +
		b("diff --git a/b b/b "+long) + cyan + "@@ -0,0 +1 @@" + reset + "\n" + green + "+new" + reset + "\n"
	for size := 1; size <= len(patch); size++ {
		var out strings.Builder
		w := NewColorWriter(&out)
		for rest := patch; rest != ""; {
			n := min(size, len(rest))
			if _, err := w.Write([]byte(rest[:n])); err != nil {
				t.Fatal(err)
			}
			rest = rest[n:]
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Fatalf("coloring %d bytes at a time gave\n%q\nwant\n%q", size, out.String(), want)
		}
	}
	if plain := regexp.MustCompile("\x1b\\[\\d*m").ReplaceAllString(want, ""); plain != patch {
		t.Errorf("without colors it is %q, want the patch", plain)
	}
}
