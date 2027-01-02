---
title: Reviewing changes with paddock
description: How to review changes in your paddock instance.
---

To prevent the automatic or unintended execution of code on your local machine, `paddock project review` lets you
*review* it first.

```sh
paddock project review
```

![Reviewing four changed files in paddock project review, accepting each of them, then merging the branch](/paddock/review.gif)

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

`review` shows the files that the new commits change on the left, and the changes to the selected file on the right. It
lists every file, however many there are. The first row, **Overview**, lists the commits. The changes are those between the last commit your machine has
and the branch's tip, not those of each commit.

Only commits are reviewed. If there are uncommitted changes in the instance, `review` warns you. Commit them there first
if you want them included.

Each file has a symbol for its status:

| Symbol | Status                                |
|--------|---------------------------------------|
| `•`    | In review: you have not decided yet   |
| `✓`    | Accepted                              |
| `✗`    | Rejected                              |
| `!`    | Shown as well if the file is flagged  |

If a file has over 1 MB of changes, the screen shows the start of them and says so. Press <kbd>o</kbd> to read them all.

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

Accept or reject each file, then finish the review:

| Key                                                 | Action                                                       |
|-----------------------------------------------------|--------------------------------------------------------------|
| <kbd>↑</kbd> <kbd>↓</kbd>                           | Select a file, or scroll the changes if they have the focus  |
| <kbd>←</kbd> <kbd>→</kbd> or <kbd>Tab</kbd>         | Move between the files and the changes                       |
| <kbd>Page Up</kbd> <kbd>Page Down</kbd>             | Scroll the changes                                           |
| <kbd>a</kbd>                                        | Accept the file, and go to the next one in review            |
| <kbd>r</kbd>                                        | Reject the file, and go to the next one in review            |
| <kbd>u</kbd>                                        | Undo: put the file back in review                            |
| <kbd>A</kbd>                                        | Accept all files that are still in review                    |
| <kbd>o</kbd>                                        | Open all changes to the file in the pager                    |
| <kbd>Return</kbd>                                   | Finish                                                       |
| <kbd>q</kbd>                                        | Quit without pulling                                         |
| <kbd>?</kbd>                                        | Show all keys                                                |

If you accept files without having been shown all of their changes, `review` asks you to confirm, and lists those that
are flagged.

When you finish, what happens depends on all of your decisions together:

| Your decisions                   | What happens when you finish                                            |
|----------------------------------|-------------------------------------------------------------------------|
| Every file accepted              | All of the commits are pulled                                           |
| Some accepted and some rejected  | **Nothing** is pulled, not even the files you accepted                  |
| Every file rejected              | Nothing is pulled                                                       |
| Some files still in review       | The review does not finish, and takes you to the first of those files   |

What you decided is not saved, whether you finish or quit. The next review starts with every file in review.

### Accept

Accepting every file pulls the commits down to your machine, as [`paddock project pull`](/paddock/reference/project/#pull) does: it
creates the branch `paddock/<branch>` in your repository, or moves it forward. It changes no files and runs no hooks. You may then merge the branch when you are ready.

### Reject some or all files

Commits are pulled whole, and one commit can change several files, so `review` cannot pull only the files you accepted.
If you reject any file, nothing is pulled, and `review` prints the files you rejected so that you can have them fixed in
the instance. Rejecting changes nothing: your instance and local machine remain in the same state as it was when the review started. Should you wish to fully reset the project in paddock you can use the [reset command](/paddock/reference/project/#reset).

:::caution
The earlier commits are still pulled, so what you rejected stays in the branch's history. If it must not reach your
repository at all, such as a secret, rewrite those commits in the instance before you review again.
:::
