# Assessment

An LLM can assess a Job against your Goals. It gives a Fit rating (strong, ok, weak or poor), the work mode, and Red Flags with a quote from the posting. It is off by default. It is on only if you set a provider and a model. When it is off, the server calls no LLM and the web UI does not show it.

## Steps

Select one provider, start the server with it, then [use it](#use-it). With the installer, also add `-db ~/.local/share/rexxar/rexxar.db` to each command.

### Anthropic API

You need an API key.

1. Create an API key in the [Claude Console](https://platform.claude.com/).
2. Save the key to a file that is not in Git.
3. Run `chmod 600 /path/to/key`, so that only you can read the file.
4. Set `REXXAR_LLM_API_KEY_FILE` to the path of the file, as in this example.

```sh
REXXAR_LLM_API_KEY_FILE=/path/to/key rexxar-server -llm-provider anthropic -llm-model claude-opus-5-5
```

Use a model that supports structured outputs. For some models, the API can use a different model if the first one refuses a request. Each Assessment shows the model that gave the answer.

### OpenAI-compatible API

Set the base URL. This example uses a local [Ollama](https://ollama.com/) model, and no data leaves your computer:

```sh
rexxar-server -llm-provider openai -llm-model llama3.2 -llm-base-url http://localhost:11434/v1
```

### Your own Claude Code

You can use your own Claude Code sign-in in place of an API key, for personal use. See [claude-cli](#claude-cli).

### Use it

1. Open the Assess screen and write your Goals.
2. Assess one Job from its page, or assess the Jobs that pass a Rule Set from the Assess screen.

## Reference

The settings are `-llm-provider`, `-llm-model`, `-llm-base-url`, `-llm-run-cap` and the secret `REXXAR_LLM_API_KEY`. See [Configuration](configuration.md#reference).

## claude-cli

With the provider `claude-cli`, each Assessment runs the `claude` CLI that you installed, on the machine of the server. The CLI uses your sign-in and the limits of your subscription. You do not need an API key.

This is for personal use. The documentation of Anthropic says that developers who build products or services use API keys. Read [Legal and compliance](https://code.claude.com/docs/en/legal-and-compliance) before you use it. If you run the server for other persons, use the `anthropic` provider.

### Set up

1. [Install Claude Code](https://code.claude.com/docs/en/setup) on the machine that runs the server. Use a current version.
2. Run `claude`, then enter `/login` and sign in with your subscription.
3. Start the server as the same user, with the provider and a model:

```sh
rexxar-server -llm-provider claude-cli -llm-model claude-haiku-5-5
```

The server stops at startup if `claude` is not on its `PATH`. A sign-in problem shows when an Assessment fails.

### Settings of claude-cli

| Flag            | Variable              | Value                                                |
| --------------- | --------------------- | ---------------------------------------------------- |
| `-llm-provider` | `REXXAR_LLM_PROVIDER` | `claude-cli`                                         |
| `-llm-model`    | `REXXAR_LLM_MODEL`    | A model name or alias that `claude --model` accepts. |
| `-llm-run-cap`  | `REXXAR_LLM_RUN_CAP`  | The largest number of Jobs that can wait.            |

Do not set `-llm-base-url` or `REXXAR_LLM_API_KEY`. The server does not start with them.

### Limits

- The CLI must be where the server runs. The Docker image does not contain it.
- Assessments and your coding sessions share one quota. A large run can use up the limit that you need for your work.
- The server runs one Assessment at a time. A call that takes more than 4 minutes is stopped.
- A call that reaches a usage limit is tried again. After five failed attempts, the Assessment shows the reason and a Retry button.
- The token total includes the text that Claude Code adds to each request.

### What the server passes to the CLI

The Job text and your Goals go to standard input, not to the command line. The CLI runs in an empty temporary directory, with no tools, no MCP servers, no settings files and no customizations. Policy settings and hooks that an administrator installed on the machine still apply.

### Risk from the text of a posting

A stranger writes the Job text. Claude Code reads the file that `@path` in its input names, also when it has no tools. Three controls prevent this:

- The server replaces each `@` in the Job text and the Goals with the fullwidth `＠`, which Claude Code does not read as a file name.
- `CLAUDE_CODE_DISABLE_ATTACHMENTS=1` stops Claude Code from adding files to the request.
- `--restricted` limits file access to the empty temporary directory.

These controls were tested with Claude Code 2.1.341. A later version can add input syntax that they do not stop, and the server does not check this at startup. The CLI runs as your user, so it can reach your files if all controls fail. If that risk is too high, use the `anthropic` provider.

The CLI gets only these variables from the environment of the server: `HOME`, `USER`, `LOGNAME`, `PATH`, `TMPDIR`, `LANG`, `LC_ALL`, `LC_CTYPE`, `CLAUDE_CONFIG_DIR`, `NODE_EXTRA_CA_CERTS` and the proxy variables.

It does not get `ANTHROPIC_API_KEY`, because that key changes the billing from your subscription to the API. It also does not get the other `ANTHROPIC_` variables or the secrets of the server.

The server does not read, store or log your Claude credentials.

## How it works

The work mode of an Assessment replaces the one that the server found from keywords only if the model is at least 80% sure, or if the keywords found none. The job board and your own choice always win.

The server assesses only when you ask. A run does not queue more Jobs while the number of waiting Jobs is at `-llm-run-cap`. It skips Jobs that have a current Assessment.

An Assessment is "out of date" if the model, the prompt, your Goals or the Job changed after the run. If a run fails five times, the Assessment shows the reason and a Retry button.

The server sends only the Job text and your Goals to the provider. Each call costs money at a hosted provider. The Assess screen shows the total number of tokens. There is no monthly limit.

A job posting can contain text that tries to control the model. The server marks the posting as data, gives the model no tools, and removes each Red Flag whose quote is not in the posting. These steps decrease the risk but cannot remove it. Read the posting before you trust an Assessment.

If you turn assessment off again, the waiting runs are removed. The Goals, the Red Flags and the work modes stay in the database.
