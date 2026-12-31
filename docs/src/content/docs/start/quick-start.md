---
title: Quick start
description: Quick start guide for paddock.
---

## Creating a paddock instance

```sh
paddock doctor # verify your local machine is ready to run paddock
paddock instance create
```

This creates an instance with the default name of `paddock`.

## Starting a paddock instance

```sh
paddock instance start
```

The first start can take several minutes.

## Adding a project to a paddock instance

From inside a git repository, send the current branch to the instance:

```sh
paddock project add
```

Only committed work is sent, along with the branch's full history.

## Connecting and working in a paddock instance

Open a shell in the paddock instance, make your changes (or let an agent make them) and commit them:

```sh
paddock instance connect
cd ~/projects/<name> # named after your repository's folder from the add step
git commit -am "feat: some awesome changes here guys"
exit # or Ctrl+D
```

Back in the repository on your local machine, review the commits. Accepting them creates the branch paddock/<branch>, which you can then merge:

```sh
paddock project review # shows an interactive review tool
git merge paddock/<branch>
```

## Stopping a paddock instance

```sh
paddock instance stop
```

The instance's disk is kept, so your projects are still there the next time you start it.

