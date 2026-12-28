# Collecting Your Claude Usage
This page is for anyone who uses [Claude Code](https://code.claude.com/docs) with a Claude subscription and wants a record of what their weekly allowance was used for. By the end, a small program on your machine will be writing that record to a folder of your own.

Overwatch doesn't show these figures yet. A Usage page is planned that sets them beside the steps you finished. It is worth starting the record before then, because Claude Code can say how much of the allowance is used now, but not how much was used last Tuesday.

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

To stop collecting, delete the folder.

### Without the Plugin
If you [copied the hook by hand](sessions.md#without-the-plugin), copy the collector beside it. The hook looks for its own name with `usage` in place of `sessions`:

```bash
cp plugin/claude-usage.py ~/.claude/hooks/overwatch-usage.py
```

Name private folders in front of the command of the `Stop` hook in `~/.claude/settings.json`: `OVERWATCH_USAGE_PRIVATE=~/work:~/clients ~/.claude/hooks/overwatch-sessions.py`.

## When Something Is Wrong
- **The folder stays empty:** the hook isn't running or is an older copy. Type `/hooks` in a session to see whether Claude Code has loaded it.
- **`failed` says there was no weekly figure:** `/usage` isn't made for scripts, so an update of Claude Code can change what it says. The tokens are still counted. [Open an issue](https://github.com/adegoodyer/overwatch/issues) with your version of Claude Code.
- **`failed` says `FileNotFoundError`:** the collector couldn't find the `claude` command. It looks on your `PATH` and in `~/.local/bin`.
- **The percentage is higher than your sessions explain:** it covers your whole account, including claude.ai and other machines, while the tokens are only this machine's.
