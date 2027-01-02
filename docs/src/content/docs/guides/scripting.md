---
title: Scripting with paddock
description: How to use paddock in your scripts.
---

## Read output as JSON

Commands that return data take `--json`. The result is one JSON object on stdout, and errors on stderr.

In this example we read out the instance's status and pipe it into `jq` for processing.

```sh
paddock instance status --json | jq -r .instance.status
```

## Run without prompts

Some commands require confirmation or acceptance of their action before proceeding. This can be supplied as part of the command to skip paddock prompting you.

| Command                               | Confirm with                |
|---------------------------------------|-----------------------------|
| `paddock instance create --overwrite` | `--confirm <instance_name>` |
| `paddock instance destroy`            | `--confirm <instance_name>` |
| `paddock project import`              | `--yes`                     |
| `paddock project reset`               | `--yes`                     |
| `paddock preset remove`               | `--yes`                     |
| `paddock project remove`              | `--yes`                     |

## Create instances

`paddock instance create` asks what to install, so a script has to say so with a [preset](/paddock/reference/preset/) or with a Lima template of its own. Without either, it fails with exit code 2.

```sh
paddock instance create dev --preset web
paddock instance create dev --template ./my-paddock.yaml
```

## Handle errors

Exit codes say what kind of failure it was. For example, `status` exits with 4 if the instance does not exist:

```sh
paddock instance status dev >/dev/null 2>&1
if [ $? -eq 4 ]; then
  paddock instance create dev --preset web
fi
```

See [all exit codes and the shape of JSON errors](/paddock/reference/errors/).

## Environment variables

Paddock reads these environment variables:

| Variable    | Effect                                                                 |
|-------------|------------------------------------------------------------------------|
| `XDG_CONFIG_HOME` | Where to keep `paddock/presets/`, instead of [the usual place](/paddock/reference/preset/#where-presets-are-kept) |
| `LIMA_HOME` | Where Lima keeps its VMs. `paddock doctor` checks the free space there |
