---
title: Quick start
description: Create a VM, send it a branch, and review the commits that come back.
---

This takes you from a new install to a merged change. [Install paddock](/paddock/start/installation/) first.

## 1. Create and start an instance

```sh
paddock instance create
paddock instance start
```

The first start can take several minutes and needs network access, because it installs [the development tools](/paddock/guides/instances/#what-is-in-the-vm). Later starts skip that.

## 2. Send a project

In a git repository on your Mac, send the current branch:

```sh
paddock project add
```

Only committed work is sent, along with the branch's full history. To see what would be sent first, add `--preview`.

If the project was started in the VM instead, [import it](/paddock/guides/projects/#import-a-project-that-was-started-in-the-vm).

:::caution
A secret that was ever committed to the branch is in its history, and the VM has internet access.
:::

## 3. Work in the VM

Open a shell in the VM and go to the project:

```sh
paddock instance connect
cd ~/projects/<name>
```

The project is named after your repository's folder. Work on it yourself, or start a coding agent: Claude Code and OpenCode are installed. So is Chromium, for [headless browser tests](/paddock/guides/instances/#run-headless-browser-tests).

Commit what you want to keep, because only commits can be reviewed. Then leave the shell with `exit` or <kbd>Ctrl</kbd>+<kbd>D</kbd>. The instance keeps running.

## 4. Review the commits

Back in the repository on your Mac:

```sh
paddock project review
```

Read the changes to each file, then accept or reject them. Accepting creates the branch `paddock/<branch>` and changes no files. [Reviewing changes](/paddock/guides/reviewing/) explains what to look for.

## 5. Merge

```sh
git merge paddock/<branch>
```

## Stop the VM

When you are done for the day, shut the VM down. Its disk is kept.

```sh
paddock instance stop
```

Next, read about [working with projects](/paddock/guides/projects/).
