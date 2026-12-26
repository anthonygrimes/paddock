package limatest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/anthonygrimes/paddock/internal/instancename"
)

// limactl stands in for the real one. It has one instance, whose "VM" is a
// folder on the host: commands run there with it as their home.
const limactl = `vm='%s'
case "$1 $2" in
"list --quiet") echo "$(cat "$vm/name")" ;;
"list --json") printf '{"name":"%%s","status":"%%s","dir":"%%s","sshConfigFile":"%%s/ssh.config"}\n' "${3:-$(cat "$vm/name")}" "$(cat "$vm/status")" "$vm" "$vm" ;;
"shell --workdir=/")
	[ "$3" = "$(cat "$vm/name")" ] || exit 1
	shift 3
	[ -e "$vm/profile" ] && . "$vm/profile"
	cd / && HOME="$vm/home" GIT_CONFIG_GLOBAL="$vm/home/.gitconfig" exec "$@" ;;
*) echo "unexpected: limactl $*" >&2; exit 1 ;;
esac
`

// ssh stands in for the real one, as far as forwarding ports goes: it makes and
// deletes control sockets, which here are plain files. An empty one is dead.
const ssh = `vm='%s'
echo "$*" >>"$vm/ssh.log"
[ -e "$vm/ssh-error" ] && { cat "$vm/ssh-error" >&2; exit 255; }
[ "$1 $3" = "-F -S" ] || exit 1
socket=$4
case "$5 $6" in
"-O check") [ -s "$socket" ] || exit 255 ;;
"-O exit") [ -s "$socket" ] && rm "$socket" ;;
"-f -N") [ ! -e "$socket" ] && echo live >"$socket" ;;
*) exit 1 ;;
esac
`

// VM is an instance backed by a folder, in which commands really run.
type VM struct {
	t   *testing.T
	dir string
	// Home is the home directory in the instance.
	Home string
}

// Dir returns the instance's folder on the host.
func (vm VM) Dir() string { return vm.dir }

// Program puts a shell script called name first on PATH, and returns the folder
// that it is in.
func Program(t *testing.T, name, script string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

// Install puts a limactl on PATH that has one running instance, the default
// one, and isolates git from the user's own configuration.
func Install(t *testing.T) VM {
	t.Helper()
	vm := VM{t: t, dir: t.TempDir()}
	vm.Home = filepath.Join(vm.dir, "home")
	if err := os.Mkdir(vm.Home, 0o755); err != nil {
		t.Fatal(err)
	}
	Program(t, "limactl", fmt.Sprintf(limactl, vm.dir))
	vm.write("name", instancename.Default)
	vm.write("home/.gitconfig", "[user]\nname = vm\nemail = vm@localhost\n")
	vm.write("hostgitconfig", "[user]\nname = host\nemail = host@localhost\n[init]\ndefaultBranch = main\n")
	vm.SetStatus("Running")

	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(vm.dir, "hostgitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return vm
}

// InstallSSH puts an ssh on PATH that pretends to forward ports.
func (vm VM) InstallSSH() {
	vm.t.Helper()
	Program(vm.t, "ssh", fmt.Sprintf(ssh, vm.dir))
}

// SetName renames the instance's VM.
func (vm VM) SetName(name string) { vm.write("name", name) }

// FailSSH makes ssh fail and print message.
func (vm VM) FailSSH(message string) { vm.write("ssh-error", message) }

// SetStatus sets the instance's status.
func (vm VM) SetStatus(status string) { vm.write("status", status) }

// SetProfile makes the instance run script before every command.
func (vm VM) SetProfile(script string) { vm.write("profile", script) }

// Before makes the instance run script before the guest script called name. The
// script sees the command to run as "$@", with the guest script in $3.
func (vm VM) Before(name, script string) {
	vm.SetProfile(`case "$3" in "# ` + name + ` "*) ` + script + ` ;; esac`)
}

// Project returns the folder of the project called name.
func (vm VM) Project(name string) string { return filepath.Join(vm.Home, "projects", name) }

func (vm VM) write(name, content string) {
	vm.t.Helper()
	if err := os.WriteFile(filepath.Join(vm.dir, name), []byte(content), 0o644); err != nil {
		vm.t.Fatal(err)
	}
}
