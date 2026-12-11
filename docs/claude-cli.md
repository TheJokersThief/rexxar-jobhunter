# Assessment with your own Claude Code

With the provider `claude-cli`, each Assessment runs the `claude` CLI that you installed, on the machine of the server. The CLI uses your sign-in and the limits of your subscription. You do not need an API key.

This is for personal use. The documentation of Anthropic says that developers who build products or services use API keys. Read [Legal and compliance](https://code.claude.com/docs/en/legal-and-compliance) before you use it. If you run the server for other persons, use the `anthropic` provider.

## Set up

1. [Install Claude Code](https://code.claude.com/docs/en/setup) on the machine that runs the server. Use a current version.
2. Run `claude`, then enter `/login` and sign in with your subscription.
3. Start the server as the same user, with the provider and a model:

```sh
rexxar-server -llm-provider claude-cli -llm-model claude-haiku-5-5
```

The server stops at startup if `claude` is not on its `PATH`. A sign-in problem shows when an Assessment fails.

## Settings

| Flag            | Variable              | Value                                                |
| --------------- | --------------------- | ---------------------------------------------------- |
| `-llm-provider` | `REXXAR_LLM_PROVIDER` | `claude-cli`                                         |
| `-llm-model`    | `REXXAR_LLM_MODEL`    | A model name or alias that `claude --model` accepts. |
| `-llm-run-cap`  | `REXXAR_LLM_RUN_CAP`  | The largest number of Jobs that can wait.            |

Do not set `-llm-base-url` or `REXXAR_LLM_API_KEY`. The server does not start with them.

## Limits

- The CLI must be where the server runs. The Docker image does not contain it.
- Assessments and your coding sessions share one quota. A large run can use up the limit that you need for your work.
- The server runs one Assessment at a time. A call that takes more than 4 minutes is stopped.
- A call that reaches a usage limit is tried again. After five failed attempts, the Assessment shows the reason and a Retry button.
- The token total includes the text that Claude Code adds to each request.

## What the server passes to the CLI

The Job text and your Goals go to standard input, not to the command line. The CLI runs in an empty temporary directory, with no tools, no MCP servers, no settings files and no customizations. It does not read files that a posting names with `@`. Policy settings that an administrator installed on the machine still apply.

The CLI gets only these variables from the environment of the server: `HOME`, `USER`, `LOGNAME`, `PATH`, `TMPDIR`, `LANG`, `LC_ALL`, `LC_CTYPE`, `CLAUDE_CONFIG_DIR`, `NODE_EXTRA_CA_CERTS` and the proxy variables.

It does not get `ANTHROPIC_API_KEY`, because that key changes the billing from your subscription to the API. It also does not get the other `ANTHROPIC_` variables or the secrets of the server.

The server does not read, store or log your Claude credentials.
