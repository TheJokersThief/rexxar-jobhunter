# Get started

This tutorial takes you from nothing to a ranked Inbox.

## Steps

### 1. Install the server

On Linux or macOS:

```sh
curl -fsSLO https://github.com/TheJokersThief/rexxar-jobhunter/releases/latest/download/install.sh
less install.sh
sh install.sh
```

For other ways, see [Install](operations.md#install).

### 2. Start the server

```sh
~/.local/bin/rexxar-server -db ~/.local/share/rexxar/rexxar.db
```

Keep the terminal open. The server collects Jobs only while it runs. To stop it, press Ctrl-C.

Open <http://127.0.0.1:8080>.

### 3. Make a Rule Set

1. Select **Rule Sets**, then **Create a Rule Set**.
2. Enter a name, for example `My search`.
3. Select **Add Rule**. Select the mode `require` and the type `title`. Enter one title word on each line, for example `engineer`.
4. Select **Add Rule**. Keep the mode `weight` and the type `title`. Set the weight to `10` and enter `senior`.
5. Select **Save**.

The first Rule Set is the default. See [Rules](rules.md) for all the Rules and a worked example.

If you have the `rexxar-setup` skill, you can ask Claude Code or Codex to do this step.

### 4. Read the Inbox

Select **Inbox**. The first Jobs arrive in some minutes; reload the page to see them. The Jobs with the highest Score are first.

1. Select a Job to read it. "Why this Score" shows what each Rule found.
2. Select **☆ Shortlist** to keep the Job, or **Not for me** to hide it.
3. Select **Mark applied** when you apply. The Job leaves the Inbox and the Shortlist and shows on the Applied tab.
4. Select **I'm done for now**. These Jobs are not New any more. **Undo** takes this back.

### 5. Choose your Companies

Select **Companies**. Add the ones that you want and disable the ones that you do not want. See [Job boards](job-boards.md).

## Reference

| Screen    | Contents                                                                             |
| --------- | ------------------------------------------------------------------------------------ |
| Inbox     | The New Jobs that are Open and not marked "Not for me", best Score first.            |
| Shortlist | The Jobs that you kept. It also shows Jobs that are Closed or ignored.               |
| Applied   | The Jobs that you applied for. They leave the Inbox and the Shortlist.               |
| All Jobs  | Every Job, with the Rule editor.                                                     |
| Rule Sets | Your saved Rule Sets.                                                                |
| Clusters  | Groups of similar Jobs. Only with [embeddings](configuration.md#turn-on-embeddings). |
| Assess    | Your Goals and the Assessment runs. Only with [Assessment](assessment.md).           |
| Companies | The job boards that the server reads.                                                |
| System    | The state of the work queue. The link is at the bottom of each page.                 |

## How it works

The server reads each job board at intervals (see `-poll-interval` in [Configuration](configuration.md)). A **Poll** that succeeds marks a Job that is no longer on the board as **Closed**. A Poll that fails closes no Job.

The navigation shows the number of Jobs in the Inbox. A Job is New when it arrived after you last selected "I'm done for now" for the Rule Set. Your first Rule Set starts with all Jobs as New. A Rule Set that you make later starts with no New Jobs. Without a saved Rule Set, a Job is New for 3 days.

[`GLOSSARY.md`](../GLOSSARY.md) gives the meaning of each term.
