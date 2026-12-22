---
title: Working with projects
description: Send commits to a VM, check on the work there, start again, and clean up.
---

A project is a copy of one of your git repositories, in `~/projects/<name>` in the VM. Run these commands inside the repository on your Mac, with the instance running.

## What is sent

`paddock project add` sends one branch: its commits, with all of their history. It does not send:

- uncommitted or ignored files
- other branches, tags or stashes
- hooks, or the repository's configuration or remotes
- the contents of submodules

:::caution
Check the history for secrets first. A secret that was ever committed to the branch is sent with it, and the VM has internet access.
:::

By default, `add` sends the current branch and names the project after the repository's folder. You can choose both:

```sh
paddock project add ~/code/my-app --name app --branch dev
```

## Branch names

| Branch | Where | What it is |
| --- | --- | --- |
| `<branch>` | VM | The branch that is worked on |
| `host/<branch>` | VM | Marks what your Mac sent |
| `paddock/<branch>` | Mac | Commits that you reviewed and accepted |

In your repository, `add` also writes refs under `refs/paddock/` to record what it sent. It adds no remote.

## See what is new

```sh
paddock project status
```

For every branch in the VM, `status` shows how many commits there are to review and to push. It copies nothing to your Mac. To see what the commits change, [review them](/paddock/guides/reviewing/).

## Send later commits

```sh
paddock project push
```

`push` moves the VM's branch forward to yours. It never discards work in the VM. If the VM's branch has commits of its own, or uncommitted changes are in the way, `push` leaves both alone and fails.

The new commits are then in the VM as `host/<branch>`. Merge them there:

```sh
paddock instance connect
cd ~/projects/<name>
git merge host/<branch>
```

## Start again

To discard the VM's work and match your current branch:

```sh
paddock project reset
```

`reset` first shows what will be lost and asks you to confirm.

- **Deleted for good:** uncommitted changes and new files.
- **Kept as a backup in the VM:** commits that the branch loses, under `refs/paddock/backup/`.
- **Left alone:** ignored files, other branches and stashes in the VM, and every file and branch on your Mac.

## Remove a project

```sh
paddock project remove
```

This deletes the project's folder in the VM, with all work in it, and cannot be undone. `remove` first shows how much work exists only in the VM and asks you to confirm. Your repository keeps all of its files, branches and commits.

## Look before you act

`add`, `push`, `pull`, `reset` and `remove` all take `--preview`, which shows what would happen and changes nothing.

For every flag, see the [`paddock project` reference](/paddock/reference/project/).
