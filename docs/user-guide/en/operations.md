# Operations

Procedures for managing multiple repositories with reco over time.

## Add a repository to manage

Before you add a new repository to the configuration file, look at its current settings with `show`. If `show` can display the settings, you also know that reco can read the repository.

```bash
reco show --repo example/project-d
```

The output of `show` has the same structure as the configuration file. From the element under `repositories` in the output, keep the lines of the settings you want to manage, change their values, and add the element under `repositories` in the configuration file.

```yaml
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: true

  - name: example/project-d
    general:
      delete_branch_on_merge: true
```

Run `reco plan --repo example/project-d` to check that the plan for the added repository is what you intend, and `reco apply --repo example/project-d` to apply it to the added repository only.

## Run against a single repository

Adding `--repo OWNER/REPO` to `plan` or `apply` targets only one of the repositories written in the configuration file. That repository is also the only one reco reads from GitHub. Even if another repository cannot be read, for example because of insufficient permissions, `plan` and `apply` still run for the targeted repository.

## Order of repositories

reco updates repositories in the order they appear in the configuration file, and when a change to one repository does not complete, it does not update the repositories after it. Write the repositories you want updated first nearer the top.

## Check for differences regularly

When a setting is changed on the GitHub settings page or elsewhere, the configuration file and the value on GitHub no longer agree. Running `plan` regularly lets you notice this.

```text
$ reco plan
Reading example/project-a (1 of 3)...
Reading example/project-b (2 of 3)...
Reading example/project-c (3 of 3)...
No changes.
Repositories checked: 3
```

If a `Repository:` line appears, that repository has a difference, or a setting whose current value cannot be checked. For a setting that differs, rewrite the configuration file with the GitHub value if you want to keep it, or run `apply` if you want the value in the configuration file.

`plan` compares only the settings written in the configuration file. A setting you did not write does not appear in the plan even if it changes.

## Restore a value you changed

To restore a setting that reco changed, write its original value in the configuration file and run `apply`. Removing the line from the configuration file does not restore the value on GitHub.

For a change you might want to undo, note the original value shown before `->` in the plan before you approve. The values of unwritten settings that GitHub changes along with a setting you wrote appear on the `Side effect:` lines. For those that cannot be written in the configuration file, restore the original value on the GitHub settings page.

## Stop managing a setting

To stop managing a setting with reco, remove its line from the configuration file. To stop managing a whole repository, remove that repository's entire entry, including `name`. Removing them leaves the values on GitHub as they are at that point. If you want to restore the values before you stop managing them, first write the original values and run `apply`, then remove the lines.

Environments, variables, and rulesets also stay on GitHub when you only remove the element. reco just stops managing them. To delete them on GitHub as well, change the element to `state: absent` and run `apply` before you remove it, confirm that it is gone, and then remove the element. How to write this, and what to check before deleting, is in [Configuration](configuration.md).

When you archive a repository you are done with, archive it on the GitHub settings page or with `gh repo archive`, and remove it from the configuration file. If an archived repository is left in the configuration file, `plan` and `apply` end with an error.

## Run from scripts and CI

To change settings where there is no terminal, such as in CI, add `--auto-approve` and `--format json`. The result is written to standard output as a single JSON document, and the plan for people to read is written to standard error. Standard error also carries the `Reading` lines, which show the repository reco has started reading.

```bash
reco apply --auto-approve --format json >result.json 2>apply.log
```

`--auto-approve` runs every applicable change before a person reads it. Read [Safety](safety.md#when-you-use---auto-approve) before you use it.

If you do not want progress lines such as the `Reading` lines in the log, add `--no-progress` to `plan` and `apply`. With it, `apply` writes nothing while it waits for GitHub to reflect an update, which can take up to about four minutes for one change ([Troubleshooting](troubleshooting.md#apply-seems-to-have-stopped)). Do not add it when you watch the run in a terminal.

Check success by both the exit code and the JSON. The exit code is `0` only when `status` in the JSON is `succeeded`. JSON may not be written at all, for example when an option is wrong or standard output cannot be written to, so also check that standard output parses as a single JSON document.

When `status` is not `succeeded`, run `plan` to see the remaining changes before you decide what to do next. If `logical_changes` contains `failed`, a change may remain on GitHub. reco neither rolls back changes nor sends them again.

When you check with `plan --format json` before `apply`, look at `status` and also at whether any change has non-empty `side_effects`, `notes`, or `resumed_settings`. When you read the value of a setting in the JSON, check that a value is present with `has("value")`. A setting that reco could not read has no `value`, so using `.value` directly as a condition in jq or a similar tool misreads an unreadable boolean setting as `false`.

If a scheduled run should notify you only when there is a difference, add `--detailed-exitcode` to `plan`. It ends with `0` when there is no difference, `2` when there is a difference that `apply` can fix, and `1` when there is a difference that cannot be fixed or the command failed.

```bash
code=0
reco plan --detailed-exitcode >plan.txt || code=$?
case $code in
  0) ;;
  2) echo "The configuration file and GitHub differ (read plan.txt)" ;;
  *) echo "plan failed, or there is a difference that apply cannot fix"; exit 1 ;;
esac
```

## References

The specification documents below are written in Japanese.

- [CLI specification](../../spec/cli.md): The repositories `--repo` can select (sections 2.2 and 2.3), the order of updates and what happens after a repository does not complete (chapter 4), where JSON mode writes its output and when no JSON is written (section 5.1), exit codes (chapter 6)
- [JSON Output specification](../../spec/json-output.md): `status` and the change results in the JSON of `apply` (chapter 10)
- [Output specification](../../spec/output.md): How the plan is shown (chapter 3), how `show` output is shown (chapter 5)
- [Requirements](../../spec/requirements.md): Targeting only the repositories written in the configuration file (FR-002), not continuing updates after a problem (INV-005)
- [Configuration specification](../../spec/configuration.md): Not managing unwritten settings (chapter 2), deleting a variable by declaring it absent (section 10.3), deleting an environment by declaring it absent (section 11.6), deleting a ruleset by declaring it absent (section 13.6)
