# Operations

## Steps

### Install

Each GitHub release has the server program for Linux and macOS (`amd64` and `arm64`), and a container image: `ghcr.io/thejokersthief/rexxar-jobhunter`. Use one of these three ways.

#### Run the installer

```sh
curl -fsSLO https://github.com/TheJokersThief/rexxar-jobhunter/releases/latest/download/install.sh
less install.sh
sh install.sh
```

To upgrade, run it again, then stop and start the server.

#### Download a binary

1. From the [latest release](https://github.com/TheJokersThief/rexxar-jobhunter/releases/latest), download `rexxar-server_<os>_<arch>.tar.gz` and `checksums.txt`.
2. Check the file. On Linux, run `sha256sum --check --ignore-missing checksums.txt`. On macOS, run `shasum -a 256 --check --ignore-missing checksums.txt`.
3. Run `tar -xzf rexxar-server_<os>_<arch>.tar.gz`.
4. Start `./rexxar-server`. Set `-db` to the place for your data.

#### Run with Docker Compose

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

### Use it from a phone

By default, only the computer of the server can connect. To let a phone on your home network connect:

1. Make a token file:

   ```sh
   (umask 077 && openssl rand -hex 32 > ~/.local/share/rexxar/token)
   ```

2. Stop the server and start it so that it listens on the network:

   ```sh
   REXXAR_ACCESS_TOKEN_FILE=~/.local/share/rexxar/token ~/.local/bin/rexxar-server -addr 0.0.0.0:8080 -db ~/.local/share/rexxar/rexxar.db
   ```

3. Find the IP address of the computer in its network settings.
4. On the phone, open `http://<IP address>:8080`.
5. Enter the token from the file.

The server does not use TLS, so other people on the network can read the traffic. Do this only on a network that you trust. On other networks, put a TLS proxy in front of the server.

With Docker Compose, remove `127.0.0.1:` from `ports`. Keep the token.

### Restore a backup

1. Stop the server.
2. Delete `rexxar.db-wal` and `rexxar.db-shm`, if they are there. If you keep them, they can damage the restored database.
3. Copy the backup file over `rexxar.db`.
4. Start the server. To go back from an upgrade, start the old version.

With the installer, these files are in `~/.local/share/rexxar`. To install an old version, set the release for the installer:

```sh
REXXAR_RELEASE_URL=https://github.com/TheJokersThief/rexxar-jobhunter/releases/download/v<version> sh install.sh
```

With Docker Compose, use the name of your backup file:

```sh
docker compose stop
docker compose run --rm --entrypoint ls rexxar /data/backups
docker compose run --rm --entrypoint sh rexxar -c \
  'cd /data && rm -f rexxar.db-wal rexxar.db-shm && cp backups/rexxar-daily-20260101.db rexxar.db'
docker compose start
```

### Connect an AI client (MCP)

An AI client can use your job data through the [Model Context Protocol](https://modelcontextprotocol.io/). It is off by default. Start the server with the flag or the variable:

```sh
rexxar-server -mcp
```

The endpoint is `http://127.0.0.1:8080/mcp` (Streamable HTTP). For example, in Claude Code:

```sh
claude mcp add --transport http rexxar http://127.0.0.1:8080/mcp
```

If you set an access token, the client must send it as `Authorization: Bearer <token>`. In Claude Code, add `--header "Authorization: Bearer $REXXAR_ACCESS_TOKEN"`.

## Reference

### What the installer does

| Item    | Place                                                     |
| ------- | --------------------------------------------------------- |
| Program | `~/.local/bin/rexxar-server`                              |
| Data    | `~/.local/share/rexxar/`                                  |
| Skill   | `~/.claude/skills/` and `~/.agents/skills/`, if you agree |

It checks each file against `checksums.txt` and installs nothing if a checksum is wrong. It does not use `sudo`, does not make a service and does not change the database. It asks about the skill only in a terminal, and the default answer is no.

### Backup files

- `rexxar-daily-<date>.db`
- `rexxar-premigration-<date>-v<schema version>.db`

### Logs

The server writes its log to standard output, one JSON object on each line.

### MCP tools

- **Questions:** `describe_data` gives the tables and the terms. `query` runs one read-only SQL statement, with limits of 1000 rows, 1 MiB and 10 seconds. `list_jobs` gives Jobs with their Scores, which the database does not store.
- **Changes:** the other tools read and change Rule Sets, Goals, Companies, Jobs and the queue. They apply the same checks as the web UI. `assess_job` and `assess_rule_set` spend money at your LLM provider, and `-llm-run-cap` applies to them.

## How it works

### Access

By default, the server listens on loopback only. To listen on a different address, set `-addr`.

If you set an access token, every call to the API must send it. The web UI asks for the token and keeps it in the browser. Use printable ASCII characters without spaces, for example the output of `openssl rand -hex 32`.

If you do not set a token, the server trusts the network. Everyone who can reach the address can read and change all data. The server writes a warning at startup.

The server does not use TLS. On a network that you do not trust, put a TLS proxy in front of it.

### Backups

The server makes a backup of the database each day (UTC) while it runs. It also makes one before an upgrade changes the database. If that backup fails, the server does not start.

The files are in the backup directory, `backups` next to the database by default. The server keeps the newest 7 of each kind (`-backup-keep`). It removes no other files. Do not use one backup directory for two servers.

A backup does not include `telemetry.db`, the file of the [Telemetry view](telemetry.md#the-telemetry-view).

A backup on the same disk does not protect against the loss of that disk. Copy the files to another computer.

### MCP risks and limits

Trend answers have limits. The server does not keep reopen history, Score history or the poll success rate. The first Poll of a Company makes all its Jobs look new on that day.

A job description is text from another person. It can contain instructions that try to make your AI client change your data. Your client can ask you before it uses a tool that makes changes: keep that approval on.
