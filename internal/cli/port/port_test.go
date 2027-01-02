package port

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/anthonygrimes/paddock/internal/cli/clitest"
	"github.com/anthonygrimes/paddock/internal/clierr"
	"github.com/anthonygrimes/paddock/internal/lima"
	"github.com/anthonygrimes/paddock/internal/lima/limatest"
)

// These tests run the commands with stand-ins for limactl and ssh.

func setup(t *testing.T) limatest.VM {
	t.Helper()
	vm := limatest.Install(t)
	vm.InstallSSH()
	return vm
}

// freePort returns a port of the host that nothing uses.
func freePort(t *testing.T) string {
	t.Helper()
	l := listen(t, lima.HostIP+":0")
	defer func() { _ = l.Close() }()
	return portOf(l)
}

func listen(t *testing.T, addr string) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func portOf(l net.Listener) string { return strconv.Itoa(l.Addr().(*net.TCPAddr).Port) }

func wantOutput(t *testing.T, wantStdout, wantStderr string, args ...string) {
	t.Helper()
	stdout, stderr, err := clitest.Run(t.Context(), New(), "", args...)
	if err != nil || stdout != wantStdout || stderr != wantStderr {
		t.Errorf("port %q = %v and printed %q, and %q to stderr, want nil, %q and %q", args, err, stdout, stderr, wantStdout, wantStderr)
	}
}

func wantError(t *testing.T, code int, msg, run string, args ...string) {
	t.Helper()
	stdout, _, err := clitest.Run(t.Context(), New(), "", args...)
	var e *clierr.Error
	if !errors.As(err, &e) {
		t.Fatalf("port %q = %v, want a *clierr.Error", args, err)
	}
	if e.Code != code || !strings.Contains(e.Error(), msg) || e.Run != run || stdout != "" {
		t.Errorf("port %q = %q (exit code %d, run %q) and printed %q, want %q in it (%d, %q) and nothing", args, e, e.Code, e.Run, stdout, msg, code, run)
	}
}

func TestLifecycle(t *testing.T) {
	vm := setup(t)
	host := freePort(t)
	addr := lima.HostIP + ":" + host

	wantOutput(t, "", "", "list")
	wantOutput(t, "Forwarded "+addr+" to port 3000 in instance \"paddock\"\n", "==> Forwarding port 3000 of instance \"paddock\"...\n", "add", "3000", "--host-port", host)
	wantOutput(t, addr+" is already forwarded to port 3000 in instance \"paddock\"\n", "", "add", "3000", "--host-port", host)
	wantOutput(t, "3000   "+addr+"\n", "", "list")
	stdout, _, err := clitest.Run(t.Context(), newListCommand(lima.Client{}, func(any) bool { return true }), "")
	if want := "PORT  HOST ADDRESS\n3000  " + addr + "\n"; err != nil || stdout != want {
		t.Errorf("list at a terminal = %v and printed %q, want nil and %q", err, stdout, want)
	}
	wantError(t, clierr.ExitConflict, "already forwarded from "+addr, "paddock port remove 3000", "add", "3000", "--host-port", "1")
	wantOutput(t, "Stopped forwarding "+addr+" to port 3000 in instance \"paddock\"\n", "", "remove", "3000")
	wantOutput(t, "Port 3000 in instance \"paddock\" is not forwarded\n", "", "remove", "3000")
	wantOutput(t, "", "", "list")

	log, err := os.ReadFile(filepath.Join(vm.Dir(), "ssh.log"))
	if err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.Atoi(host)
	want := fmt.Sprintf("-F %s/ssh.config -S %[1]s/%04x0bb8 -f -N -M -o ControlPersist=no -o ExitOnForwardFailure=yes"+
		" -o ConnectTimeout=10 -o ServerAliveInterval=15 -L 127.0.0.1:%d:localhost:3000 lima-paddock", vm.Dir(), n, n)
	if got, _, _ := strings.Cut(string(log), "\n"); got != want {
		t.Errorf("add ran ssh %s\nwant %s", got, want)
	}
}

func TestLifecycleJSON(t *testing.T) {
	vm := setup(t)
	vm.SetName("paddock-dev")
	port := freePort(t)
	details := `{"instance":"dev","port":` + port + `,"host_ip":"127.0.0.1","host_port":` + port + `}`
	run := func(want string, args ...string) {
		t.Helper()
		wantOutput(t, want+"\n", "", append(args, "--instance", "dev", "--json")...)
	}

	run(`{"ports":[]}`, "list")
	run(`{"outcome":"added","port":`+details+`}`, "add", port) // the same port on the host
	run(`{"outcome":"already_added","port":`+details+`}`, "add", port)
	run(`{"ports":[`+details+`]}`, "list")
	run(`{"outcome":"removed","port":`+details+`}`, "remove", port)
	run(`{"outcome":"not_forwarded","port":{"instance":"dev","port":`+port+`}}`, "remove", port)
}

func TestListSortsAndSkips(t *testing.T) {
	vm := setup(t)
	for name, content := range map[string]string{
		"1f9001bb":  "live", // 8080 to 443
		"00500050":  "live", // 80 to 80
		"1f910bb8":  "",     // dead
		"unrelated": "live",
	} {
		if err := os.WriteFile(filepath.Join(vm.Dir(), name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	wantOutput(t, "80     127.0.0.1:80\n443    127.0.0.1:8080\n", "", "list")
}

func TestListEmptyOnTerminal(t *testing.T) {
	setup(t)
	cmd := newListCommand(lima.Client{}, func(any) bool { return true })
	stdout, stderr, err := clitest.Run(t.Context(), cmd, "")
	want := "No forwarded ports found in instance \"paddock\".\nHint: run \"paddock port add <port>\" to forward one\n"
	if err != nil || stdout != "" || stderr != want {
		t.Errorf("list = %v and printed %q, and %q to stderr, want nil, nothing and %q", err, stdout, stderr, want)
	}
}

func TestAddReplacesDeadSocket(t *testing.T) {
	vm := setup(t)
	port := freePort(t)
	n, _ := strconv.Atoi(port)
	if err := os.WriteFile(filepath.Join(vm.Dir(), fmt.Sprintf("%04x%04x", n, n)), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := clitest.Run(t.Context(), New(), "", "add", port); err != nil {
		t.Errorf("add = %v, want nil", err)
	}
	wantOutput(t, fmt.Sprintf("%-5s  127.0.0.1:%[1]s\n", port), "", "list")
}

func TestAddHostPortInUse(t *testing.T) {
	setup(t)
	for _, addr := range []string{"127.0.0.1:0", ":0"} {
		port := portOf(listen(t, addr))
		wantError(t, clierr.ExitConflict, "port "+port+" on the host is already in use",
			"paddock port add 3000 --host-port <port>", "add", "3000", "--host-port", port)
	}
	wantOutput(t, "", "", "list")
}

func TestStopped(t *testing.T) {
	vm := setup(t)
	vm.SetStatus("Stopped")
	wantError(t, clierr.ExitConflict, "is not running", "paddock instance start", "add", "3000")
	wantOutput(t, "", "", "list")
	wantOutput(t, "Port 3000 in instance \"paddock\" is not forwarded\n", "", "remove", "3000")
}

func TestErrors(t *testing.T) {
	vm := setup(t)
	for _, verb := range []string{"add", "remove"} {
		help := verb + " --help"
		wantError(t, clierr.ExitUsage, "needs a port", "port "+help, verb)
		wantError(t, clierr.ExitUsage, "takes one port", "port "+help, verb, "1", "2")
		wantError(t, clierr.ExitUsage, "invalid port", "port "+help, verb, "http")
		wantError(t, clierr.ExitUsage, "instance name is empty", "port "+help, verb, "1", "--instance", "")
		wantError(t, clierr.ExitNotFound, "no instance named", "paddock instance create dev", verb, "1", "--instance", "dev")
	}
	wantError(t, clierr.ExitUsage, "invalid port", "port add --help", "add", "3000", "--host-port", "")
	wantError(t, clierr.ExitUsage, "takes no arguments", "port list --help", "list", "3000")

	vm.FailSSH("boom")
	wantError(t, clierr.ExitRuntime, "boom", "", "add", freePort(t))
}
