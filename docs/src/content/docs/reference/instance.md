---
title: paddock instance
description: Reference for the commands that create, start, stop, restart, connect to and delete paddock's instances.
tableOfContents:
  maxHeadingLevel: 2
---

These commands manage instances: the Lima VMs that paddock runs projects in. Every command but `list` takes the name of the instance to act on. Without one, it acts on the default instance, `paddock`.

## create

Create an instance.

```sh
paddock instance create [name] [flags]
```

| Flag | Description |
| --- | --- |
| `--preset <name>` | Use a saved [preset](/paddock/reference/preset/) instead of asking |
| `--template <path>` | Use your own Lima template instead of asking. `-` reads stdin |
| `--overwrite` | Delete an existing instance of that name and create a new one |
| `--confirm <name>` | Overwrite without asking. Must be the instance's name |
| `--no-input` | Do not ask anything. Fail if an answer is needed |
| `--json` | Print the outcome and instance details as JSON |

`create` asks how large to make the VM and what to install in it. See [Creating an instance](/paddock/guides/creating/) for every page and tool. With `--json` or `--no-input`, or without a terminal, it cannot ask, so it fails with exit code 2 unless you pass `--preset` or `--template`.

The VM is created but not started. Names can be up to 30 lowercase letters and digits, with single hyphens between them.

If the instance already exists, `create` fails unless you pass `--overwrite`. This deletes the existing instance, even if it is running, along with its disk and all data in it. This cannot be undone, so `create` shows what will be deleted and asks you to type the instance's name.

```sh
# Choose what to install, then create the default instance
paddock instance create

# Create another instance, named "dev"
paddock instance create dev

# Create it from the preset named "web", without being asked anything
paddock instance create --preset web

# Replace the default instance with a fresh one, without being asked
paddock instance create --preset web --overwrite --confirm paddock

# Create it from your own Lima template
paddock instance create --template ./my-paddock.yaml
```

## start

Boot an instance. Returns once the VM is ready to use.

```sh
paddock instance start [name] [flags]
```

| Flag | Description |
| --- | --- |
| `--json` | Print the outcome and instance details as JSON |

The first start can take several minutes and needs network access, because it installs the tools you chose. If that fails, `start` fails but leaves the VM running: [restart](#restart) it to try again.

Booting also creates `~/projects` in the VM, if it is not there. That is where [`project import`](/paddock/reference/project/#import) looks for projects that were started in the instance.

If the instance is already running, `start` does nothing and succeeds, unless installing the tools failed when it booted. If `start` is interrupted, the VM may carry on booting.

```sh
# Start the default instance
paddock instance start

# Start the instance named "dev"
paddock instance start dev
```

## connect

Open a shell in an instance.

```sh
paddock instance connect [name] [flags]
```

The instance must be running. Leave the shell with `exit` or <kbd>Ctrl</kbd>+<kbd>D</kbd>: the instance keeps running. `connect` exits with the shell's own exit code.

```sh
# Open a shell in the default instance
paddock instance connect

# Run commands from stdin
echo 'uname -a' | paddock instance connect
```

## status

Print the status of an instance. These mimic the status's as Lima reports it: `Running`, `Stopped` or `Broken`, for example.

```sh
paddock instance status [name] [flags]
```

| Flag | Description |
| --- | --- |
| `--json` | Print the instance details as JSON |

`status` succeeds whatever the instance's status is. It fails with exit code 4 if the instance does not exist.

```sh
# Print the status of the instance named "dev"
paddock instance status dev

# Read it from JSON, along with the instance's other details
paddock instance status --json | jq -r .instance.status
```

## list

List paddock's instances, one per line, each with its status. Lima VMs that are not paddock's are left out. On a terminal, they are shown under a header, along with the [preset](/paddock/reference/preset/) that each was created from or saved as. That is `-` if there is none, or if an older paddock created the instance.

Piped output has no header and no presets. With `--json`, each instance that has a preset has its name in `preset`.

```sh
paddock instance list [flags]
```

| Flag | Description |
| --- | --- |
| `--json` | Print the instances as JSON |

```sh
# Print the names of those that are running
paddock instance list --json | jq -r '.instances[] | select(.status == "Running").name'
```

## stop

Shut an instance down.

```sh
paddock instance stop [name] [flags]
```

| Flag | Description |
| --- | --- |
| `--json` | Print the outcome and instance details as JSON |

The VM is shut down gracefully and its disk is kept. If the instance is already stopped, `stop` does nothing and succeeds.

```sh
# Stop the default instance
paddock instance stop
```

## restart

Shut an instance down and boot it again. Returns once the VM is ready to use.

```sh
paddock instance restart [name] [flags]
```

| Flag | Description |
| --- | --- |
| `--json` | Print the outcome and instance details as JSON |

The VM is shut down gracefully and its disk is kept. Shells that are open in it end, and its forwarded ports close. If the instance is already stopped, `restart` starts it.

If installing the tools failed when the instance booted, `restart` tries again. If `restart` is interrupted, the instance may be left stopped or may carry on booting.

```sh
# Restart the default instance
paddock instance restart

# Restart the instance named "dev"
paddock instance restart dev
```

## destroy

Delete an instance.

```sh
paddock instance destroy [name] [flags]
```

| Flag | Description |
| --- | --- |
| `-n`, `--preview` | Print what would be deleted, without deleting it |
| `--confirm <name>` | Destroy without asking. Must be the instance's name |
| `--no-input` | Do not ask anything. Fail if confirmation is needed |
| `--json` | Print the outcome as JSON |

The VM is stopped if it is running, then deleted along with its disk and all data in it. This cannot be undone, so `destroy` shows what will be deleted and asks you to type the instance's name.

```sh
# Only see what would be deleted
paddock instance destroy --preview

# Destroy the instance named "dev" without being asked
paddock instance destroy dev --confirm dev
```
