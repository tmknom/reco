# Overview

reco (Repository Configurator) is a CLI that declares GitHub repository settings in a YAML configuration file, shows the difference from the current settings on GitHub, and changes the settings after your approval.

## The problem reco solves

GitHub keeps changing its features and security settings. Once you own many repositories, it becomes hard to remember which setting is enabled in which repository, and just as hard to keep opening each settings page to check. Settings that need fixing are easy to miss.

With reco, you do not have to remember the settings of each repository. The configuration file tells you the values you intend for each repository, and `plan` tells you whether the current settings have drifted from them.

## Basic workflow

In the configuration file, you write only the repositories you want to manage and the values of the settings you want to manage in them. The following example says that one repository should delete head branches automatically after a merge.

```yaml
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: true
```

The workflow from writing the configuration file to applying it is as follows.

```mermaid
flowchart TB
    W[Write the values in the configuration file] --> P["plan<br>See the difference from the current settings (the plan)"]
    P --> A["apply<br>Review the plan and approve it"]
    A --> U[Check the result]
```

- **`plan`**: Compares the configuration file with the current settings on GitHub and shows the plan. It does not change any setting on GitHub
- **`apply`**: Shows the plan and asks for approval. After you approve, it changes the settings, confirms that they now match the configuration file, and reports the result
- **`show`**: Shows the current settings of one repository without a configuration file. Use it to check the current values before you write the configuration file

## What you can manage

Settings are written in the configuration file under the following five areas. reco manages only the settings you write, so you can start with one setting and add more little by little.

| Area | Configuration key | Settings you can manage |
|---|---|---|
| General | `general` | Repository description and topics, features such as Issues and Wiki, merge methods and commit messages, deleting branches after merge, the default branch |
| GitHub Actions | `actions` | Actions allowed to run, default permissions of `GITHUB_TOKEN`, workflows from fork pull requests, artifact and log retention days, repository variables |
| Environments | `environments` | Creating and deleting environments, branches and tags that can deploy, required reviewers and wait timer, environment variables |
| Security | `security` | Dependabot, secret scanning and push protection, private vulnerability reporting, CodeQL default setup |
| Rulesets | `rulesets` | Rulesets that protect branches or tags, and their rules |

In `security`, the settings other than Dependabot can be managed only on public repositories, and so can `rulesets`. Archived repositories cannot be managed.

All settings, and the matching items on the GitHub settings page, are listed in [Configuration Reference](configuration-reference.md).

## Where to start

1. Install reco by following [Installation](installation.md)
2. Try reco with one setting by following [Getting Started](getting-started.md)
3. Find how to write the settings you want to manage in [Configuration](configuration.md)

## References

The specification documents below are written in Japanese.

- [Configuration specification](../../spec/configuration.md): The keys of the configuration file and the values they accept (chapters 3 to 13)
- [CLI specification](../../spec/cli.md): Archived repositories end the command with an error (section 2.3)
