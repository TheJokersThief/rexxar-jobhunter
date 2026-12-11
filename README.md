# rexxar-jobhunter

Stop checking dozens of career pages. Rexxar Jobhunter watches the job boards of the companies that interest you and puts the new roles that fit you at the top of one list. You run it on your own computer, so your search stays yours.

The backend is in Go. The frontend is in TypeScript with React.

## Features

### Read the best new Jobs first

Write your own Rules: require remote work, exclude managers, give points for a listed salary or "senior" in the title. The Inbox shows each new Job with its Score, best first. When you finish, select "I'm done for now". Next time, you see only what is new.

![The Inbox: a list of Jobs with their Scores, and the selected Job in a reading pane.](.github/screenshots/inbox.png)

### Know why a Job is there

Each Job shows which Rules matched and what each one added. The posting is formatted and folded, so you can decide quickly and open the rest if you want it. Keep a Job on your Shortlist, or mark it "Not for me".

![A Job page with "Why this Score" above the formatted job description.](.github/screenshots/job.png)

### Triage on your phone

The same list and Jobs fit a narrow screen. To reach your server from a phone, see [Access](#access).

![Two phone screens: the Inbox as cards, and one Job with its decision buttons.](.github/screenshots/phone.png)

### Start with companies already there

A new server starts with approximately 260 companies. Add more with the address of a Greenhouse, Ashby, Lever, Personio, Workable, SmartRecruiters or Teamtailor job board, and disable the ones you do not want. See [Starting Companies](#starting-companies).

![The Companies screen, with a form to add a job board and the status of each Poll.](.github/screenshots/companies.png)

### Add more if you want it

All of these are optional and off by default:

- [Embeddings](#embeddings): "Similar Jobs" and groups of similar Jobs. The model runs on your computer.
- [Assessment](#assessment): an LLM compares a Job with your Goals and quotes the Red Flags from the posting.
- [MCP](#mcp): ask your AI client about your job data.

## Set up

1. Install [mise](https://mise.jdx.dev/getting-started.html).
2. Run `mise trust`, then `mise install`.
3. Run `just setup`.

`mise.toml` pins the versions of all tools.

## Use

| Command      | Result                                                         |
| ------------ | -------------------------------------------------------------- |
| `just dev`   | Starts the backend on port 8080 and the frontend on port 5173. |
| `just build` | Builds all targets with Bazel.                                 |
| `just test`  | Runs all tests with Bazel, and the TypeScript type check.      |
| `just lint`  | Runs the linters.                                              |
| `just fmt`   | Formats the code.                                              |
| `just gen`   | Regenerates code and BUILD files.                              |
| `just check` | Runs all CI checks. Commit your changes first.                 |

The server program also serves the web UI. After `just build`, run `bazel-bin/backend/cmd/server/server_/server` and open <http://127.0.0.1:8080>. Only a Bazel build contains the web UI. A `go build` binary shows a placeholder page.

## Settings

Set these with a flag or an environment variable. A variable overrides its flag. An empty variable has no effect.

| Flag                  | Variable                    | Default          | Contents                                                                       |
| --------------------- | --------------------------- | ---------------- | ------------------------------------------------------------------------------ |
| `-addr`               | `REXXAR_ADDR`               | `127.0.0.1:8080` | The address to listen on.                                                      |
| `-db`                 | `REXXAR_DB`                 | `rexxar.db`      | The path of the SQLite database.                                               |
| `-backup-dir`         | `REXXAR_BACKUP_DIR`         |                  | The directory of the backups. Default: `backups` next to `-db`.                |
| `-backup-keep`        | `REXXAR_BACKUP_KEEP`        | `7`              | The number of backups of each kind to keep. The minimum is 1.                  |
| `-per-host-limit`     | `REXXAR_PER_HOST_LIMIT`     | `1`              | The number of requests to one host at the same time, from 1 to 32.             |
| `-poll-interval`      | `REXXAR_POLL_INTERVAL`      | `6h`             | The poll interval of a Company that has none. The minimum is `1m`.             |
| `-seed-companies`     | `REXXAR_SEED_COMPANIES`     | `true`           | Adds the starting Companies. See [Starting Companies](#starting-companies).    |
| `-embeddings`         | `REXXAR_EMBEDDINGS`         | `false`          | Enables embeddings. See [Embeddings](#embeddings).                             |
| `-model-path`         | `REXXAR_MODEL_PATH`         |                  | The directory of the embedding model.                                          |
| `-cluster-similarity` | `REXXAR_CLUSTER_SIMILARITY` | `0.8`            | The mean similarity that joins Jobs into a cluster, up to 1. Needs embeddings. |
| `-cluster-min-size`   | `REXXAR_CLUSTER_MIN_SIZE`   | `3`              | The smallest number of Jobs in a cluster, from 2. Needs embeddings.            |
| `-llm-provider`       | `REXXAR_LLM_PROVIDER`       |                  | `anthropic`, `openai` or `claude-cli`. See [Assessment](#assessment).          |
| `-llm-model`          | `REXXAR_LLM_MODEL`          |                  | The model of the provider.                                                     |
| `-llm-base-url`       | `REXXAR_LLM_BASE_URL`       |                  | The base URL of the LLM API. Necessary for `openai`.                           |
| `-llm-run-cap`        | `REXXAR_LLM_RUN_CAP`        | `20`             | The largest number of Jobs that one run can have waiting, from 1 to 500.       |
| `-mcp`                | `REXXAR_MCP`                | `false`          | Enables the MCP endpoint. See [MCP](#mcp).                                     |

Write a boolean flag as `-embeddings` or `-embeddings=false`.

### Secrets

Secrets have no flag. Set the variable, or set the variable with `_FILE` added to the path of a file that contains the secret. Do not set the two together. An empty secret is an error.

| Variable              | Contents                 |
| --------------------- | ------------------------ |
| `REXXAR_ACCESS_TOKEN` | The shared access token. |
| `REXXAR_LLM_API_KEY`  | The key of the LLM API.  |

## Inbox and Shortlist

The first page is the **Inbox**. It shows the Open Jobs that are New and not ignored, with the best Score first. The navigation shows their number. A Job is New when it arrived after you last selected "I'm done for now". "Undo" takes this back. Without a saved Rule Set, a Job is New for 3 days.

Select "☆ Shortlist" on a Job to keep it. The **Shortlist** also shows Jobs that are Closed or ignored. **All Jobs** shows every Job, with the Rule editor.

## Starting Companies

A server that has no Companies adds a list of approximately 260 Companies when it starts, so that you have Jobs to see. Their job boards are on Greenhouse, Ashby, Lever, Personio, Workable, SmartRecruiters and Teamtailor. The list is in [`seed.txt`](backend/internal/companyapi/seed.txt), and each release contains it. Disable the Companies that you do not want.

If the server has one Company or more, also a disabled one, it does not add the list. To turn the list off, start the server with `-seed-companies=false` or `REXXAR_SEED_COMPANIES=false`.

The server queues the first Polls over the first 10 minutes. The server sends one request at a time to each job board host (see `-per-host-limit`). Greenhouse and SmartRecruiters need one request for each Job, so the Jobs of those Companies take longer to be complete.

## Workable and SmartRecruiters job boards

Add a Company with the address of its job board, or with the ATS and the slug.

| ATS             | Address                                   | Slug     |
| --------------- | ----------------------------------------- | -------- |
| Workable        | `https://apply.workable.com/<slug>`       | `<slug>` |
| SmartRecruiters | `https://jobs.smartrecruiters.com/<slug>` | `<slug>` |

Workable limits requests strictly, so the server sends at most one request in 5 seconds to it. For SmartRecruiters, the server sends at most two requests in a second.

SmartRecruiters does not say if a name is unknown, so you can add its board only while the board has one Job or more.

The server reads the description of a SmartRecruiters Job only when the Job is new or its entry in the list changed. A change of the description alone does not show. These two systems give no salary that the server reads.

## Teamtailor job boards

A Teamtailor career site is on `<name>.teamtailor.com` or on the domain of the Company. Add it with one of these. The slug is the host name of the site.

| Career site | Address                            | Slug                    |
| ----------- | ---------------------------------- | ----------------------- |
| Teamtailor  | `https://<name>.teamtailor.com`    | `<name>.teamtailor.com` |
| Own domain  | `https://careers.example.com/jobs` | `careers.example.com`   |

On an own domain, the address must be the job list (`/jobs`) or one job.

The server reads the public RSS feed of the site, `/jobs.rss`, and needs no key. Because you choose the host, the server connects only with HTTPS and only to public addresses, also after a redirect. It does not use a proxy for these sites.

If the list changes while the server reads its pages, the Poll fails and closes no Job. The feed gives no salary and no employment type. It gives a Work Mode only for remote and hybrid Jobs.

## Personio job boards

Add a Personio Company with the address of its job board, `https://<slug>.jobs.personio.de` or `https://<slug>.jobs.personio.com`, or with the slug. The server reads the public XML feed on the `.de` domain.

The server asks for the English text. If a posting has no English text, the server takes the posting in the default language of the Company. If that text is also empty, the Job has no description.

The feed does not give a Work Mode, so only the words of the posting give one. The server reads a salary only when it is yearly.

## Embeddings

Embeddings compare Jobs by their text. They add "Similar Jobs" on a Job, the "similar to shortlisted" Rule, and the Clusters screen. They are off by default.

Only this setting turns them on. Start the server with the flag or the variable:

```sh
rexxar-server -embeddings
REXXAR_EMBEDDINGS=true rexxar-server
```

With Docker Compose, add `REXXAR_EMBEDDINGS: "true"` under `environment`.

The first start downloads the model `bge-small-en-v1.5` (about 135 MB) from Hugging Face and checks each file against a fixed checksum. After that, the model runs on your computer, and no Job text leaves it. If the download fails, the server continues to run and tries again later.

The model directory is `models/bge-small-en-v1.5` next to the database. Set `-model-path` to use a different directory. A model directory alone does not turn embeddings on.

If you turn embeddings off again, the vectors stay in the database. A saved "similar to shortlisted" Rule stays, and every Job is unknown to it.

The Clusters screen groups similar Jobs of the default Rule Set's result, at most 5,000 of them. The server computes the groups again each day and when that Rule Set changes, after the waiting Jobs are embedded. Each group shows the words that set it apart.

The server embeds the Jobs in the background. It needs approximately 1 GB of memory. One embedding uses at most 3 processor cores. On an Apple M4 it embeds approximately 9 Jobs each second and uses approximately 2 cores.

The Bazel build makes the fast build. A `go build` binary embeds approximately 15 times slower, unless you set `GOEXPERIMENT=simd`.

## Assessment

An LLM can assess a Job against your Goals. It gives a Fit rating (strong, ok, weak or poor), the work mode, and Red Flags with a quote from the posting. It is off by default. It is on only if you set a provider and a model. When it is off, the server calls no LLM and the web UI does not show it.

For the Anthropic API, you need an API key:

1. Create an API key in the [Claude Console](https://platform.claude.com/).
2. Save the key to a file that is not in Git.
3. Run `chmod 600 /path/to/key`, so that only you can read the file.
4. Set `REXXAR_LLM_API_KEY_FILE` to the path of the file, as in this example.

```sh
REXXAR_LLM_API_KEY_FILE=/path/to/key rexxar-server -llm-provider anthropic -llm-model claude-opus-5-5
```

Use a model that supports structured outputs. For some models, the API can use a different model if the first one refuses a request. Each Assessment shows the model that gave the answer.

For an OpenAI-compatible API, set the base URL. This example uses a local [Ollama](https://ollama.com/) model, and no data leaves your computer:

```sh
rexxar-server -llm-provider openai -llm-model llama3.2 -llm-base-url http://localhost:11434/v1
```

You can also use your own Claude Code sign-in in place of an API key, for personal use. See [Assessment with your own Claude Code](docs/claude-cli.md).

To use it:

1. Open the Assess screen and write your Goals.
2. Assess one Job from its page, or assess the Jobs that pass a Rule Set from the Assess screen.

The work mode of an Assessment replaces the one that the server found from keywords only if the model is at least 80% sure, or if the keywords found none. The job board and your own choice always win.

The server assesses only when you ask. A run does not queue more Jobs while the number of waiting Jobs is at `-llm-run-cap`. It skips Jobs that have a current Assessment.

An Assessment is "out of date" if the model, the prompt, your Goals or the Job changed after the run. If a run fails five times, the Assessment shows the reason and a Retry button.

The server sends only the Job text and your Goals to the provider. Each call costs money at a hosted provider. The Assess screen shows the total number of tokens. There is no monthly limit.

A job posting can contain text that tries to control the model. The server marks the posting as data, gives the model no tools, and removes each Red Flag whose quote is not in the posting. These steps decrease the risk but cannot remove it. Read the posting before you trust an Assessment.

If you turn assessment off again, the waiting runs are removed. The Goals, the Red Flags and the work modes stay in the database.

## MCP

An AI client can use your job data through the [Model Context Protocol](https://modelcontextprotocol.io/). It is off by default. Start the server with the flag or the variable:

```sh
rexxar-server -mcp
```

The endpoint is `http://127.0.0.1:8080/mcp` (Streamable HTTP). For example, in Claude Code:

```sh
claude mcp add --transport http rexxar http://127.0.0.1:8080/mcp
```

If you set an access token, the client must send it as `Authorization: Bearer <token>`. In Claude Code, add `--header "Authorization: Bearer $REXXAR_ACCESS_TOKEN"`.

- **Questions:** `describe_data` gives the tables and the terms. `query` runs one read-only SQL statement, with limits of 1000 rows, 1 MiB and 10 seconds. `list_jobs` gives Jobs with their Scores, which the database does not store.
- **Changes:** the other tools read and change Rule Sets, Goals, Companies, Jobs and the queue. They apply the same checks as the web UI. `assess_job` and `assess_rule_set` spend money at your LLM provider, and `-llm-run-cap` applies to them.

Trend answers have limits. The server does not keep reopen history, Score history or the poll success rate. The first Poll of a Company makes all its Jobs look new on that day.

A job description is text from another person. It can contain instructions that try to make your AI client change your data. Your client can ask you before it uses a tool that makes changes: keep that approval on.

## Access

By default, the server listens on loopback only. To listen on a different address, set `-addr`, for example `-addr 0.0.0.0:8080`.

If you set an access token, every call to the API must send it. The web UI asks for the token and keeps it in the browser. Use printable ASCII characters without spaces, for example the output of `openssl rand -hex 32`.

If you do not set a token, the server trusts the network. Everyone who can reach the address can read and change all data. The server writes a warning at startup.

The server does not use TLS. On a network that you do not trust, put a TLS proxy in front of it.

## Run a release

Each GitHub release has the server program for Linux and macOS (`amd64` and `arm64`), and a container image: `ghcr.io/thejokersthief/rexxar-jobhunter`.

### Docker Compose

Save this as `compose.yaml`:

```yaml
services:
  rexxar:
    image: ghcr.io/thejokersthief/rexxar-jobhunter:latest
    restart: unless-stopped
    ports:
      # Only this computer can connect.
      - "127.0.0.1:8080:8080"
    environment:
      REXXAR_ACCESS_TOKEN: ${REXXAR_ACCESS_TOKEN:?set an access token}
    volumes:
      - data:/data

volumes:
  data:
```

Make a token, then start the server:

```sh
echo "REXXAR_ACCESS_TOKEN=$(openssl rand -hex 32)" > .env
docker compose up -d
```

Open <http://127.0.0.1:8080> and enter the token from `.env`.

Inside the container, the server listens on `0.0.0.0`, because Docker cannot forward a port to the loopback of a container. As a result, the server does not do its loopback protections there. For this reason:

- Keep `127.0.0.1:` in `ports`. Without it, Docker opens the port to your network, and a host firewall does not always stop this.
- Keep the access token. Other containers on the same network can connect. A web page can also try to reach the port with its own domain name (DNS rebinding).

If you use a bind mount in place of the volume, give the directory to user `65532`.

## Backups

The server makes a backup of the database each day (UTC) while it runs. It also makes one before an upgrade changes the database. If that backup fails, the server does not start.

The files are in the backup directory:

- `rexxar-daily-<date>.db`
- `rexxar-premigration-<date>-v<schema version>.db`

The server keeps the newest 7 of each kind. It removes no other files. Do not use one backup directory for two servers.

A backup on the same disk does not protect against the loss of that disk. Copy the files to another computer.

### Restore

1. Stop the server.
2. Delete `rexxar.db-wal` and `rexxar.db-shm`, if they are there. If you keep them, they can damage the restored database.
3. Copy the backup file over `rexxar.db`.
4. Start the server. To go back from an upgrade, start the old version.

With Docker Compose, use the name of your backup file:

```sh
docker compose stop
docker compose run --rm --entrypoint ls rexxar /data/backups
docker compose run --rm --entrypoint sh rexxar -c \
  'cd /data && rm -f rexxar.db-wal rexxar.db-shm && cp backups/rexxar-daily-20260101.db rexxar.db'
docker compose start
```

## Logs

The server writes its log to standard output, one JSON object on each line.

## Layout

| Path                  | Contents                                                               |
| --------------------- | ---------------------------------------------------------------------- |
| `proto/`              | The contract between the backend and the frontend.                     |
| `backend/cmd/server/` | The server program. It only connects modules.                          |
| `backend/internal/`   | The Go modules. Each one hides its behaviour behind a small interface. |
| `backend/gen/`        | Generated Go code. Do not edit it.                                     |
| `frontend/`           | The single-page application.                                           |

## Add a Go module

1. Make the directory `backend/internal/<name>/`.
2. Write the code and the tests.
3. Run `just gen`. This writes the BUILD file.

## Change the contract

1. Edit the files in `proto/`.
2. Run `just gen`.
3. Update the backend and the frontend.

## Releases

All parts of the repository have one version.

1. Write each pull request title as a [Conventional Commit](https://www.conventionalcommits.org/). CI checks the title. Squash the pull request when you merge it.
2. [release-please](https://github.com/googleapis/release-please) opens a release pull request. It contains the new version and the release notes.
3. Merge the release pull request. This makes the Git tag and the GitHub release. The same workflow then publishes the container image and the binaries.

Do not edit `CHANGELOG.md`, `version.txt` or `.release-please-manifest.json` by hand.

CI does not start on the release pull request, because GitHub does not start workflows for pull requests that `GITHUB_TOKEN` opens. To start CI, close and open the pull request.

## Coding agents

`AGENTS.md` gives instructions to coding agents. `CLAUDE.md` imports it.

[Fallow](https://fallow.tools/docs/) examines the TypeScript code. It does not examine the Go code. `.fallowrc.json` contains the configuration for this repository. Install fallow and its agent tools on your computer, not in this repository.
