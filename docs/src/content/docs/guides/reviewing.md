---
title: Reviewing changes
description: How paddock shows you a VM's commits safely, what its warnings mean, and how to accept them.
---

Code from the VM should not run on your Mac before you have read it. `paddock project review` lets you read it first.

```sh
paddock project review
```

This reviews the branch that is checked out in the VM. To review another, add `--branch <name>`.

A project that was started in the VM has no repository on your Mac to review it from. [Importing it](/paddock/guides/projects/#import-a-project-that-was-started-in-the-vm) lists its files, but does not go through a review.

## How review keeps your Mac safe

- It copies the commits to a temporary repository, and deletes that when it is done.
- It never writes the VM's files to disk as files, so no editor, hook or other tool can run them.
- It shows control characters as escapes, and warns about invisible characters that can make code look different from what it does.

## What it shows

`review` lists the new commits and the files they change. The changes are those between the last commit your Mac has and the branch's tip, not those of each commit.

Only commits are reviewed. If there are uncommitted changes in the VM, `review` warns you. Commit them there first if you want them.

### Files that need a closer look

Files that could run code on your Mac come first, with the reason.

| Group | Name in JSON | Examples |
| --- | --- | --- |
| Can run or take effect by themselves | `by_itself` | git hooks, `.envrc`, editor settings, instructions for AI agents |
| Run or take effect when you install, build, test, open or push | `when_used` | `package.json`, `Makefile`, shell scripts, CI workflows |
| Contents cannot be shown | `not_shown` | files whose contents cannot be reviewed |
| Other files | `none` | everything else |

:::caution
This list is a guide. A file that is not flagged can do harm too, so read all of the changes.
:::

## Choose what to do

In a terminal, `review` asks what to do next:

| Key | Action |
| --- | --- |
| A number | Open that file |
| <kbd>n</kbd> or <kbd>Return</kbd> | Open the next file |
| <kbd>p</kbd> | Open the previous file |
| <kbd>l</kbd> | List all files |
| <kbd>d</kbd> | Show the whole diff |
| <kbd>a</kbd> | Accept the commits |
| <kbd>r</kbd> | Reject the commits |

Type the key, then press <kbd>Return</kbd>. If you accept without opening a flagged file, `review` asks you to confirm.

### Accept

Accepting pulls the commits down to your Mac, as [`paddock project pull`](/paddock/reference/project/#pull) does: it creates the branch `paddock/<branch>` in your repository, or moves it forward. It changes no files and runs no hooks. Merge the branch when you are ready:

```sh
git merge paddock/<branch>
```

### Reject

Rejecting changes nothing, on your Mac or in the VM. To discard the work in the VM too, [reset the project](/paddock/guides/projects/#start-again).

## Pull without the prompt

`review --diff` prints every change without asking anything, then the command that accepts exactly those commits and pulls them down to your Mac:

```sh
paddock project review --branch ai/login --diff
paddock project pull --branch ai/login --commit <hash>
```

If the branch has moved since your review, `pull` changes nothing and fails: review it again.
