---
title: paddock preset
description: Reference for the commands that list, print and delete paddock's presets.
tableOfContents:
  maxHeadingLevel: 2
---

A preset is a saved answer to what [`instance create`](/paddock/reference/instance/#create) asks: how large to make an instance and what to install in it. To save one, give it a name on the last page that `create` shows. To use it, pass `--preset`:

```sh
paddock instance create --preset web
```

Names can be up to 30 lowercase letters and digits, with single hyphens between them.

## list

List the presets, one per line, each with the size of its instances and the tools it installs. On a terminal, they are shown under a header, and tools that do not fit continue on the next line. Piped output has no header, and one line per preset.

```sh
paddock preset list [flags]
```

| Flag | Description |
| --- | --- |
| `--json` | Print the presets as JSON |

One that cannot be read shows `(unreadable)`. `show` says why.

```sh
# Print the names of those that install Docker
paddock preset list --json | jq -r '.presets[] | select(.tools | index("docker")).name'
```

## show

Print what is in a preset.

```sh
paddock preset show <name> [flags]
```

| Flag | Description |
| --- | --- |
| `--json` | Print the preset as JSON, along with the path of its file |

It fails with exit code 4 if the preset does not exist.

```sh
# Print what is in the preset named "web"
paddock preset show web
```

## remove

Delete a preset. This cannot be undone, so `remove` asks you to confirm. Instances that were created from it are not affected.

```sh
paddock preset remove <name> [flags]
```

| Flag | Description |
| --- | --- |
| `-y`, `--yes` | Delete without asking |
| `--no-input` | Do not ask anything. Fail if confirmation is needed |
| `--json` | Print the outcome as JSON |

```sh
# Delete the preset named "web" without being asked
paddock preset remove web --yes
```

## Where presets are kept

Each preset is a JSON file, named after it, in this directory:

| System | Directory |
| --- | --- |
| Any, if `XDG_CONFIG_HOME` is set | `$XDG_CONFIG_HOME/paddock/presets/` |
| macOS | `~/Library/Application Support/paddock/presets/` |
