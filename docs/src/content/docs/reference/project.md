---
title: paddock project
description: Reference for the commands that send projects to a paddock instance, and review and pull the commits that come back.
tableOfContents:
  maxHeadingLevel: 2
---

These commands manage the projects in your paddock instance. By default, paddock places managed projects into the
`~/projects/<name>` directory.

:::caution
Except `import`, a `[path]` is that of the git repository on your machine. Without one, commands use the repository that
holds the current directory.
:::

## add

Copy one branch of a git repository to an instance.

```sh
paddock project add [path] [flags]
```

| Flag                | Description                                                               |
|---------------------|---------------------------------------------------------------------------|
| `--branch <branch>` | The branch to send. Default: the current one                              |
| `--name <name>`     | The project's name in the instance. Default: the repository's folder name |
| `--instance <name>` | The instance to add the project to. Default: `paddock`                    |
| `-n`, `--preview`   | Print what would be sent, without sending it                              |
| `--json`            | Print the outcome and project details as JSON                             |

`add` sends the branch's commits with all of their history. It does not send uncommitted or ignored files, other
branches, tags, stashes, hooks, the repository's configuration or remotes, or the contents of submodules.

`add` fails if the instance already has a project of that name: to send later commits, use [`push`](#push).

```sh
# Add the current repository to the default instance
paddock project add

# Add another repository's "dev" branch, with a name of your own
paddock project add ~/code/my-app --name app --branch dev
```

## push

Send a project's new commits to its instance.

```sh
paddock project push [path] [flags]
```

| Flag                | Description                                           |
|---------------------|-------------------------------------------------------|
| `--branch <branch>` | The branch to send. Default: the current one          |
| `--instance <name>` | The instance that has the project. Default: `paddock` |
| `-n`, `--preview`   | Print what would be sent, without sending it          |
| `--json`            | Print the outcome and project details as JSON         |

`push` sends one branch, which the project need not have yet. It moves the instances branch forward to yours, and
updates the files if the branch is checked out there.

`push` never discards work in the instance. If the instance's branch has commits of its own, or uncommitted changes are
in the way, it leaves them alone and fails with exit code 5. The new commits are then in the instance as `host/<branch>`, to
be merged there.

```sh
# Send the current branch's new commits
paddock project push

# Send the "dev" branch of another repository
paddock project push ~/code/my-app --branch dev
```

## status

Summarize the commits on a project's branches in its instance, without copying any of them to your machine.

```sh
paddock project status [path] [flags]
```

| Flag                | Description                                               |
|---------------------|-----------------------------------------------------------|
| `--branch <branch>` | The only branch in the instance to describe. Default: all |
| `--instance <name>` | The instance that has the project. Default: `paddock`     |
| `--json`            | Print the summary as JSON                                 |

For every branch in the instance, `status` counts the commits to review, which your machine neither sent nor accepted,
and those to push, which your branch of the same name has and did not send. It lists the newest commits to review. With
`--branch` it lists more of them.

```sh
# Summarize all of the project's branches
paddock project status

# Print the names of the branches with commits to review
paddock project status --json | jq -r '.branches[] | select(.to_review > 0).name'
```

## review

Review a project's new commits before any of them reach your repository.

```sh
paddock project review [path] [flags]
```

| Flag                | Description                                                    |
|---------------------|----------------------------------------------------------------|
| `--branch <branch>` | The branch in the instance. Default: the one checked out there |
| `--instance <name>` | The instance that has the project. Default: `paddock`          |
| `--diff`            | Print the changes to every file too                            |
| `--no-input`        | Do not ask anything                                            |
| `--json`            | Print the result as JSON                                       |

In a terminal, you can read the changes to each file, and accept or reject it. The commits are pulled only if you accept
every file: if you [reject some and accept others](/paddock/guides/reviewing/#reject-some-or-all-files), nothing is
pulled. With `--diff`, `--json` or `--no-input`, or when a standard stream is not a terminal, `review` does not ask,
and changes nothing.

[Reviewing changes](/paddock/guides/reviewing/) explains what `review` shows and how it keeps your machine safe.

```sh
# Review the branch that is checked out in the instance
paddock project review

# Print all changes on another branch
paddock project review --branch ai/login --diff
```

## pull

Pull a project's accepted changes on the target branch down to your local machine, as the branch `paddock/<branch>` in
your repository.

```sh
paddock project pull [path] --commit <hash> [flags]
```

| Flag                | Description                                                    |
|---------------------|----------------------------------------------------------------|
| `--commit <hash>`   | The full hash of the commit that you reviewed. Required        |
| `--branch <branch>` | The branch in the instance. Default: the one checked out there |
| `--instance <name>` | The instance that has the project. Default: `paddock`          |
| `-n`, `--preview`   | Print what would change, without changing it                   |
| `--json`            | Print the outcome as JSON                                      |

Naming the commit that you reviewed with `--commit` is what accepts the changes; there is no separate step. Unlike
`git pull`, `pull` does not merge them into your current branch.

`review` prints this command with the hash filled in. If the branch in the instnace has moved since, `pull` changes
nothing and fails with exit code 5: you will need to review it again.

`pull` changes no files and runs no hooks. If `paddock/<branch>` exists it is moved forward, unless that would lose
commits, or it is checked out. `pull` warns about files that can run code on your machine, but pulls them.

```sh
# Pull what you reviewed
paddock project pull --branch ai/login --commit <hash>

# See what would change, without changing it
paddock project pull --commit <hash> --preview
```

## import

Copy a project that was started in an instance to a new git repository on your machine.

```sh
paddock project import <name> [path] [flags]
```

| Flag                | Description                                                                       |
|---------------------|-----------------------------------------------------------------------------------|
| `--branch <branch>` | Import the files in that branch's last commit. Default: the files as they are now |
| `--instance <name>` | The instance that has the project. Default: `paddock`                             |
| `-n`, `--preview`   | List what would be imported, without writing it                                   |
| `-y`, `--yes`       | Import without asking                                                             |
| `--no-input`        | Do not ask anything. Fail if confirmation is needed                               |
| `--json`            | Print the outcome as JSON                                                         |

`[path]` is where the new repository goes. Default: a folder with the project's name in the current directory. `import`
never overwrites files: the path must not exist, or be an empty folder.

Uncommitted and new files are imported too, but not those specified in a `.gitignore`, unless they are tracked. The
project need not have commits, or be a git repository. The contents of submodules, and of repositories inside the
project, are not imported. Files that a git filter such as Git LFS manages may be imported as git stores them, such as
LFS pointers. The git history is not copied. `import` runs `git init` but commits nothing, so you need to commit the
files yourself.

`import` lists the files, with [those that could run code](/paddock/guides/reviewing/#files-that-need-a-closer-look)
first, then asks you to confirm. Reviewing changes is not possible via `import`.

To move the imported project to be a paddock managed project, commit the files on your machine, then [`reset`](#reset)
the project. Until then, `review`, `pull`, `push` and `status` fail in the new repository.

```sh
# See what will be imported, then confirm to copy it to ./my-app
paddock project import my-app

# Import what was committed to main to another folder, without being asked
paddock project import my-app ~/code/app --branch main --yes
```

## reset

Discard a project's work in its instance, and make it match a branch on your machine.

```sh
paddock project reset [path] [flags]
```

| Flag                | Description                                                         |
|---------------------|---------------------------------------------------------------------|
| `--branch <branch>` | The branch on your local machine to match. Default: the current one |
| `--instance <name>` | The instance that has the project. Default: `paddock`               |
| `-n`, `--preview`   | Print what would be lost, without changing anything                 |
| `-y`, `--yes`       | Reset without asking                                                |
| `--no-input`        | Do not ask anything. Fail if confirmation is needed                 |
| `--json`            | Print the outcome as JSON                                           |

In the instance, `reset` checks out the branch at your local machines commit, and deletes uncommitted changes and new
files. These cannot be recovered. Commits that the instance's branch loses are kept in the instance, under
`refs/paddock/backup/`. Ignored files, other branches and stashes are left alone.

`reset` shows what will be lost, then asks you to confirm. If nothing would be lost, it needs no confirmation.

Work that you accepted but have not merged into the branch counts as new again: if it comes back, `review` shows it.

```sh
# See what will be lost, then confirm to go back to the current branch
paddock project reset

# Go back to main without being asked
paddock project reset --branch main --yes
```

## list

List the projects in an instance, one per line, each with the branch that is checked out in the instance. On a terminal, they are shown under a header; piped output has no header.

```sh
paddock project list [flags]
```

| Flag                | Description                                             |
|---------------------|---------------------------------------------------------|
| `--instance <name>` | The instance whose projects to list. Default: `paddock` |
| `--json`            | Print the projects as JSON                              |

Instead of a branch, a project shows `(detached)` if a commit is checked out without one, or `(unknown)` if its git
repository cannot be read.

```sh
# List the projects of the instance named "dev"
paddock project list --instance dev

# Print the branch that the project named "my-app" is on
paddock project list --json | jq -r '.projects[] | select(.name == "my-app").branch'
```

## remove

Delete a project's folder in the instance, with all work in it.

```sh
paddock project remove [name] [flags]
```

| Flag                | Description                                           |
|---------------------|-------------------------------------------------------|
| `--instance <name>` | The instance that has the project. Default: `paddock` |
| `-n`, `--preview`   | Print what would be deleted, without deleting it      |
| `-y`, `--yes`       | Remove without asking                                 |
| `--no-input`        | Do not ask anything. Fail if confirmation is needed   |
| `--json`            | Print the outcome as JSON                             |

Like `import`, but unlike the other commands, `remove` takes the project's name, not a path. Without one, that is the
project that the current repository was added as.

This cannot be undone. `remove` shows what will be deleted, including how much work exists only in the instance, then
asks you to confirm. Your repository keeps all of its files, branches and commits. If you run `remove` inside it, the
refs that `add` made under `refs/paddock/` are deleted too.

```sh
# See what will be deleted, then confirm to remove the current repository's project
paddock project remove

# Remove "my-app" from the instance named "dev" without being asked
paddock project remove my-app --instance dev --yes
```
