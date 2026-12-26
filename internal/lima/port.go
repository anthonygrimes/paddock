package lima

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// HostIP is the only address of the host that ports are forwarded from, so that
// other machines cannot reach the VM.
const HostIP = "127.0.0.1"

// Port is a port in a VM that is forwarded from the host.
type Port struct {
	Guest int
	Host  int // on HostIP
}

// HostAddr returns the address to connect to on the host.
func (p Port) HostAddr() string { return net.JoinHostPort(HostIP, strconv.Itoa(p.Host)) }

// Each forwarded port has an ssh process of its own in the background, whose
// control socket is in the instance's folder. The socket is the only record of the
// port. ssh ends when the VM stops, so nothing is forwarded again by itself.

// socketName returns the name of the port's control socket. It is as long as that
// of Lima's own, ssh.sock: macOS limits the length of a socket's path, and Lima
// makes sure that its own fits.
func (p Port) socketName() string { return fmt.Sprintf("%04x%04x", p.Host, p.Guest) }

// parseSocketName returns the port whose control socket is called name.
func parseSocketName(name string) (p Port, ok bool) {
	n, err := strconv.ParseUint(name, 16, 32)
	if err != nil {
		return Port{}, false
	}
	p = Port{Guest: int(n & 0xffff), Host: int(n >> 16)}
	return p, p.Guest != 0 && p.Host != 0 && p.socketName() == name
}

// Ports returns the ports of inst that are forwarded, sorted.
func (c Client) Ports(ctx context.Context, inst Instance) ([]Port, error) {
	entries, err := os.ReadDir(inst.Dir)
	if err != nil {
		return nil, err
	}
	var ports []Port
	for _, entry := range entries {
		p, ok := parseSocketName(entry.Name())
		if !ok {
			continue
		}
		err := runSSH(ctx, inst, p, "-O", "check")
		if err == nil {
			ports = append(ports, p)
			continue
		}
		// ssh fails if nothing answers, as after a crash of the host.
		var exit *exec.ExitError
		if ctx.Err() != nil || !errors.As(err, &exit) {
			return nil, err
		}
	}
	slices.SortFunc(ports, func(a, b Port) int {
		return cmp.Or(cmp.Compare(a.Guest, b.Guest), cmp.Compare(a.Host, b.Host))
	})
	return ports, nil
}

// AddPort forwards p, which must not be forwarded yet, until [Client.RemovePort]
// or until inst stops.
func (c Client) AddPort(ctx context.Context, inst Instance, p Port) error {
	// A socket that a crash left behind would keep ssh from making its own.
	if err := os.Remove(p.socket(inst)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	err := runSSH(
		ctx, inst, p,
		"-f", "-N", "-M", // go to the background once the port is open
		"-o", "ControlPersist=no",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ConnectTimeout=10",
		"-o", "ServerAliveInterval=15",
		// In the VM, localhost is both 127.0.0.1 and ::1.
		"-L", fmt.Sprintf("%s:%d:localhost:%d", HostIP, p.Host, p.Guest),
	)
	if ctx.Err() != nil {
		// ssh may have gone to the background just before it was interrupted.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = c.RemovePort(ctx, inst, p)
		return errors.Join(context.Canceled, err)
	}
	return err
}

// RemovePort stops forwarding p, and closes any connections to it.
func (c Client) RemovePort(ctx context.Context, inst Instance, p Port) error {
	if err := runSSH(ctx, inst, p, "-O", "exit"); err != nil {
		return err
	}
	// ssh answers before it ends. It deletes the socket as it does.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for {
		if _, err := os.Lstat(p.socket(inst)); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("ssh did not end: %w", ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (p Port) socket(inst Instance) string { return filepath.Join(inst.Dir, p.socketName()) }

// runSSH runs ssh with p's control socket, returning its output only as part of
// the error.
func runSSH(ctx context.Context, inst Instance, p Port, args ...string) error {
	path, err := exec.LookPath("ssh")
	if err != nil {
		return err
	}
	// ssh expands percent signs in the socket's path.
	socket := strings.ReplaceAll(p.socket(inst), "%", "%%")
	args = append([]string{"-F", inst.SSHConfigFile, "-S", socket}, args...)
	var buf bytes.Buffer
	if err := runProgram(ctx, path, time.Second, nil, &buf, &buf, append(args, "lima-"+inst.VMName)...); err != nil {
		return newCommandError(err, &buf)
	}
	return nil
}
