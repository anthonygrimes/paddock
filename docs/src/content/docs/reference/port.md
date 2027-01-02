---
title: paddock port
description: Reference for the commands that forward ports of paddock's instances to your local machine.
tableOfContents:
  maxHeadingLevel: 2
---

These commands forward TCP ports, so that you can reach a service running in your paddock instance from your local
machine. They act on the default instance, `paddock`, unless you name another with `--instance`.

A forwarded port is open at `127.0.0.1` only, so other machines cannot reach it. It stays open in the background until
you remove it or the instance stops or restarts, and is not opened again on the next start.

## add

Forward a port of an instance.

```sh
paddock port add <port> [flags]
```

| Flag                 | Description                                                       |
|----------------------|-------------------------------------------------------------------|
| `--host-port <port>` | The port to open on your local machine. By default, the same port |
| `--instance <name>`  | The instance whose port to forward                                |
| `--json`             | Print the outcome and the port as JSON                            |

The instance must be running. Nothing needs to be listening on the port yet to add it, but connections fail until
something does.

:::caution
On some operating systems you may not bind ports below 1024, this will exit appropriately if you attempt to bind it.
:::

```sh
# Reach port 3000 of the default instance at 127.0.0.1:3000
paddock port add 3000

# Reach port 3000 of the instance named "dev" at 127.0.0.1:8080
paddock port add 3000 --host-port 8080 --instance dev
```

## list

List the forwarded ports of an instance, one per line, each with the address on your machine that leads to it. This only
shows ports forwarded by paddock itself, not all ports forwarded on the machine. On a terminal, they are shown under a header; piped output has no header.

```sh
paddock port list [flags]
```

| Flag                | Description                      |
|---------------------|----------------------------------|
| `--instance <name>` | The instance whose ports to list |
| `--json`            | Print the ports as JSON          |

## remove

Stop forwarding a port of an instance.

```sh
paddock port remove <port> [flags]
```

| Flag                | Description                            |
|---------------------|----------------------------------------|
| `--instance <name>` | The instance that has the port         |
| `--json`            | Print the outcome and the port as JSON |
