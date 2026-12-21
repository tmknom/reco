# Troubleshooting

This document explains where to look and what to do when an error appears or `apply` stops partway.

## How to read errors

reco writes errors to standard error as one line of JSON. In most cases the value of `error` tells you what reco was trying to do, on which repository, and why it stopped, and ends with what to do next.

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"fetch repository example/project-a: authentication failed (HTTP 401): the token may be invalid or expired; set a new token in GH_TOKEN or GITHUB_TOKEN, or log in again with gh auth login if the token comes from gh"}
```

In this example, reco tried to read the settings of `example/project-a` and authentication failed. When reco stops with an error, no setting on GitHub has changed unless `apply` had already started updating.

If the error alone does not tell you the cause, run the command again with `--log-level debug`. Standard error then shows where the token came from and a record of each request to GitHub (HTTP method, URL, response status, and so on), each as one line of JSON like the error. The token and the request and response bodies (such as variable values) are not written.

```bash
reco --log-level debug plan 2> reco-debug.log
```

How to read the token source line is in "Pass a token in an environment variable" in [Authentication](authentication.md).

## No token, or authentication fails

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"no token: GH_TOKEN and GITHUB_TOKEN are empty, and gh not found in PATH; install gh and log in with gh auth login, or set GH_TOKEN"}
```

The order in which reco chooses a token and the conditions for using `gh` are in [Authentication](authentication.md).

## Insufficient permissions

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"fetch repository example/project-a: not found or not accessible (HTTP 404): the repository name may be misspelled, or the account that owns the token may not have the Admin role on the repository; check the name, and the active account with gh auth status if the token comes from gh"}
```

An error that contains `HTTP 404`, `HTTP 403`, or `missing fields` usually appears when the token owner (the account logged in to `gh`) does not have the Admin role on the repository. reco is tested with the token of an account that has the Admin role.

## `Plan cannot be applied.` is shown

When the plan has a change with an `Applicability: not applicable` line, `plan` and `apply` show `Plan cannot be applied.` at the end of the plan and end with an error. `apply` does not ask for approval and changes nothing, including in the other repositories.

```text
Repository: example/project-a
  actions.permissions.sha_pinning_required: (GitHub Actions disabled) -> true
    Applicability: not applicable (GitHub Actions is disabled; declare enabled: true or allowed_actions to enable it)

Plan: 1 repository to update, 1 change
Repositories checked: 1

Plan cannot be applied.
```

The reason is in the parentheses on the `Applicability:` line. The part before the semicolon is the condition that does not hold, and the part after it is how to fix the configuration file. In this example, add `enabled: true` or `allowed_actions` to the same repository.

After you fix the configuration file, check with `plan` that `Plan cannot be applied.` is gone, and run `apply` again.

## `apply` seems to have stopped

After an update, `apply` reads the value again and checks that it matches the configuration file. While GitHub does not reflect the update right away, reco shows the following line, waits, and then reads again.

```text
example/project-a: security.code_scanning_default_setup.query_suite: desired state not confirmed yet; reading again in 8s (attempt 5 of 9)
```

The wait gets longer each time, and one change can take up to about four minutes. With `--no-progress`, `apply` waits without showing this line.

While this line is shown, wait without interrupting. If you interrupt during the wait, the change ends as `failed` without being checked, and you have to check with `plan` whether GitHub applied it.

## `apply` stopped partway

This is the case when the result of `apply` contains `failed` or `not attempted`. When any change does not complete, reco stops without starting the remaining changes. Changes that were already applied are not rolled back.

```text
Applying changes...
example/project-a: applying general.delete_branch_on_merge...
example/project-a: general.delete_branch_on_merge: desired state not confirmed yet; reading again in 1s (attempt 2 of 6)
example/project-a: general.delete_branch_on_merge: desired state not confirmed yet; reading again in 2s (attempt 3 of 6)
example/project-a: general.delete_branch_on_merge: desired state not confirmed yet; reading again in 4s (attempt 4 of 6)
example/project-a: general.delete_branch_on_merge: desired state not confirmed yet; reading again in 8s (attempt 5 of 6)
example/project-a: general.delete_branch_on_merge: desired state not confirmed yet; reading again in 16s (attempt 6 of 6)
  example/project-a: failed
    Update request: succeeded
    Desired state: does not match
  example/project-b: no change needed
  example/project-c: not attempted
    Stopped: a preceding repository did not complete

Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.
```

The lines under a result show why reco stopped.

- **`Update request:`**: Whether GitHub accepted the update. `unknown` means reco cannot tell whether it was accepted. reco does not send the request again, so check with `plan` whether the change was made
- **`Desired state:`**: Whether the value read again after the update matched the configuration file
- **`Precondition:`**: reco stopped at the check before starting the update and did not send it, for a reason such as the value on GitHub having changed after approval or the current value being unreadable

Proceed in the following order.

1. From the error line shown after the results and the lines under each result, find the cause of the stop and remove it
2. Run `plan` and check the remaining changes. Completed changes do not appear in the plan
3. Run `apply` again to apply the remaining changes

With `--log-level debug` on `apply`, standard error also shows a record of each time reco reads the values again to check them before and after an update. The result lines show only what was checked last, so use this record to see how many times reco read the values again and why it stopped doing so (`reobservation`). If it stopped with `limit_reached`, GitHub may have taken longer to reflect the change than the limit up to which reco reads again. Wait a while and check with `plan`.

## reco stopped because of a bug in reco

When `error` in the error line starts with `internal error:`, or the result of `apply` has an `Internal error:` line, it is a bug in reco. The error line and the `Internal error:` line tell you where and how to report it.

In `show`, `plan`, and `apply` before approval, no setting on GitHub has been changed. When it appears after you approved in `apply` (including with `--auto-approve`), reco may have started making changes, so check with `plan` how far they were applied.

## References

The documents below are written in Japanese.

- [CLI specification](../../spec/cli.md): How the token is chosen and how failures to get it from `gh` are classified (chapter 3), `apply` stopping when a change is not applicable (chapter 4), the error format (chapter 5), what the diagnostic log writes and does not write (section 5.2), the progress log shown while waiting (section 5.3)
- [Execution design](../../design/execution.md): The intervals and the number of times reco reads again after an update, and what happens when it is interrupted while waiting (chapter 2)
- [Output specification](../../spec/output.md): How inapplicable changes are shown (section 3.4), how change results and their lines are shown (sections 4.2 and 4.3)
- [Requirements](../../spec/requirements.md): Reporting inapplicable changes together (FR-008), reporting change results (FR-013), not continuing updates after a problem (INV-005)
- [GitHub REST API Common](../../research/rest-api.md): A `404` alone does not prove that the repository does not exist
