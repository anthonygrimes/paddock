---
title: Scripting
description: Read paddock's output as JSON, run it without prompts, and handle its errors.
---

## Read output as JSON

Commands that return data take `--json`. The result is one JSON object on stdout, and errors are JSON on stderr.

```sh
paddock instance status --json | jq -r .instance.status
```

Keys in the JSON output may be added, but are never renamed or removed.

## Run without prompts

Some commands ask before they delete anything, or before they import files from the VM. They do not ask with `--json` or `--no-input`, when `CI` is set, or when stdin or stderr is not a terminal. They fail instead, unless you confirm up front:

| Command | Confirm with |
| --- | --- |
| `paddock instance create --overwrite` | `--confirm <name>` |
| `paddock instance destroy` | `--confirm <name>` |
| `paddock project import` | `--yes` |
| `paddock project reset` | `--yes` |
| `paddock project remove` | `--yes` |

`paddock project review` does not ask in those cases either. It prints the result and changes nothing.

## Review and pull from a script

This pulls the commits unless a file can run by itself:

```sh
paddock project review --json >review.json &&
  jq -e 'all(.files[]; .level != "by_itself")' review.json &&
  paddock project pull --commit "$(jq -r .project.commit review.json)"
```

:::caution
A file that is not flagged can do harm too. Read the changes yourself before you run or merge them.
:::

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

| Variable | Effect |
| --- | --- |
| `CI` | Never ask anything, unless it is empty or `false` |
| `NO_COLOR` | Do not use color, if it is not empty. `--no-color` does the same |
| `LIMA_HOME` | Where Lima keeps its VMs. `paddock doctor` checks the free space there |
