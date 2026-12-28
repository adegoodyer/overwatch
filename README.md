# Overwatch

[![CI](https://github.com/adegoodyer/overwatch/actions/workflows/ci.yml/badge.svg)](https://github.com/adegoodyer/overwatch/actions/workflows/ci.yml)
[![Vulnerabilities](https://github.com/adegoodyer/overwatch/actions/workflows/vulnerabilities.yml/badge.svg)](https://github.com/adegoodyer/overwatch/actions/workflows/vulnerabilities.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/adegoodyer/overwatch)](go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/adegoodyer/overwatch.svg)](https://pkg.go.dev/github.com/adegoodyer/overwatch)
[![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue)](LICENSE)

**A live board for projects you build with [Claude Code](https://claude.com/product/claude-code).** Claude Code is Anthropic's coding agent. When it works from a written plan, that plan is a set of Markdown files in your repo, such as a roadmap and a specification. Overwatch turns those files into one board across all your repos and updates it as Claude edits them. It also shows which of your running Claude Code sessions needs you next and lets you answer it.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/tour-dark.gif">
  <img alt="A tour of Overwatch on an example repo: the home page, a session asking for a permission that is allowed on the page, a question answered, the projects, a roadmap step ticked in a worktree and shown at once, the change itself and the project's map" src="docs/images/tour-light.gif">
</picture>

*A tour with an example repo and made-up sessions, in about half a minute.*

Overwatch is for anyone with more than one session or project going at once, when it's hard to remember what each one is doing and which is waiting for you. It runs on your own machine, reads your repos without ever changing them and needs no account or API key. The board also works without Claude Code, because it only needs the Markdown files.

- [Features](#features)
- [How It Works](#how-it-works)
- [Installing](#installing)
  - [What You Need](#what-you-need)
  - [Trying It on an Example](#trying-it-on-an-example)
  - [Running It on Your Own Repos](#running-it-on-your-own-repos)
  - [Adding Your Claude Code Sessions](#adding-your-claude-code-sessions)
  - [Without Docker](#without-docker)
- [Configuring](#configuring)
  - [Your Repos and Docs](#your-repos-and-docs)
  - [Settings](#settings)
  - [Keeping Stars and Activity](#keeping-stars-and-activity)
- [Using the Board](#using-the-board)
- [Using the Command Line](#using-the-command-line)
- [Getting Claude to Keep the Plan Up to Date](#getting-claude-to-keep-the-plan-up-to-date)
- [Security](#security)
- [More Documentation](#more-documentation)
- [Contributing](#contributing)
- [Licence](#licence)

## Features
### See Every Session on One Timeline
Run several Claude Code sessions at once and the Sessions page shows what each has been doing. Every session has a row: blue is when it worked, orange is when it waited for you and a thin line is when it had nothing to do.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/timeline-dark.png">
  <img alt="The timeline on the Sessions page: five sessions, each with its name, its project and step, a bar of blue and orange blocks over the last four hours and what it is doing now, such as waiting for permission or one task still running" src="docs/images/timeline-light.png">
</picture>

- **Who needs you next** is at the top, with what it wants and how long it has waited
- **What each one is working on** is under its name: the project and the roadmap step
- **Where your time goes** shows in the orange: a row full of it is a session that keeps stopping for you
- **The last 1, 4 or 12 hours** are a click away, and the rows move by themselves as the sessions do
- **Background tasks count as working**, so a session that has finished its turn but still has one running doesn't look done

### Know What's Waiting for You
The home page gathers everything that only you can move forward, from every project, starting with the earliest unfinished phase of the ones you are working on: steps only you can do, unanswered questions, finished phases to check, proposed decisions and work left unmerged. Beside it is what got done since you last looked.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/home-dark.png">
  <img alt="The home page: a list of what waits for you, each marked Do, Decide, Check, Review, Merge or Tidy, and beside it the steps done in each project since the last visit" src="docs/images/home-light.png">
</picture>

### Answer Claude Code Sessions in One Place
When a session asks for a permission or has a question, a card opens over the timeline with the whole command or question and the buttons to answer it. You no longer have to look through your windows for the one that stopped. This needs a small [Claude Code plugin](#adding-your-claude-code-sessions).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/sessions-dark.png">
  <img alt="The Sessions page: a timeline with a row for each session, and over it a card for a session that wants to run a command, with the command, what it is for and the buttons Allow once and Deny" src="docs/images/sessions-light.png">
</picture>

### Follow Every Project's Progress
Projects shows how far each plan has got, which phase it's in and what the next step is.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/overview-dark.png">
  <img alt="The Projects page: a row per project with its status, current phase, steps done, criteria met, decision records, open questions and warnings" src="docs/images/overview-light.png">
</picture>

Each project has a page of its own with its docs rendered, its phases and steps and anything that looks wrong in its files.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/project-dark.png">
  <img alt="A project's page: a tab for each doc, then what is being worked on, the steps done, the acceptance tests ticked and the latest release, above the roadmap's phases with each step's state" src="docs/images/project-light.png">
</picture>

### See Work Before It's Merged
Overwatch reads every worktree as well as the main checkout. A worktree is an extra checkout of a repo, which lets several sessions work on different branches at once. When Claude ticks a step on a branch, the board shows it within a second. You can also open any doc to see what the branch changed in it.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/changes-dark.png">
  <img alt="The changes a worktree makes to a roadmap: two steps whose empty box became a tick with a date" src="docs/images/changes-light.png">
</picture>

### Know What Comes Next
The map draws a project's steps and what each one waits for. In this recording, the line at the top is a row being saved in the roadmap file, and the map follows it.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/map-dark.gif">
  <img alt="A project's map while its roadmap is edited: a step is ticked in the file, turns to done on the map and the steps that waited for it stop being blocked" src="docs/images/map-light.gif">
</picture>

### And Also
- **Search:** press Ctrl+K anywhere to find a doc, step or criterion in any project
- **Your steps:** one list of every step that only you can do, split into those you can start now and those that still wait for something
- **Activity:** a history of what changed, written as "step 1.4 done" and not as file names
- **[Checks](docs/checks.md):** warnings when a project's docs disagree, such as a step that needs one that doesn't exist
- **[Board sync](docs/board-sync.md):** sends a project's steps to a kanban board in another app and keeps them up to date
- **Light and dark themes**, and pages that work on a phone

## How It Works
1. **Your plans stay in your repos.** You and Claude write them as ordinary Markdown: a roadmap, a specification, acceptance tests and decision records. Every file is optional.
2. **Overwatch reads them.** A config file says where your repos are and what the files are called. The repos are mounted read-only in its container.
3. **It watches for changes.** Saving a file updates the pages you have open, with no reload.
4. **A plugin reports your sessions**, if you install it. It writes a small file per session, which Overwatch reads.

There is no database. The board is built from your files each time it starts, so nothing on it can differ from what is in your repos.

## Installing
### What You Need
- **Linux**, or Windows with WSL 2, the Linux system that Windows can run
- **Docker**, or the [program by itself](#without-docker)
- **Git repos** with plans in Markdown. [How Overwatch Reads Your Docs](docs/doc-layout.md) shows what it can read, with examples to copy

**macOS isn't supported at the moment**, so there is no download for it. Overwatch is built and tested only on Linux, and two parts of it rely on that. Docker on a Mac runs containers in a virtual machine, where the file events that make the board live can get lost. The [sessions plugin](docs/sessions.md) also counts a session's background tasks through `/proc`, which macOS doesn't have, so a session that is still working could look finished. If you'd like macOS support, [open an issue](https://github.com/adegoodyer/overwatch/issues).

### Trying It on an Example
This repository has an example repo with made-up projects and a worktree. These commands copy it to `/tmp/overwatch-example` and start Overwatch on it:

```bash
git clone https://github.com/adegoodyer/overwatch
cd overwatch
examples/make-repo.sh /tmp/overwatch-example

docker run --rm -p 127.0.0.1:8686:8080 --user "$(id -u):$(id -g)" --read-only --cap-drop ALL \
  -v /tmp/overwatch-example:/tmp/overwatch-example:ro -e OVERWATCH_CONFIG=/tmp/overwatch-example/overwatch.yaml \
  ghcr.io/adegoodyer/overwatch:0.13.1

cd -
```

Open http://127.0.0.1:8686. To see it update, tick a step in one of the example's files, such as `/tmp/overwatch-example/apps/wallboard/docs/03-roadmap.md`, while the page is open. Ctrl+C in the terminal stops it.

### Running It on Your Own Repos
1. Make a folder for the config and let `overwatch init` write a first one. It looks at your repo for plans, and at the column names and marks they use. Put your repo's path in the third line:

   ```bash
   mkdir -p ~/overwatch
   cd ~/overwatch
   repo=/home/you/src/shop
   docker run --rm -v "$repo:$repo:ro" --user "$(id -u):$(id -g)" ghcr.io/adegoodyer/overwatch:0.13.1 init "$repo" > overwatch.yaml
   ```

2. Read `overwatch.yaml` through and correct anything it got wrong. It finds files by their names, so it can miss one with an unusual name. [Your Repos and Docs](#your-repos-and-docs) explains the file.

3. Copy [examples/compose.yaml](examples/compose.yaml) into the same folder. Under `volumes`, put your repo's path in place of `/home/you/src/example`, on both sides of the colon. Set `user` to what `id -u` and `id -g` print.

4. Start it, then list what it read:

   ```bash
   docker compose up -d
   docker compose exec overwatch /overwatch check
   ```

   Each line starts with `ok`, `warning` or `problem`. The lines for your projects say how many steps it found. When something is missing, the line says why and which setting to change.

5. Open http://127.0.0.1:8686.

A repo has to be mounted at the same path as on your machine, because each worktree refers to its repo by that path. A worktree outside the repo's folder needs a line of its own under `volumes`, and `check` names any that is missing.

### Adding Your Claude Code Sessions
The Sessions page needs a Claude Code plugin. Install it in a terminal:

```bash
claude plugin install overwatch-sessions --marketplace adegoodyer/overwatch
```

Then follow [Showing Your Claude Code Sessions](docs/sessions.md#setting-it-up) to give Overwatch the folder that the plugin writes to. The list of sessions works for Claude Code in VS Code and in a terminal. Answering prompts and opening a chat from the page work only with VS Code at the moment. Answering is off until you [turn it on](docs/sessions.md#answering-permission-prompts-and-questions).

### Without Docker
Each [release](https://github.com/adegoodyer/overwatch/releases) has the program for Linux as a `.tar.gz` and as `.deb`, `.rpm` and `.apk` packages, for `amd64` and `arm64`. With it installed, this writes a config and starts the board for this machine only on http://127.0.0.1:8686:

```bash
overwatch init ~/src/shop --out overwatch.yaml
OVERWATCH_CONFIG=overwatch.yaml OVERWATCH_LISTEN=127.0.0.1:8686 overwatch serve
```

To build it yourself you need Go 1.27 or later. [DEVELOPMENT.md](DEVELOPMENT.md) has the steps.

## Configuring
### Your Repos and Docs
`overwatch.yaml` names your repos and says where their plans are. This is the file for a repo with a `ROADMAP.md`, a folder of decision records and a roadmap table whose columns have names of their own:

```yaml
repos:
  - name: shop
    path: /home/you/src/shop
    default_branch: main
    projects: .                   # the repo is one project; apps/* would make each folder in apps a project
    docs:
      adrs: docs/decisions/*.md
      roadmap: ROADMAP.md
    links:
      file: https://github.com/you/shop/blob/main/{path}#L{line}

vocabulary:                       # the words your tables use
  columns:
    done: [State]
    step: [Task]
    needs: [Depends on]
  done: Done
  todo: Todo
```

You don't have to rename your files or change how you write them. A setting you leave out keeps its default, which is `docs/00-data-model.md`, `docs/01-specification.md`, `docs/02-user-acceptance-tests.md`, `docs/03-roadmap.md` and `docs/adr/` in each project. [How Overwatch Reads Your Docs](docs/doc-layout.md) covers every file and [using your own layout](docs/doc-layout.md#using-your-own-layout). [Checks](docs/checks.md#changing-the-checks) shows how to turn a check off.

### Settings
How Overwatch runs is set with environment variables, under `environment` in `compose.yaml`. Only the first is required. A bad value stops it from starting and the message names the variable.

| Variable | Default | Meaning |
| -------- | ------- | ------- |
| `OVERWATCH_CONFIG` | - | the path of `overwatch.yaml`, which names the repos to read - required by `overwatch serve`. Its shape is in [schema/overwatch.schema.json](schema/overwatch.schema.json) and `overwatch check` reports every problem with its line |
| `OVERWATCH_LISTEN` | `:8080` | the address to listen on, inside the container |
| `OVERWATCH_ALLOWED_HOSTS` | `127.0.0.1:*,localhost:*,[::1]:*` | the host names Overwatch answers, as `host:port` with `*` for any port. A host beyond this machine needs `OVERWATCH_TOKEN_FILE` |
| `OVERWATCH_POLL_INTERVAL` | `0` | how often to look for changes, such as `2s`, where file events don't reach the container (Docker Desktop can lose them). `0` uses file events. `overwatch check --events` tells you whether they arrive |
| `OVERWATCH_TOKEN_FILE` | - | a file holding an access token of at least 32 characters (`openssl rand -hex 32`). When it is set, every page asks for the token once per browser |
| `OVERWATCH_URL` | - | the address you open Overwatch at, such as `http://127.0.0.1:8686`, for the links on cards sent by [board sync](docs/board-sync.md) |
| `OVERWATCH_STATE_DIR` | - | a folder Overwatch can write to, where it saves the activity, how long to keep it, the sessions you dismissed, the projects you starred, how the home page is sorted, when you last looked at it and what each week of your Claude allowance was used for. Without it they are lost when it stops |
| `OVERWATCH_PROMPTS_DIR` | - | the folder through which [permission prompts and questions are answered](docs/sessions.md#answering-permission-prompts-and-questions) from the Sessions page. It needs `OVERWATCH_TOKEN_FILE` and `OVERWATCH_SESSIONS_DIR` |
| `OVERWATCH_USAGE_DIR` | - | the folder [the collector](docs/usage.md) writes to. When it is set, Overwatch has a Usage page that shows what your weekly Claude allowance was used for |
| `OVERWATCH_SESSIONS_DIR` | - | the folder [the Claude Code plugin](docs/sessions.md) writes to. When it is set, Overwatch has a Sessions page |

### Keeping Stars and Activity
Your stars, the sessions you dismissed, your last visit and the history on Activity are lost on a restart until you give Overwatch a folder to keep them in. Make one with `mkdir -p -m 700 ~/.local/state/overwatch/data`, then add these lines to `compose.yaml` and run `docker compose up -d` again:

```yaml
    volumes:
      - ${HOME}/.local/state/overwatch/data:/var/lib/overwatch
    environment:
      OVERWATCH_STATE_DIR: /var/lib/overwatch
```

## Using the Board
The menu on the left has these pages:

| Page | What you use it for |
| ---- | ------------------- |
| **Home** | seeing what waits for you, and what happened since you last looked |
| **Sessions** | following and answering your Claude Code sessions. It's in the menu once the [plugin](#adding-your-claude-code-sessions) is set up |
| **Projects** | comparing projects. Click a column's name to sort, and use **Filter and sort** to narrow the list |
| **Roadmaps** | reading one project's roadmap after another |
| **Phases** | every project's phases as a list or a small map, with a button to the full map |
| **Steps** | [your own steps](docs/doc-layout.md#your-own-steps): the ones ready for you and the ones coming up |
| **Worktrees** | what each branch is changing, and whether anyone is working on it |
| **Activity** | what changed and when, with filters |
| **Settings** | text size, notifications, how long to keep the activity and whether starred projects come first |

- **Work down the list on Home.** Each entry leads to the place where you deal with it, and goes once the file is updated:
  - **Do**: a step marked as yours that can start now
  - **Decide**: an open question. One with a note as its answer, such as "after v1.0", counts as put off for later and is folded away
  - **Check**: a phase that is built, with acceptance criteria left that no test covers
  - **Review**: a decision record that is still proposed
  - **Merge**: a worktree nobody has touched for a day
  - **Tidy**: the same, with nothing in it that isn't merged
- **Choose what comes first on Home.** The **Strategy** menu has three:
  - **Finish what's started**: each project's earliest unfinished phase first, starting with the projects you worked on last
  - **Unblock the most**: what the most other steps need, going by the [Needs column](docs/doc-layout.md) of your roadmaps
  - **By kind**: all the steps to do together, then all the decisions and so on

  **Do first** on an entry keeps it at the top in any of them, until it's done or you click it again
- **Star the projects you're working on.** Click the star beside a project's name and it comes first on every page
- **Search with Ctrl+K**, or `/`. The arrow keys choose a result and Enter opens it
- **See what a project has released.** **Releases** on a project's page lists what each version brought and what is waiting for the next one, from its changelog. **Facts** beside it has the table of facts from its README
- **Switch between branches on a project's page.** Beside **Version** are the main checkout and each worktree that changes the project. A doc that a worktree changed has **Changes**, which shows the difference
- **Move around a map** by dragging it, and zoom with the mouse wheel. Click a step to go to it. `C` goes to the current step, `0` shows the whole map and `N` and `P` go through the steps
- **Check the Live button at the top right.** It's green while the page is updating by itself. Click it to see when the last update came

## Using the Command Line
The `overwatch` command sets the board up and checks it. The recording starts with a roadmap whose columns have their own names. `init` writes a config that knows them, `check` lists what was read and `serve` starts the board.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/cli-dark.gif">
  <img alt="A terminal: a roadmap with its own column names, overwatch init writing a config that knows them, overwatch check listing what was read and overwatch serve starting the board" src="docs/images/cli-light.gif">
</picture>

| Command | What it does |
| ------- | ------------ |
| `overwatch init <repo>...` | looks at one or more repos and prints an `overwatch.yaml` for them. `--out <file>` writes it to a file instead, but never over one that exists |
| `overwatch check [overwatch.yaml]` | checks the settings and the config, then lists what it read from each project and what it couldn't. It exits with 1 when something is a problem |
| `overwatch check --events` | also waits for you to save a doc, to show whether file changes reach Overwatch |
| `overwatch serve` | starts the board |
| `overwatch version` | prints the release |
| `overwatch healthcheck` | exits with 0 when the board on this machine answers. The container uses it |
| `overwatch completion <shell>` | prints tab completion for your shell |

`overwatch <command> --help` lists the options. In the container, the program is `/overwatch`:

```bash
docker compose exec overwatch /overwatch check --events
```

## Getting Claude to Keep the Plan Up to Date
Overwatch shows what is in the files, so Claude has to update them as it works. You ask for that in your repo's `CLAUDE.md`, the instructions Claude Code reads at the start of every session. This is an example to copy and change:

```markdown
## Planning docs
- each project keeps its plan in `docs/`: `01-specification.md`, `02-user-acceptance-tests.md`, `03-roadmap.md` and a decision record per choice in `docs/adr/`
- tick a roadmap step as soon as it's done, with the date: `| ✅ 2027-01-10 | 1.1 | ...`. Do the same for each acceptance criterion it meets
- mark a step only I can do with **you** in bold
- work on each change in a git worktree of its own
```

## Security
- **this machine only**: publish the port on `127.0.0.1`. Overwatch also answers only the host names in `OVERWATCH_ALLOWED_HOSTS`, so a web page you visit can't read it by pointing a name of its own at your machine (DNS rebinding). Allowing a host beyond this machine requires an access token and Overwatch refuses to start without one. Put TLS in front (a reverse proxy) when you do, so the token never crosses the network in the clear
- **read-only**: Overwatch never writes to your repos and the container runs with a read-only filesystem
- **only your docs**: it opens only the files your config's doc patterns name, inside each repo and never files such as `.env` or keys, whatever the config says
- **no outbound connections** unless you configure a board-sync target
- report a vulnerability privately: see [SECURITY.md](SECURITY.md)

## More Documentation
- [How Overwatch Reads Your Docs](docs/doc-layout.md): the files, tables and words it understands, with examples
- [Showing Your Claude Code Sessions](docs/sessions.md): the plugin, what it records and answering prompts
- [Showing What Your Claude Usage Bought](docs/usage.md): what your weekly allowance was used for, beside the steps you finished
- [Checks](docs/checks.md): what each warning means and how to change them
- [Board Sync](docs/board-sync.md): sending a project's steps to another app
- [Changelog](CHANGELOG.md): what each release added

## Contributing
Ideas, bug reports and pull requests are welcome - see [CONTRIBUTING.md](CONTRIBUTING.md) and [DEVELOPMENT.md](DEVELOPMENT.md) for building and testing.

## Licence
[MIT](LICENSE)

Overwatch is an independent project. It isn't made or endorsed by Anthropic. Claude is a trademark of Anthropic.
