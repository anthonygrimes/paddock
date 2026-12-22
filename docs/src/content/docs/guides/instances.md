---
title: Instances and templates
description: Run more than one VM, see what is in the default one, and use your own Lima template.
---

An instance is a Lima VM that paddock manages. Commands use the one named `paddock` unless you name another.

## Run more than one

Give a name to any `paddock instance` command that acts on one instance:

```sh
paddock instance create dev
paddock instance start dev
paddock instance connect dev
```

For `paddock project` commands, use `--instance`:

```sh
paddock project add --instance dev
```

Names are up to 30 lowercase letters and digits, with single hyphens between them. They cannot start with `paddock-`. To see all of your instances, run `paddock instance list`.

In `limactl`, the VM of an instance named `dev` is called `paddock-dev`.

## What is in the VM

The built-in template is a Debian 13 VM with 4 CPUs, 8 GiB of memory and a disk that can grow to 40 GiB. The first start installs:

- git, Python, Node.js LTS and Go
- Java LTS (Eclipse Temurin), Maven and Gradle
- Docker, with Buildx and Compose
- Chromium and ChromeDriver
- Claude Code and OpenCode

If that fails, `start` fails but leaves the VM running. Stop it and start it to try again.

## Run headless browser tests

Puppeteer, Karma and Selenium use the Chromium that is installed in the VM. Run it headless, because the VM has no display. For Puppeteer and Karma, the built-in template sets `PUPPETEER_EXECUTABLE_PATH`, `PUPPETEER_SKIP_DOWNLOAD` and `CHROME_BIN`.

Playwright needs its own build of Chromium. Install it from your project in the VM:

```sh
npx playwright install chromium
```

The system libraries that it needs are already installed.

## How it is kept apart

The built-in template sets up the VM so that:

- none of your Mac's folders are mounted in it
- ports that it listens on are not opened on your Mac
- your SSH keys and SSH agent are not shared with it
- your Mac's proxy settings are not copied to it

The VM does have internet access. In the VM, commits are made as `paddock`: your own git identity is never copied there.

## Use your own template

To change the resources or tools, pass a [Lima template](https://lima-vm.io/docs/templates/):

```sh
paddock instance create --template ./my-paddock.yaml
```

The [built-in template](https://github.com/anthonygrimes/paddock/blob/main/internal/cli/instance/paddock.yaml) is a good starting point. Copy it and change `cpus`, `memory`, `disk` or the `provision` script.

:::caution
Your template replaces the built-in one entirely, including the settings that keep the VM apart from your Mac. Keep those unless you mean to change them.
:::

## Replace or delete an instance

To replace an instance with a fresh one:

```sh
paddock instance create --overwrite
```

To delete it:

```sh
paddock instance destroy
```

Both delete the VM's disk and all data in it, which cannot be undone. They show what will be deleted, then ask you to type the instance's name.

For every flag, see the [`paddock instance` reference](/paddock/reference/instance/).
