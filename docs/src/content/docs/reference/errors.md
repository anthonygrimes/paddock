---
title: Exit codes and errors
description: What each of paddock's exit codes means, and the shape of errors printed as JSON.
---

## Exit codes

| Code | Name in JSON | Meaning |
| --- | --- | --- |
| 0 | | Success |
| 1 | `RUNTIME` | Something failed while doing the work |
| 2 | `USAGE` | Invalid usage, such as an unknown flag, or missing confirmation |
| 3 | `AUTH` | No permission |
| 4 | `NOT_FOUND` | The target, such as an instance, does not exist |
| 5 | `CONFLICT` | A conflict, or something that must be true first is not |
| 130 | `INTERRUPTED` | Interrupted, for example with <kbd>Ctrl</kbd>+<kbd>C</kbd> |
| 143 | `TERMINATED` | Terminated by another program |

[`paddock instance connect`](/paddock/reference/instance/#connect) exits with the shell's own exit code instead.

## Error messages

Errors go to stderr. They say what failed, then the cause, then the command that fixes it, if there is one. For example, if there is no instance named `dev`:

```text
Error: no instance named "dev" exists
Run: paddock instance create dev
```

## Errors as JSON

With `--json`, an error is one JSON object on stderr. For example, formatted here for reading:

```json
{
  "error": {
    "code": "NOT_FOUND",
    "exit_code": 4,
    "message": "no instance named \"dev\" exists",
    "run": "paddock instance create dev",
    "retryable": false
  }
}
```

| Key | Description |
| --- | --- |
| `code` | The name from the table of exit codes |
| `exit_code` | The exit code |
| `message` | What failed, in one sentence |
| `detail` | The cause, if there is more to say |
| `run` | The command that fixes the problem, if there is one |
| `retryable` | Whether running the same command again may work. Only true if it was interrupted or terminated |
| `report` | What to include in a bug report, if the failure is unexpected |

## Report a problem

If paddock says that a failure is unexpected, please [report it on GitHub](https://github.com/anthonygrimes/paddock/issues) with the output it prints.
