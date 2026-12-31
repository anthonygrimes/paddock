---
title: Other commands
description: Reference for paddock doctor, version, completion and help, and the flags that every command takes.
---

## doctor

Verify your local machine is ready to run paddock.

```sh
paddock doctor [flags]
```

| Flag     | Description              |
|----------|--------------------------|
| `--json` | Print the checks as JSON |

If a required check fails, `doctor` fails with exit code 5. It only warns about the others.

| Check            | Required | What it looks for                                       |
|------------------|----------|---------------------------------------------------------|
| `platform`       | Yes      | If the host machine is a supported OS                   |
| `virtualization` | Yes      | If virtualizatio is enabled on your host machine        |
| `lima`           | Yes      | If Lima 2.3.0 or later is present on the host machine   |
| `ssh`            | Yes      | If `ssh` is present on the host machine                 |
| `ssh-keygen`     | Yes      | If `ssh-keygen` is present on the host machine          |
| `git`            | Yes      | If `git` 2.46.0 or later is present on the host machine |
| `less`           | No       | If `less` is present on the host machine                |
| `disk`           | No       | If the host machine has 40 GiB of free space            |
| `memory`         | No       | If the host machine has more than 8 GiB of memory       |

The disk and memory figures come from the built-in template. To use fewer
resources, you may pass your own template during creation.

To script these checks you can do something like:

## version

Print paddock's version and the platform it was built for.

```sh
paddock version [flags]
```

| Flag     | Description               |
|----------|---------------------------|
| `--json` | Print the version as JSON |

## completion

Print a script that sets up shell completion.

```sh
paddock completion <shell> [flags]
```

| Flag                | Description                               |
|---------------------|-------------------------------------------|
| `--no-descriptions` | Leave descriptions out of the completions |

Supported shells are: `bash`, `fish`, `powershell` or `zsh`. The help for each describes how to load the script:

```sh
paddock completion zsh --help
```

## help

Show help for a command. `--help` does the same.

```sh
paddock help [command]
```

For example, to see help for the `create` subcommand on the `instance` command you would run:

```sh
paddock help instance create
```

## Global flags

Every command takes these flags:

| Flag           | Description               |
|----------------|---------------------------|
| `-h`, `--help` | Show help for the command |
| `--no-color`   | Do not use color          |

`paddock --version` prints the version too.
