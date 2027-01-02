---
title: Creating an instance
description: How to choose what is in a paddock instance, and how to save your choices.
---

`paddock instance create` asks what you want in the instance, a page at a time.

![Filling in the pages of paddock instance create, saving the answers as a preset and creating a second instance from it](/paddock/create.gif)

| Key | What it does |
| --- | --- |
| <kbd>Enter</kbd> | Go on to the next question |
| <kbd>Shift</kbd>+<kbd>Tab</kbd> | Go back |
| <kbd>↑</kbd> <kbd>↓</kbd> | Move between the questions on a page, or through a list |
| <kbd>Space</kbd> | Select a tool, or take it out |
| <kbd>Ctrl</kbd>+<kbd>C</kbd> | Stop, without creating anything |

## Size

| Question | Suggested | Limits |
| --- | --- | --- |
| CPUs | 4 | Up to as many as your machine has |
| Memory | 8 GiB | Less than your machine has |
| Disk | 40 GiB | At least 10 GiB. The file on your machine only takes up what the instance uses |

On a smaller machine, paddock suggests less.

## Tools

| Page | Tool | Version |
| --- | --- | --- |
| Languages | Node.js | Latest LTS |
| | Python | Latest |
| | Go | Latest |
| | Java (Eclipse Temurin) | Current LTS |
| Build tools | Maven | 3.10.3 |
| | Gradle | 9.9.4 |
| AI tooling | Claude Code | Latest |
| | OpenCode | Latest |
| | Codex | Latest |
| | Pi | Latest |
| | Antigravity CLI | Latest |
| Containers and browsers | Docker | 29.10.2 |
| | Chromium | Debian's latest |

Maven and Gradle need Java, so the build tools page only appears if you select Java. Every instance also has git.

Nothing is installed until the instance first starts. "Latest" is what is newest at that moment, leaving out releases that are less than a day old. It does not change by itself afterwards.

### Changing tools later

[mise](https://mise.jdx.dev) installs everything but Docker and Chromium, which come from Debian packages. Use it inside the instance to update those tools or to add others:

```sh
paddock instance connect

mise upgrade       # update the tools that are set to the latest version
mise use -g rust   # add one that paddock does not offer
```

If a project has a `mise.toml`, its tools are used inside that project.

## Presets

On the last page you can give your answers a name, which saves them as a preset. Use it to create more instances like this one without any questions:

```sh
paddock instance create --preset web
paddock instance create dev --preset web
```

See [paddock preset](/paddock/reference/preset/) for how to list, print and delete them.

## Your own Lima template

For anything that the form does not offer, write a [Lima template](https://lima-vm.io/docs/templates/) and pass it instead. Nothing is asked then.

```sh
paddock instance create --template ./my-paddock.yaml
```

:::caution
paddock's own templates keep the instance away from your machine: no folders are shared, no ports are open and your SSH agent is not forwarded. Your own template has to see to that itself.
:::
