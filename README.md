# paddock

paddock runs projects in [Lima](https://lima-vm.io) VMs, away from your Mac. You
send a branch to a VM, let a coding agent or anything else work on it there, and
review the commits before they reach your repository.

Read the documentation at <https://anthonygrimes.github.io/paddock/>.

- An **instance** is a VM. Commands act on the one named `paddock` unless you name
  another.
- A **project** is a copy of a git repository, in `~/projects/<name>` in the VM.

## Requirements

Run `paddock doctor` to verify your local machine has all dependencies installed.

## Install

### Homebrew Install

Paddock is published at the `anthonygrimes/tap` homebrew tap. You can run the follow to install paddock via `brew`:

```shell
brew tap anthonygrimes/tap
brew trust --formula anthonygrimes/tap/paddock
brew install paddock
```

### GOPATH/bin Install

Paddock can be installed via source by running the following:

```shell
go install .
```

This puts `paddock` in `$(go env GOPATH)/bin`. Execute `paddock completion --help` for assistance on how to set up shell
completion.

## Quick start

Create a paddock instance and boot it. A default template is provided you may view this
at [internal/cli/instance/paddock.yaml](internal/cli/instance/paddock.yaml).

```sh
paddock doctor
paddock instance create
paddock instance start
```

In a git repository, send the current branch and open a shell in the VM:

```sh
paddock project add
paddock instance connect
```

After you've made commits on the VM branch, review them.

```sh
paddock project review
# Ctrl + D to exit back to your local machine
git merge paddock/<branch>
```

`paddock project push` sends your later commits, `paddock project status` shows what
there is to review and push, and `paddock project reset` discards the VM's work.

`paddock port add 3000` opens port 3000 of the VM at `127.0.0.1:3000` on your machine, until you
run `paddock port remove 3000` or the instance stops.

`paddock project import <name>` copies a project that was started in the VM to a new git
repository on your machine, without its history.

Every command has examples in its `--help`. Those that return data take `--json`,
which prints errors as JSON too.

## Documentation site

The site's source is in [docs](docs). It is built with [Astro](https://astro.build) and deployed to GitHub Pages when
changes to it reach `main`. To work on it locally, with Node.js 22.23.4 or later:

```sh
cd docs
npm ci
npm run dev
```
