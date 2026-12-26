---
title: paddock
description: Run projects in Lima VMs, away from your Mac, and review the commits before they reach your repository.
---

paddock runs projects in [Lima](https://lima-vm.io) VMs, away from your Mac. You send a branch to a VM, let a coding agent or anything else work on it there, and review the commits before they reach your repository.

```sh
# Send the current branch to the VM
paddock project add

# Open a shell there, and work
paddock instance connect

# Back on your Mac, review the new commits
paddock project review

# Merge what you accepted
git merge paddock/<branch>
```

New to paddock? [Install it](/paddock/start/installation/), then follow the [quick start](/paddock/start/quick-start/).

## Two things to know

- An **instance** is a VM. Commands act on the one named `paddock` unless you name another.
- A **project** is a copy of a git repository, in `~/projects/<name>` in the VM.

## How your code moves

Code only moves when you run a `paddock project` command on your Mac. The VM cannot reach your repository, and no git remote is set up between them.

Work comes back as commits. You review them first, and they become a branch in your repository only once you accept them. Nothing is merged for you.

The exception is a project that was started in the VM. [`paddock project import`](/paddock/guides/projects/#import-a-project-that-was-started-in-the-vm) copies its files to a new repository on your Mac, without its history or a review. It lists the files and asks you first.

## Find your way around

- [Working with projects](/paddock/guides/projects/): send commits, check on work, import a project from the VM, and start again.
- [Reviewing changes](/paddock/guides/reviewing/): what a review shows, and what its warnings mean.
- [Instances and templates](/paddock/guides/instances/): run several VMs, open their ports on your Mac, or bring your own template.
- [Scripting](/paddock/guides/scripting/): JSON output and running without prompts.
- Command reference: [`paddock instance`](/paddock/reference/instance/), [`paddock project`](/paddock/reference/project/), [`paddock port`](/paddock/reference/port/) and [other commands](/paddock/reference/other-commands/).
