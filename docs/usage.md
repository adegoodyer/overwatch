# Showing What Your Claude Usage Bought
This page is for anyone who uses [Claude Code](https://code.claude.com/docs) with a Claude subscription and wants to know what their weekly allowance was used for. By the end, a small program on your machine will be recording it in a folder of your own and Overwatch will have a **Usage** page that sets it beside the steps you finished.

It is worth starting the record early, because Claude Code can say how much of the allowance is used now, but not how much was used last Tuesday.

## How It Works
A Claude subscription has a **weekly allowance**. Claude Code shows how much of it you have used as a percentage when you type `/usage`.

The **collector**, [`plugin/claude-usage.py`](../plugin/claude-usage.py), is a Python script with no dependencies. The hook that [shows your sessions](sessions.md) starts it in the background when Claude finishes a turn, at most every 15 minutes. It does two things:

1. **It asks Claude Code for the percentage**, by running `claude -p "/usage"`. This uses none of your allowance.
2. **It adds up the tokens of each request** from Claude Code's transcripts, the files in `~/.claude/projects` that hold your conversations. Tokens are the pieces of text a model reads and writes. They are what uses the allowance up.

The first run reads the last 35 days, which can take about 20 seconds with a few gigabytes of transcripts. After that it reads only what is new.

## What It Records
The collector writes these files to `~/.local/state/overwatch/usage`, which only you can read:

| File | What is in it |
| ---- | ------------- |
| `readings.json` | the percentage used and when the week resets, at each run. Also the last time Claude Code's answer couldn't be read |
| `2026-01-31.json`, one for each day | the tokens by hour, session, folder, model and effort. Days run from midnight to midnight UTC |
| `chats.json` | each session's name and how much context it carries, which is what Claude reads again on every turn |

The text of a conversation is never written there and nothing is sent anywhere. Days older than 35 days are deleted. A second folder beside it, `usage-collector`, holds the collector's own notes, such as how far it has read each transcript. Don't give that one to Overwatch, because it lists the transcripts by name.

## Setting It Up
You need the `overwatch-sessions` plugin from [Showing Your Claude Code Sessions](sessions.md#setting-it-up), in a version that has the collector.

1. If the usage of some folders should have no name, set that first. What sessions there use is still counted, but without the folder or the session's name. Put `:` between folders:

   ```bash
   echo '{"private_folders": "~/work:~/clients"}' | claude plugin configure overwatch-sessions@overwatch --values-stdin
   ```

   The folders you [leave out of Sessions](sessions.md#leaving-folders-out) are treated this way already.

2. Make the folder. The hook starts the collector only when it exists:

   ```bash
   mkdir -p -m 700 ~/.local/state/overwatch/usage
   ```

3. Send a message in any session and wait about half a minute after Claude has answered. Then look at the last reading:

   ```bash
   tail -c 300 ~/.local/state/overwatch/usage/readings.json
   ```

   The number after `"week"` should be the one `/usage` shows for the current week and `"failed"` should be `null`.

4. Give Overwatch the folder. In a `compose.yaml` that runs its container, mount the folder read-only and name it in `OVERWATCH_USAGE_DIR`:

   ```yaml
   services:
     overwatch:
       environment:
         OVERWATCH_USAGE_DIR: /run/usage
       volumes:
         - ~/.local/state/overwatch/usage:/run/usage:ro
   ```

   Set `OVERWATCH_STATE_DIR` as well ([Settings](../README.md#settings)). Overwatch saves each week there and keeps it for a year, while the collector's own files only go back 35 days.

5. Start the container again and open **Usage** in the menu.

To stop collecting, delete the folder.

### Without the Plugin
If you [copied the hook by hand](sessions.md#without-the-plugin), copy the collector beside it. The hook looks for its own name with `usage` in place of `sessions`:

```bash
cp plugin/claude-usage.py ~/.claude/hooks/overwatch-usage.py
```

Name private folders in front of the command of the `Stop` hook in `~/.claude/settings.json`: `OVERWATCH_USAGE_PRIVATE=~/work:~/clients ~/.claude/hooks/overwatch-sessions.py`.

## Reading the Page
A week on this page runs from one reset of the allowance to the next, not from Monday.

**What each phase cost** shares the week's percentage out between the phases of your roadmaps. A phase is a group of steps in a project's roadmap. The shares are estimates, worked out like this:

- **How large a share is:** each request is weighed by its tokens at the public price of its model. What the allowance fell by in a day is shared out between that day's requests by weight. The prices are only used to compare requests, so no money is shown.
- **Which project it belongs to:** the one whose folder the session ran in or, when that folder holds several projects, the one whose files it last changed or read.
- **Which phase it belongs to:** the phase of the next step you finished in that project. Until you finish one, the usage is under **Since the last step**. After 7 days without one it becomes **No step finished**. The figures of the last few days therefore move when you tick a step.

Two rows are not projects. **Other** is usage in private folders or in no project Overwatch reads. **Elsewhere** is what the allowance fell by on days when nothing ran on this machine, such as when you used claude.ai.

**When you use a limit reset**, a refill of your allowance that Anthropic sometimes gives out, the percentage drops but the week still ends on the same day. The line in the chart goes back up and the even pace starts again from there. What you used before the reset still counts in the breakdown, so a week's total can pass 100%. Up to 15 minutes of use around the reset can be missed, because Overwatch only sees the percentage when the collector runs.

**What fits before the reset** takes what a project's finished steps used on average and multiplies it by the steps left in its next phase. A project is listed once it has 5 finished steps on record.

**Heavy chats** are the five that used the most. Claude reads a chat's whole context again on every turn, so a long chat costs more for the same question. One that is still running with more than 200,000 tokens of context is marked **start a fresh chat**. This needs the [Sessions page](sessions.md), which knows what is running.

## When Something Is Wrong
- **There is no Usage in the menu:** `OVERWATCH_USAGE_DIR` isn't set.
- **The page says it can't read the folder:** the folder isn't mounted, or Overwatch runs as a user that may not read it.
- **The folder stays empty:** the hook isn't running or is an older copy. Type `/hooks` in a session to see whether Claude Code has loaded it.
- **`failed` says there was no weekly figure:** `/usage` isn't made for scripts, so an update of Claude Code can change what it says. The tokens are still counted. [Open an issue](https://github.com/adegoodyer/overwatch/issues) with your version of Claude Code.
- **`failed` says `FileNotFoundError`:** the collector couldn't find the `claude` command. It looks on your `PATH` and in `~/.local/bin`.
- **The percentage is higher than your sessions explain:** it covers your whole account, including claude.ai and other machines, while the tokens are only this machine's.
