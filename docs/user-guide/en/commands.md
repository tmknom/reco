# Commands

reco has three commands. Use `show` to see the current settings and write the configuration file, `plan` to check the plan, and `apply` to approve it and change the settings.

| Command | Purpose | Changes GitHub settings |
|---|---|---|
| `show` | See the current settings of one repository | No |
| `plan` | Compare the configuration file with the current settings and see the plan | No |
| `apply` | Review the plan, approve it, and change the settings | Yes, after approval |

## `show`

Shows the current settings of the repository given with `--repo`. Use it to check the current values before you write the configuration file. You can also specify a repository that is not in the configuration file.

```bash
$ reco show --repo example/project-a
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: true
      allow_auto_merge: true
      ...
    actions:
      ...
      artifact_and_log_retention:
        days: 90 # maximum allowed: 400
      ...
      # variables: none
    ...
    security:
      dependabot_alerts: true
      dependabot_security_updates: true
      # secret_scanning: unavailable (the repository is private)
      ...
```

The example omits parts with `...`. The output is YAML with the same structure as the configuration file. Keep only the lines of the settings you want to manage and change their values, and you have a configuration file.

## `plan`

Compares the configuration file with the current settings on GitHub and shows the settings it would change (the plan). It does not change any setting on GitHub.

```bash
reco plan                      # target every repository written in ./reco.yaml
reco plan --repo OWNER/REPO    # narrow to one of the repositories in the configuration file
reco plan --config PATH        # read a configuration file other than ./reco.yaml
```

```bash
$ reco plan
Reading example/project-a (1 of 1)...
Configuration: ./reco.yaml

Repository: example/project-a
  general.delete_branch_on_merge: true -> false
  actions.variables.DEPLOY_REGION: absent -> "ap-northeast-1"
  security.dependabot_alerts: true -> false
    Side effect: GitHub also disables the dependency graph
    Side effect: GitHub also disables dependabot_security_updates, which is currently true

Plan: 1 repository to update, 3 changes
Repositories checked: 1
```

The `Reading` line at the top shows that reco has started reading the settings of that repository from GitHub. It is written to standard error, separately from the plan.

The left of `->` is the current value on GitHub, and the right is the value written in the configuration file. reco compares only the settings written in the configuration file, so a setting you did not write does not appear in the plan even if it has changed.

Lines indented under a change, such as `Side effect:`, show what happens on GitHub along with that change. When you approve, they are carried out as part of the plan.

### Changes that are not applicable

A change that cannot be made in the repository's current state gets an `Applicability: not applicable` line.

```bash
$ reco plan
Reading example/project-a (1 of 1)...
Configuration: ./reco.yaml

Repository: example/project-a
  general.delete_branch_on_merge: true -> false
  security.secret_scanning: (private repository) -> true
    Applicability: not applicable (the repository is private; remove secret_scanning, which reco manages only on public repositories)

Plan: 1 repository to update, 2 changes
Repositories checked: 1

Plan cannot be applied.
```

If the plan has even one such line, `plan` ends with an error, and `apply` does not ask for approval and changes nothing, including the other changes. Fix the configuration file as the text in parentheses says, and run the command again ([Troubleshooting](troubleshooting.md#plan-cannot-be-applied-is-shown)).

## `apply`

Shows the plan and asks for approval, then changes the settings once you approve. `--repo` and `--config` work the same way as in `plan`.

```bash
$ reco apply
Reading example/project-a (1 of 1)...
Configuration: ./reco.yaml

Repository: example/project-a
  general.delete_branch_on_merge: false -> true

Plan: 1 repository to update, 1 change
Repositories checked: 1

Apply these changes? [y/N]: y
Applying changes...
example/project-a: applying general.delete_branch_on_merge...
  example/project-a: completed

Apply complete.
Repositories completed: 1
```

`apply` does not use the result of a `plan` you ran earlier. It builds the plan again and shows it, and what you approve is the plan shown at that point.

While a line such as `reading again in 8s (attempt 5 of 9)` is shown, reco is waiting for GitHub to reflect the change. Wait without interrupting ([Troubleshooting](troubleshooting.md#apply-seems-to-have-stopped)).

If any change does not complete, reco stops without starting the remaining changes, and does not roll back the changes already applied. A change whose result is `failed` may have been partly applied on GitHub. What to do when you see `failed` or `not attempted` is in [Troubleshooting](troubleshooting.md#apply-stopped-partway).

### Approval

Only lowercase `y` or `yes` is accepted as approval. With any other input, or when you press Enter without typing anything, reco ends without changing anything.

Approval is accepted only from a terminal. When standard input is not a terminal, for example when `y` is piped in, reco shows the plan and then ends with an error without changing any setting.

To use reco where there is no terminal, such as in CI, add `--auto-approve`. reco does not ask for approval, writes the line `Changes automatically approved (--auto-approve).` to standard error, and goes on to change the settings. Every applicable change, including deletions, runs before a person reads it, so read [Safety](safety.md#when-you-use---auto-approve) before you use it.

## Exit codes

| Exit code | Meaning |
|---:|---|
| `0` | Succeeded. `plan` ends with `0` even when there are settings to change |
| `1` | Failed. This includes `plan` showing `Plan cannot be applied.` and `apply` having a change that did not complete |
| `2` | Used only when `plan` has `--detailed-exitcode`. There are settings to change, and `apply` can change all of them |

## Options

```bash
reco [--log-level LEVEL] show  --repo OWNER/REPO [--format FORMAT]
reco [--log-level LEVEL] plan  [--config PATH] [--repo OWNER/REPO] [--detailed-exitcode] [--no-progress] [--format FORMAT]
reco [--log-level LEVEL] apply [--config PATH] [--repo OWNER/REPO] [--auto-approve] [--no-progress] [--format FORMAT]
```

| Option | Commands | Meaning | When omitted |
|---|---|---|---|
| `--repo OWNER/REPO` | All | Specifies one target repository. For `plan` and `apply`, only a repository written in the configuration file can be specified | `plan` and `apply` target every repository in the configuration file. It cannot be omitted for `show` |
| `--config PATH` | `plan`, `apply` | Path of the configuration file to read | `./reco.yaml` |
| `--auto-approve` | `apply` | Changes the settings without asking for approval ([Approval](#approval)) | Asks for approval |
| `--detailed-exitcode` | `plan` | Ends with exit code `2` when there are settings to change ([Exit codes](#exit-codes)) | Ends with `0` even when there are settings to change |
| `--no-progress` | `plan`, `apply` | Does not write to standard error the lines that show progress during the run, such as the `Reading` lines and the lines shown while waiting ([Run from scripts and CI](operations.md#run-from-scripts-and-ci)) | Writes them |
| `--format FORMAT` | All | Output format, `default` or `json`. With `json`, the result is written to standard output as a single JSON document. Uppercase is not accepted | `default` |
| `--log-level LEVEL` | All | Level of the diagnostic log (`debug`, `info`, `warn`, `error`, and so on). Add `debug` when you investigate the cause of an error ([Troubleshooting](troubleshooting.md#how-to-read-errors)) | `error` (nothing but errors is written) |
| `--help` (`-h`) | All | Shows the usage | |
| `--version` (`-v`) | `reco` without a command | Shows the version | |

## References

The specification documents below are written in Japanese.

- [CLI specification](../../spec/cli.md): Commands and options, the values of `--format`, approval, the progress log, and exit codes
- [Output specification](../../spec/output.md): The lines `show`, `plan`, and `apply` print, and what each line tells you
- [JSON Output Schema](../../../schema/json-output.schema.json): The shape of the JSON that `--format json` writes, with a description of each field
- [JSON Output specification](../../spec/json-output.md): The meaning of the JSON fields and enumeration values, enumerations that may gain values, and `format_version` and compatibility
