---
title: paddock port
description: Reference for the commands that forward ports of paddock's VMs to your Mac.
tableOfContents:
  maxHeadingLevel: 2
---

These commands forward TCP ports, so that you can reach a server in a VM from your Mac. They act on the default instance, `paddock`, unless you name another with `--instance`.

A forwarded port is open at `127.0.0.1` only, so other machines cannot reach it. It stays open in the background until you remove it or the instance stops, and is not opened again on the next start.

All of them also take the [global flags](/paddock/reference/other-commands/#global-flags). For a walkthrough, see [Instances and templates](/paddock/guides/instances/#open-a-port-on-your-mac).

## add

Forward a port of an instance.

```sh
paddock port add <port> [flags]
```

| Flag | Description |
| --- | --- |
| `--host-port <port>` | The port to open on your Mac. By default, the same port |
| `--instance <name>` | The instance whose port to forward |
| `--json` | Print the outcome and the port as JSON |

The instance must be running. Nothing needs to listen on the port in the VM yet, but connections fail until something does.

If the port is already forwarded from the same port on your Mac, `add` does nothing and succeeds. It fails with exit code 5 if the port is forwarded from another one, or if the port on your Mac is in use. macOS does not let paddock open ports below 1024: `add` then fails with exit code 3.

```sh
# Reach port 3000 of the default instance at 127.0.0.1:3000
paddock port add 3000

# Reach port 3000 of the instance named "dev" at 127.0.0.1:8080
paddock port add 3000 --host-port 8080 --instance dev
```

## list

List the forwarded ports of an instance, one per line, each with the address on your Mac that leads to it.

```sh
paddock port list [flags]
```

| Flag | Description |
| --- | --- |
| `--instance <name>` | The instance whose ports to list |
| `--json` | Print the ports as JSON |

An instance that is not running has none. Ports that Lima forwards itself, because your own template says so, are left out.

```sh
# Print the port on your Mac that leads to port 3000
paddock port list --json | jq '.ports[] | select(.port == 3000).host_port'
```

## remove

Stop forwarding a port of an instance.

```sh
paddock port remove <port> [flags]
```

| Flag | Description |
| --- | --- |
| `--instance <name>` | The instance that has the port |
| `--json` | Print the outcome and the port as JSON |

Give the port in the VM, even if the one on your Mac is different. Open connections are closed, but what listens in the VM is left alone. If the port is not forwarded, `remove` does nothing and succeeds.

```sh
# Stop forwarding port 3000 of the default instance
paddock port remove 3000
```
