---
title: Installation
description: What paddock needs, and how to install it with Homebrew or from source.
---

## Requirements

- A Mac with Apple Silicon, running macOS 13.0 or later
- [Lima](https://lima-vm.io) 2.3.0 or later
- [git](https://git-scm.com) 2.46.0 or later
- `ssh` and `ssh-keygen`, which come with macOS

The default VM uses 8 GiB of memory, and its disk can grow to 40 GiB. To use less, [provide your own template](/paddock/guides/instances/#use-your-own-template).

## Install with Homebrew

```sh
brew tap anthonygrimes/tap
brew trust --formula anthonygrimes/tap/paddock
brew install paddock
```

## Install from source

You need [Go](https://go.dev) 1.27 or later. In a clone of [the repository](https://github.com/anthonygrimes/paddock), run:

```sh
go install .
```

This puts `paddock` in `$(go env GOPATH)/bin`. Make sure that folder is on your `PATH`.

## Check your Mac

```sh
paddock doctor
```

`doctor` checks the requirements and says how to fix what is missing. It changes nothing and makes no network requests. See [what it checks](/paddock/reference/other-commands/#doctor).

## Set up shell completion

This is optional. For zsh with Homebrew, run this once, then open a new shell:

```sh
paddock completion zsh > $(brew --prefix)/share/zsh/site-functions/_paddock
```

For another shell, follow the instructions in its help, such as `paddock completion fish --help`.

Next, follow the [quick start](/paddock/start/quick-start/).
