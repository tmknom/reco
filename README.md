# reco

Repository Configurator: declare GitHub repository settings in YAML, review the diff, and apply it.

## Why reco

Every new repository needs the same clicks on the settings page.
And when GitHub adds a security feature worth enabling, going back through the repositories you already have is tedious enough that it rarely happens.
Soon it is hard to tell which setting is enabled where.

reco lets you manage repository settings as code.
A YAML file states the settings you intend, `reco plan` shows where GitHub differs from it, and `reco apply` fixes the difference after your approval.

reco keeps no state file.
It reads the current settings from GitHub on every run.

## Quick start

Install reco from [GitHub Releases][releases] or the container image (see [Installation](docs/user-guide/en/installation.md)), and log in to github.com with the GitHub CLI (`gh auth login`) or set a token in `GH_TOKEN`.

Declare the settings you want in `reco.yaml`:

```yaml
repositories:
  - name: your-name/api
    general:
      delete_branch_on_merge: true
  - name: your-name/website
    general:
      delete_branch_on_merge: true
```

Run `reco plan` to see where GitHub differs from the file. Nothing is changed.

```console
$ reco plan
Reading your-name/api (1 of 2)...
Reading your-name/website (2 of 2)...
Configuration: ./reco.yaml

Repository: your-name/api
  general.delete_branch_on_merge: false -> true

Plan: 1 repository to update, 1 change
Repositories checked: 2
```

`your-name/website` already matches the file, so only `your-name/api` is listed.

Run `reco apply` to see the same plan again, approve it, and update GitHub:

```console
$ reco apply
...
Apply these changes? [y/N]: y
Applying changes...
your-name/api: applying general.delete_branch_on_merge...
  your-name/api: completed
  your-name/website: no change needed

Apply complete.
Repositories completed: 1
```

To write the file for an existing repository, run `reco show --repo your-name/api`.
It prints the current settings in the same YAML structure, so you can copy the output and keep only the settings you want to manage.

For a step-by-step first run, see [Getting Started](docs/user-guide/en/getting-started.md).

## What you can manage

| Area | Examples |
|---|---|
| General | merge methods, auto-merge, deleting head branches, features, description, topics, default branch |
| GitHub Actions | allowed actions, SHA pinning, `GITHUB_TOKEN` permissions, fork pull request workflows, retention, variables |
| Environments | deployment branches and tags, required reviewers, wait timer, variables |
| Security | Dependabot, secret scanning, push protection, private vulnerability reporting, CodeQL default setup |
| Rulesets | branch and tag rulesets with their rules and bypass actors |

See [Configuration Reference](docs/user-guide/en/configuration-reference.md) for the full list.

reco targets repositories owned by personal accounts on GitHub.com.
Organization-owned repositories and GitHub Enterprise Server are not supported.

## Safe by design

- reco changes only the settings you declare, so you can start with one setting in one repository and extend from there.
- `apply` shows the plan and changes nothing until you approve it.
- When GitHub changes another setting along with the one you declared, the plan shows it as a side effect before you approve.
- Just before each update, reco checks that the setting is still what you approved, and stops if it has changed.
- reco reports a change as completed only after reading the setting back from GitHub.

See [Safety](docs/user-guide/en/safety.md) for details.

## Documentation

- [User Guide](docs/user-guide/en/README.md): what reco solves, how to install and use it, how to read its output, and what to do when something goes wrong
- [Authentication](docs/user-guide/en/authentication.md): how reco picks a token, and the repository role it needs

## Release notes

See [GitHub Releases][releases].

[releases]: https://github.com/tmknom/reco/releases

## For developers

- [llms.txt](llms.txt): an index of the reco repository for Coding Agents.
