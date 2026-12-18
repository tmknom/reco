# Authentication

reco accesses GitHub with the token of the GitHub CLI (the `gh` command), or with a token passed in the `GH_TOKEN` or `GITHUB_TOKEN` environment variable. In either case, the token must belong to an account that has the Admin role on the target repository.

## Log in to gh

Logging in to the GitHub CLI is the easiest way. If you have logged in to github.com with `gh auth login` beforehand, reco uses that token.

```bash
reco show --repo OWNER/REPO
```

If `show` displays the settings of the repository, the token works.

reco uses the token of the account that is active for github.com in `gh`. An account you switched to with `gh auth switch` is used as is, and reco's output does not show which account it is operating as. If you use more than one account, check the active account with `gh auth status`.

## Pass a token in an environment variable

To run reco as a specific account or with a fine-grained personal access token, or in the container image, which does not include `gh`, pass the token in the `GH_TOKEN` environment variable.

```bash
export GH_TOKEN=$(gh auth token --user OTHER_ACCOUNT)
reco show --repo OWNER/REPO
```

reco looks for a token in `GH_TOKEN`, `GITHUB_TOKEN`, and `gh`, in that order, and uses the first one it finds. If either environment variable has a value, the `gh` token is not used.

To check where the token came from, add `--log-level debug` and look at `token_source` on standard error. The token itself is not printed. Use this in CI, for example, to check that an environment variable you meant to pass is not empty and that a token from another source is not being used instead.

```text
{"time":"...","level":"DEBUG","msg":"token selected","token_source":"GITHUB_TOKEN"}
```

## Role and permissions the token needs

A token cannot do more than the role its owner (the account logged in to `gh`) has on the target repository. With a role below Admin, GitHub does not return the values of some settings, so `show` stops with an error, and `plan` and `apply` also stop depending on the settings written in the configuration file.

When you pass a fine-grained personal access token, grant it the following permissions on the target repository, according to the settings you manage. Read is enough for reading only, and the permissions for settings that `apply` changes must be write. reco is tested with the GitHub CLI token, and the table lists the permissions that GitHub's official documentation states.

| Permission | Settings that need it |
|---|---|
| Administration | `general`, `security`, `rulesets`, `permissions` through `artifact_and_log_retention` under `actions`, and creating, updating, and deleting environments |
| Actions | Reading `environments`, `actions.oidc_subject` |
| Variables | `actions.variables` |
| Environments | `environments[].variables`, and listing the secret names of an environment declared with `state: absent` |
| Contents | Checking that the branch written in `default_branch` exists. Read is enough |

## References

The documents below are written in Japanese.

- [CLI specification](../../spec/cli.md): How the token is chosen, the conditions for getting it from `gh`, the role reco is tested with, the permissions needed to delete an environment, list environment secrets, and read whether a branch exists (chapter 3), and the token source written to the diagnostic log (section 5.2)
- [GitHub API research](../../research/README.md): The fine-grained personal access token permissions each endpoint needs (chapter 1 of each document)
