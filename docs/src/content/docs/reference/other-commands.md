---
title: Other commands
description: Reference for paddock doctor, version, completion and help, and the flags that every command takes.
---

## doctor

Check that your Mac has what paddock needs.

```sh
paddock doctor [flags]
```

| Flag | Description |
| --- | --- |
| `--json` | Print the checks as JSON |

`doctor` changes nothing and makes no network requests. It gives details only of the checks that do not pass.

If a required check fails, `doctor` fails with exit code 5. It only warns about the others.

| Check | Required | What it looks for |
| --- | --- | --- |
| `platform` | Yes | A Mac with Apple Silicon, running macOS 13.0 or later |
| `virtualization` | Yes | Support for running VMs |
| `lima` | Yes | Lima 2.3.0 or later |
| `ssh` | Yes | The `ssh` program, which Lima uses to reach the VM |
| `ssh-keygen` | Yes | The `ssh-keygen` program, which Lima uses to make its key |
| `git` | Yes | git 2.46.0 or later, which paddock uses to copy projects |
| `less` | No | The `less` program, which shows changes in project reviews |
| `disk` | No | 40 GiB of free space |
| `memory` | No | More than 8 GiB of memory |

The disk and memory figures come from the built-in template. To use fewer resources, [provide your own](/paddock/guides/instances/#use-your-own-template).

```sh
# List the checks that did not pass
paddock doctor --json | jq '.checks[] | select(.status != "ok")'
```

## version

Print paddock's version and the platform it was built for.

```sh
paddock version [flags]
```

| Flag | Description |
| --- | --- |
| `--json` | Print the version as JSON |

```sh
# Read the version from a script
paddock version --json | jq -r .version
```

## completion

Print a script that sets up shell completion.

```sh
paddock completion <shell> [flags]
```

| Flag | Description |
| --- | --- |
| `--no-descriptions` | Leave descriptions out of the completions |

The shell is `bash`, `fish`, `powershell` or `zsh`. The help for each says how to load the script:

```sh
paddock completion zsh --help
```

## help

Show help for a command. `--help` does the same.

```sh
paddock help [command]
```

```sh
paddock help instance create
```

## Global flags

Every command takes these flags:

| Flag | Description |
| --- | --- |
| `-h`, `--help` | Show help for the command |
| `--no-color` | Do not use color |

`paddock --version` prints the version too.
