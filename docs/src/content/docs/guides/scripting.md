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
| `paddock project remove`              | `--yes`                     |

## Handle errors

Exit codes say what kind of failure it was. For example, `status` exits with 4 if the instance does not exist:

```sh
paddock instance status dev >/dev/null 2>&1
if [ $? -eq 4 ]; then
  paddock instance create dev
fi
```

See [all exit codes and the shape of JSON errors](/paddock/reference/errors/).

## Environment variables

Paddock scans for environment variables which provide defaults when supplying commands.

| Variable    | Effect                                                                 |
|-------------|------------------------------------------------------------------------|
| `CI`        | Never ask anything, unless it is empty or `false`                      |
| `NO_COLOR`  | Do not use color, if it is not empty. `--no-color` does the same       |
| `LIMA_HOME` | Where Lima keeps its VMs. `paddock doctor` checks the free space there |
