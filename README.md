# rexxar-jobhunter

Stop checking dozens of career pages. Rexxar Jobhunter watches the job boards of the companies that interest you and puts the new roles that fit you at the top of one list. You run it on your own computer, so your search stays yours.

## Features

### Read the best new Jobs first

Write your own Rules: require remote work, exclude managers, give points for a listed salary or "senior" in the title. The Inbox shows each new Job with its Score, best first. When you finish, select "I'm done for now". Next time, you see only what is new.

![The Inbox: a list of Jobs with their Scores, and the selected Job in a reading pane.](.github/screenshots/inbox.png)

### Know why a Job is there

Each Job shows which Rules matched and what each one added. The posting is formatted and folded, so you can decide quickly and open the rest if you want it. Keep a Job on your Shortlist, or mark it "Not for me".

![A Job page with "Why this Score" above the formatted job description.](.github/screenshots/job.png)

### Triage on your phone

The same list and Jobs fit a narrow screen. See [Use it from a phone](docs/operations.md#use-it-from-a-phone).

![Two phone screens: the Inbox as cards, and one Job with its decision buttons.](.github/screenshots/phone.png)

### Start with companies already there

A new server starts with approximately 260 companies. Add the companies that you want, and disable the ones that you do not want. See [Job boards](docs/job-boards.md).

![The Companies screen, with a form to add a job board and the status of each Poll.](.github/screenshots/companies.png)

### Add more if you want it

All of these are optional and off by default:

- [Embeddings](docs/configuration.md#turn-on-embeddings): "Similar Jobs" and groups of similar Jobs. The model runs on your computer.
- [Assessment](docs/assessment.md): an LLM compares a Job with your Goals and quotes the Red Flags from the posting.
- [MCP](docs/operations.md#connect-an-ai-client-mcp): ask your AI client about your job data.
- [Telemetry](docs/telemetry.md): a view of the health and the traces of the server, and OpenTelemetry signals for your own collector.

## Quickstart

You need a computer with Linux or macOS and a terminal. For Windows or Docker, see [Run with Docker Compose](docs/operations.md#run-with-docker-compose).

### 1. Install

Download the installer, read it, then run it:

```sh
curl -fsSLO https://github.com/TheJokersThief/rexxar-jobhunter/releases/latest/download/install.sh
less install.sh
sh install.sh
```

Or run it in one line:

```sh
curl -fsSL https://github.com/TheJokersThief/rexxar-jobhunter/releases/latest/download/install.sh | sh
```

The installer puts the program in `~/.local/bin`. It asks if you want the `rexxar-setup` skill for Claude Code or Codex. It does not use `sudo`.

### 2. Start the server

```sh
~/.local/bin/rexxar-server -db ~/.local/share/rexxar/rexxar.db
```

Keep this terminal open. Open <http://127.0.0.1:8080>.

### 3. Configure it

**The quick way:** if you said yes to the skill, open Claude Code or Codex and type:

```text
Use the rexxar-setup skill to set up Rexxar jobhunter.
```

It asks you about the job that you want and sets up the server for you.

**By hand:** do this soon after the first start, because the Inbox shows only the Jobs that arrive after you save your Rules.

1. Select **Rule Sets**, then **Create a Rule Set**.
2. Enter a name.
3. Select **Add Rule**. For a first Rule, keep the mode `weight` and the type `title`, and enter words from the job titles that you want.
4. Select **Save**.

See [Rules](docs/rules.md) for more Rules.

### 4. Read your Inbox

Select **Inbox**. The Jobs with the highest Score are first. The first Jobs arrive in some minutes; reload the page to see them. When you finish, select **I'm done for now**.

## Links

- [Get started](docs/getting-started.md): the full tutorial.
- [Rules](docs/rules.md)
- [Configuration](docs/configuration.md)
- [Job boards](docs/job-boards.md)
- [Assessment](docs/assessment.md)
- [Telemetry](docs/telemetry.md)
- [Operations](docs/operations.md): installation, phone access, backups, logs and MCP.
- [Contributing](CONTRIBUTING.md)
- [Licence](LICENSE)
