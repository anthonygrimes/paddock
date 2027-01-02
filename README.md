# <img src="docs/public/favicon.svg" alt="" width="32" height="32" align="center"> paddock

---

The quick, secure and easy way to sandbox AI agent work on your machine. Keep your work local, isolated and away from agent mishaps with paddock.

![Complete Paddock Workflow](docs/public/demo.gif)

To get started, see the quick start below or check out our [docs](https://anthonygrimes.github.io/paddock/).

## Install

> [!Note]
> Paddock currently only supports macOS, support for other operating systems is coming soon.

### via Homebrew

```shell
brew tap anthonygrimes/tap
brew trust --formula anthonygrimes/tap/paddock
brew install paddock
```

### via Source

```shell
go install github.com/anthonygrimes/paddock@latest
```

This puts `paddock` in `$(go env GOPATH)/bin`. Run `paddock completion --help` for assistance on how to set up shell
completion if using this method.

## Quick start

### Creating a paddock instance

```shell
paddock doctor # verify your machine is ready to run paddock
paddock instance create
```

This asks how large to make the instance and what to install in it: languages, build tools, coding agents, Docker and
Chromium. Press Enter on each page to accept what is suggested, and save your answers as a preset to skip the questions
next time.

![Filling in the pages of paddock instance create](docs/public/create.gif)

### Starting a paddock instance

```shell
paddock instance start
```

The first start can take several minutes while the tools you chose are installed.

### Adding a project to a paddock instance

From inside a git repository, send the current branch to the instance:

```shell
paddock project add
```

Only committed work is sent, along with the branch's full history.

### Connecting and working in a paddock instance

Open a shell in the paddock instance, make your changes (or let an agent make them) and commit them:

```shell
paddock instance connect
cd ~/projects/<name> # named after your repository's folder from the add step
git commit -am "feat: some awesome changes here guys"
exit # or Ctrl+D
```

Back in the repository on your local machine, review the commits. Accepting them creates the branch `paddock/<branch>`,
which you can then merge:

```shell
paddock project review # shows an interactive review tool
git merge paddock/<branch>
```

### Stopping a paddock instance

```shell
paddock instance stop
```

The instance's disk is kept, so your projects are still there the next time you start it.

## Contributing

[See contributing](https://raw.githubusercontent.com/anthonygrimes/.github/main/.github/CONTRIBUTING.md).

## License

[MIT](https://raw.githubusercontent.com/anthonygrimes/paddock/main/LICENSE)
