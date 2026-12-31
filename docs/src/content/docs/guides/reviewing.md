---
title: Reviewing changes with paddock
description: How to review changes in your paddock instance.
---

To prevent the automatic or unintended execution of code on your local machine, `paddock project review` lets you
*review* it first.

```sh
paddock project review
```

This reviews the branch that is checked out in the instance. To review another, supply `--branch <name>`.

:::note
A project that was started in the VM has no repository on your Mac to review it
from. [Importing it](/paddock/reference/project/#import) lists its files, but does not go through a review.
:::

## How review keeps your machine safe

- It copies the commits to a temporary repository, and deletes them when it is done.
- It never writes the instances files to disk as files, so no editor, hook or other tool can run them.
- It shows control characters as escapes, and warns about invisible characters that can make code look different from
  what it does.

## What it shows

`review` lists the new commits and the files they change. The changes are those between the last commit your machine has
and the branch's tip, not those of each commit.

Only commits are reviewed. If there are uncommitted changes in the instance, `review` warns you. Commit them there first
if you want them included.

### Files that need a closer look

Paddock attempts to flag files that could run code on your local machine. These appear first in the review list with
reason why sorted into one of the following groups:

| Group                                                          | Name in JSON | Examples                                                         |
|----------------------------------------------------------------|--------------|------------------------------------------------------------------|
| Can run or take effect by themselves                           | `by_itself`  | git hooks, `.envrc`, editor settings, instructions for AI agents |
| Run or take effect when you install, build, test, open or push | `when_used`  | `package.json`, `Makefile`, shell scripts, CI workflows          |
| Contents cannot be shown                                       | `not_shown`  | files whose contents cannot be reviewed                          |
| Other files                                                    | `none`       | everything else                                                  |

:::caution
This list is a guide. A file that is not flagged can do harm too, so read all of the changes.
:::

## Choose what to do

During a `review`, paddock asks you what to do next:

| Key                               | Action                 |
|-----------------------------------|------------------------|
| A number                          | Open that file         |
| <kbd>n</kbd> or <kbd>Return</kbd> | Open the next file     |
| <kbd>p</kbd>                      | Open the previous file |
| <kbd>l</kbd>                      | List all files         |
| <kbd>d</kbd>                      | Show the whole diff    |
| <kbd>a</kbd>                      | Accept the commits     |
| <kbd>r</kbd>                      | Reject the commits     |

Type the key, then press <kbd>Return</kbd>. If you accept without opening a flagged file, `review` asks you to confirm.

### Accept

Accepting pulls the commits down to your machine, as [`paddock project pull`](/paddock/reference/project/#pull) does: it
creates the branch `paddock/<branch>` in your repository, or moves it forward. It changes no files and runs no hooks. You may then merge the branch when you are ready.

### Reject

Rejecting changes nothing, your instance and local machine remain in the same state as it was when the review started. Should you wish to fully reset the project in paddock you can use the [reset command](/paddock/reference/project/#reset).
