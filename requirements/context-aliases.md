# Context aliases

Status: approved 2027-01-01

## Purpose

Cloud providers generate long context names, such as
`arn:aws:eks:us-east-1:123456789012:cluster/payments-prod`. An alias gives a
context a short name to type, and optionally to show in the shell prompt.

## Configuration

Aliases live in the existing yaks config file, next to the hooks. That is
`%APPDATA%\yaks\config.yaml` on Windows, `~/.config/yaks/config.yaml` elsewhere,
or the path in `YAKS_CONFIG`.

```yaml
aliases:
  pay: arn:aws:eks:us-east-1:123456789012:cluster/payments-prod
  dev: dev-us-east-1-eks-cluster

prompt:
  context: alias    # or "name" (the default), which shows the full name
```

## The `yaks alias` command

| Command | Result |
|---|---|
| `yaks alias` | Lists all aliases, and marks those that do not work |
| `yaks alias pay` | Prints the context that `pay` stands for |
| `yaks alias pay <context>` | Adds the alias, or changes it and reports the old context |
| `yaks alias --delete pay` (`-d`) | Removes the alias |

- The context must exist. If another alias is given instead, its full context
  name is stored.
- A name is refused if it is empty, starts with `-`, contains spaces or control
  characters, or is already the name of a context.
- The command does not change the `prompt.context` setting.
- Comments, blank lines, indentation and line endings in the config file are
  kept. Before saving, the new content is parsed and compared with the old. If
  anything other than the alias would change, nothing is written and the user is
  asked to edit the file by hand. This happens with aliases written on one line,
  such as `aliases: {a: one}`.

## Where aliases work

| Where | Behaviour |
|---|---|
| `yaks ctx`, `ktx`, `yaks exec` | Accept an alias in place of the context name |
| Tab completion | Offers aliases as well as full names |
| Interactive picker | Shows `full-name [pay]`, searchable by either |
| `yaks list contexts` | Adds an ALIAS column if there are any aliases |
| Switch message | Shows both: `pay → arn:aws:...\|default — switched` |
| Prompt | Shows the alias if `prompt.context` is `alias` |

## Rules

1. **Real names win.** If an alias matches a real context name, the alias is
   ignored everywhere, including the prompt. Otherwise the prompt could show one
   cluster's name while another is active.
2. **Broken aliases are errors.** Using an alias whose context does not exist
   gives an error that names both.
3. **No chains.** An alias in the config file must point to a context, not to
   another alias.
4. **Several aliases for one context** all work. The prompt shows the shortest,
   and alphabetical order breaks ties.
5. **Everything else keeps the full name:** the kubeconfig, hook patterns,
   `yaks info` and `YAKS_CONTEXT`.
6. **A broken config file does not block switching** by full name. yaks prints a
   warning and carries on without aliases.

## Prompt

Each switch sets `YAKS_CONTEXT_LABEL` to the text that the prompt should show.

- It is set on every switch, even without an alias, so a label cannot stay
  behind after moving to a different cluster.
- The prompts fall back to `YAKS_CONTEXT` if it is missing.
- Like context names, labels are never executed as shell code.
- Changes to aliases or to `prompt.context` show from the next switch.

The prompt code is part of the scripts that yaks generates. After upgrading,
users of the PowerShell module must run `yaks init powershell --module --install`
again. Until then aliases work, but the prompt shows full names.

## Code

- `pkg/alias` reads the config, resolves names and edits the file.
- `cmd/alias.go` holds the command and the helpers shared with `ctx`, `exec`,
  `activate` and `list`.
- `pkg/shell` exports the label, and `pkg/prompt` shows it.

## Not included

- Saving a namespace with an alias (see "Bookmarks" in `FEATURE_IDEAS.md`)
- A command to change `prompt.context`
