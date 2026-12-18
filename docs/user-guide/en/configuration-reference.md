# Configuration Reference

A list of the keys and values you can write in the configuration file, and the items on the GitHub settings page that the keys correspond to. Examples organized by goal are in [Configuration](configuration.md).

Most key names in the configuration file are the same as the field names of the GitHub REST API. Searching the GitHub REST API documentation for a key name will usually tell you what its values mean.

## How to read the tables

- **Required**: A key marked "required" cannot be omitted. Other keys can be omitted, and reco does not change the settings you omit
- **List by name**: A list whose elements are identified by name. reco does not change the elements whose names you did not write. To delete one, write `state: absent` in the element
- **Whole list**: A list where what you write becomes the whole list on GitHub. Elements you did not write are removed from GitHub by `apply`. Order does not matter unless the table says otherwise
- **Public repositories only, private repositories only**: A setting that can be written only for repositories of that visibility
- **Settings page item**: The item on the GitHub repository settings page that the key corresponds to. When a whole section corresponds to one area of the page, it is stated before the table
- **Row order**: Rows are grouped by page and area of the GitHub settings page. Ruleset rules are listed in the order of the list of rules in GitHub's official documentation

## `repositories`

The root of the configuration file holds only `repositories`, with the settings of each repository listed under it.

| Key | Value | Meaning |
|---|---|---|
| `name` | String in the form `OWNER/REPO` (required) | The target repository |
| `general` | Keys of [`general`](#general) | General settings of the repository |
| `actions` | Keys of [`actions`](#actions) | GitHub Actions settings |
| `environments` | List by name of [`environments`](#environments) elements | Deployment environments |
| `security` | Keys of [`security`](#security) | Security settings |
| `rulesets` | List by name of [`rulesets`](#rulesets) elements | Rulesets that protect branches or tags |

## `general`

| Key | Value | Meaning | Settings page item |
|---|---|---|---|
| `description` | String | Short description of the repository. `""` for no description | |
| `homepage` | String | URL of the website shown on the repository page. `""` for no homepage | |
| `topics` | Whole list of strings (up to 20) | Names of the topics that classify the repository. `[]` for no topics. Write names with lowercase letters, digits, and hyphens | The gear next to "About" on the repository page ("Edit repository metadata") |
| `is_template` | `true` / `false` | Whether the repository is a template repository | "Template repository" in "Settings" |
| `default_branch` | String | Name of the branch to make the default branch. Write it without `refs/heads/`, as in `main` | "Default branch" in "Settings" |
| `has_issues` | `true` / `false` | Whether Issues can be used | "Issues" in the "Features" area |
| `has_projects` | `true` / `false` | Whether Projects can be used | "Projects" in the "Features" area |
| `has_wiki` | `true` / `false` | Whether the Wiki can be used | "Wikis" in the "Features" area |
| `has_pull_requests` | `true` / `false` | Whether pull requests can be used. While `false`, existing pull requests cannot be viewed either | "Pull requests" in the "Features" area |
| `pull_request_creation_policy` | `all` / `collaborators_only` | Who can create pull requests. `all` is everyone, `collaborators_only` is collaborators only | "Collaborators only" under "Pull requests" in the "Features" area |
| `allow_merge_commit` | `true` / `false` | Whether pull requests can be merged with a merge commit | "Allow merge commits" in the "Pull Requests" area of the "General" page |
| `allow_squash_merge` | `true` / `false` | Whether pull requests can be merged with a squash merge | "Allow squash merging" in the "Pull Requests" area of the "General" page |
| `allow_rebase_merge` | `true` / `false` | Whether pull requests can be merged with a rebase merge | "Allow rebase merging" in the "Pull Requests" area of the "General" page |
| `merge_commit` | [Pair of `title` and `message`](#squash_merge_commit-and-merge_commit) | Form of the commit message that GitHub fills in first when merging with a merge commit | The choices under "Allow merge commits" |
| `squash_merge_commit` | [Pair of `title` and `message`](#squash_merge_commit-and-merge_commit) | Form of the commit message that GitHub fills in first when merging with a squash merge | The choices under "Allow squash merging" |
| `allow_update_branch` | `true` / `false` | Whether to always suggest updating the branch of a pull request that is behind its base branch | "Always suggest updating pull request branches" in the "Pull Requests" area of the "General" page |
| `allow_auto_merge` | `true` / `false` | Whether to allow auto-merge for pull requests | "Allow auto-merge" in the "Pull Requests" area of the "General" page |
| `delete_branch_on_merge` | `true` / `false` | Whether to delete the head branch automatically after a pull request is merged | "Automatically delete head branches" in the "Pull Requests" area of the "General" page |
| `web_commit_signoff_required` | `true` / `false` | Whether to require the author's sign-off on commits made from the GitHub web UI. This is not a setting that requires signed commits | "Require contributors to sign off on web-based commits" in the "Commits" area |

### `squash_merge_commit` and `merge_commit`

For both keys, write what goes into the title and the body of the commit message with the following two keys.

| Key | Value | Meaning |
|---|---|---|
| `title` | A value from the "Meaning of the values" table below (required) | What goes into the title of the commit message |
| `message` | A value from the "Meaning of the values" table below (required) | What goes into the body of the commit message |

```yaml
    general:
      squash_merge_commit:
        title: PR_TITLE
        message: PR_BODY
```

#### Meaning of the values

The values written in `title` and `message` stand for the following.

| Value | What goes into the commit message |
|---|---|
| `PR_TITLE` | The title of the pull request |
| `COMMIT_OR_PR_TITLE` | The title of the commit when there is one commit, or the title of the pull request when there are two or more |
| `MERGE_MESSAGE` | The classic title, such as `Merge pull request #123 from branch-name` |
| `PR_BODY` | The body of the pull request |
| `COMMIT_MESSAGES` | The commit messages of the branch |
| `BLANK` | An empty body |

#### Allowed combinations

The values of `title` and `message` cannot be combined freely. GitHub accepts only the combinations in the following table. For example, if you set `title` of `squash_merge_commit` to `COMMIT_OR_PR_TITLE`, set `message` to `COMMIT_MESSAGES`.

| Key | Value of `title` | Values of `message` that can be written with it |
|---|---|---|
| `squash_merge_commit` | `PR_TITLE` | One of `PR_BODY`, `BLANK`, `COMMIT_MESSAGES` |
| `squash_merge_commit` | `COMMIT_OR_PR_TITLE` | `COMMIT_MESSAGES` |
| `merge_commit` | `PR_TITLE` | Either `PR_BODY` or `BLANK` |
| `merge_commit` | `MERGE_MESSAGE` | `PR_TITLE` |

## `actions`

| Key | Value | Meaning |
|---|---|---|
| `permissions` | Keys of [`actions.permissions`](#actionspermissions) | Which actions may run |
| `workflow_permissions` | Keys of [`actions.workflow_permissions`](#actionsworkflow_permissions) | Workflow permissions |
| `access` | Keys of [`actions.access`](#actionsaccess) | Access from workflows in other repositories. Private repositories only |
| `fork_pr_contributor_approval` | Keys of [`actions.fork_pr_contributor_approval`](#actionsfork_pr_contributor_approval) | Approval of workflows from fork pull requests. Public repositories only |
| `fork_pr_workflows_private_repos` | Keys of [`actions.fork_pr_workflows_private_repos`](#actionsfork_pr_workflows_private_repos) | Conditions for running workflows from fork pull requests. Private repositories only |
| `artifact_and_log_retention` | Keys of [`actions.artifact_and_log_retention`](#actionsartifact_and_log_retention) | Retention period of artifacts, logs, and so on |
| `oidc_subject` | Keys of [`actions.oidc_subject`](#actionsoidc_subject) | Form of the subject of the OIDC token |
| `variables` | List by name of [`variables`](#variables) elements | Repository variables |

### `actions.permissions`

| Key | Value | Meaning | Settings page item |
|---|---|---|---|
| `enabled` | `true` / `false` | Whether GitHub Actions is enabled for this repository. When `false`, the other three keys cannot be written | The "Actions permissions" area of the "General" page under "Actions" |
| `allowed_actions` | `all` / `local_only` / `selected` | The range of actions and reusable workflows allowed to run. Writing it also enables Actions | The "Actions permissions" area. The choice for `selected` is "Allow *OWNER*, and select non-*OWNER*, actions and reusable workflows" |
| `selected_actions` | The three keys below (all required) | What is allowed with `allowed_actions: selected`. Write it only with `selected`, where it is required | |
| `selected_actions.github_owned_allowed` | `true` / `false` | Whether to allow actions created by GitHub | "Allow actions created by GitHub" |
| `selected_actions.verified_allowed` | `true` / `false` | Whether to allow actions provided by Marketplace verified creators | "Allow actions by Marketplace verified creators" |
| `selected_actions.patterns_allowed` | Whole list of strings | Patterns of the actions and reusable workflows to allow. `[]` to allow none | "Allow or block specified actions and reusable workflows" |
| `sha_pinning_required` | `true` / `false` | Whether to require actions to be pinned to a full-length commit SHA | "Require actions to be pinned to a full-length commit SHA" in the "Actions permissions" area |

Each value of `allowed_actions` allows the following range.

| Value of `allowed_actions` | What is allowed |
|---|---|
| `all` | All actions and reusable workflows |
| `local_only` | Local actions and reusable workflows only |
| `selected` | Only those that match the conditions written in `selected_actions` |

### `actions.workflow_permissions`

| Key | Value | Meaning | Settings page item |
|---|---|---|---|
| `default_workflow_permissions` | `read` / `write` | Default permission granted to the workflow `GITHUB_TOKEN` | The "Workflow permissions" area of the "General" page under "Actions" |
| `can_approve_pull_request_reviews` | `true` / `false` | Whether to allow GitHub Actions to create and approve pull requests | "Allow GitHub Actions to create and approve pull requests" in the "Workflow permissions" area |

### `actions.access`

Private repositories only. On the GitHub settings page, this corresponds to the "Access" area of the "General" page under "Actions".

| Key | Value | Meaning |
|---|---|---|
| `access_level` | `none` / `user` | The range in which workflows in other repositories can use the actions and reusable workflows of this repository. `none` allows none. `user` allows other private repositories owned by the same user |

### `actions.fork_pr_contributor_approval`

Public repositories only. On the GitHub settings page, this corresponds to the "Approval for running fork pull request workflows from contributors" area of the "General" page under "Actions".

| Key | Value | Meaning |
|---|---|---|
| `approval_policy` | One of the three values in the table below | The range of users whose workflows from fork pull requests need approval to run. Users with write access to the repository can approve |

Each value of `approval_policy` requires approval for the following users.

| Value of `approval_policy` | Users who need approval |
|---|---|
| `first_time_contributors_new_to_github` | Users who have never had a commit or pull request merged into this repository and who are new to GitHub |
| `first_time_contributors` | Users who have never had a commit or pull request merged into this repository |
| `all_external_contributors` | All users who are neither a member or owner of the repository nor a member of the organization |

### `actions.fork_pr_workflows_private_repos`

Private repositories only. All four keys are required. On the GitHub settings page, this corresponds to the "Fork pull request workflows" area of the "General" page under "Actions".

| Key | Value | Meaning |
|---|---|---|
| `run_workflows_from_fork_pull_requests` | `true` / `false` | Whether workflows triggered by fork pull requests can run. With only this key `true`, workflows run with a read-only `GITHUB_TOKEN` and without secrets. When `false`, write the other three as `false` too |
| `send_write_tokens_to_workflows` | `true` / `false` | Whether to give those workflows a `GITHUB_TOKEN` with write permission |
| `send_secrets_and_variables` | `true` / `false` | Whether those workflows can use secrets and variables |
| `require_approval_for_fork_pr_workflows` | `true` / `false` | Whether running those workflows requires approval from a user with write permission |

### `actions.artifact_and_log_retention`

On the GitHub settings page, this corresponds to the "Check, workflow run, status, artifact and log retention" area of the "General" page under "Actions".

| Key | Value | Meaning |
|---|---|---|
| `days` | Integer of `1` or more | Number of days to keep checks, workflow runs, commit statuses, artifacts, and logs. The maximum differs by repository. For repositories owned by a personal account, it is 90 days when public and 400 days when private. `reco show` shows it at the end of the `days` line |

### `actions.oidc_subject`

The form of the subject of the OIDC token that workflows use to authenticate to external clouds and other services. There is no item for it on the GitHub settings page. It corresponds to the value set with "Set the customization template for an OIDC subject claim for a repository" in the GitHub REST API.

| Key | Value | Meaning |
|---|---|---|
| `use_default` | `true` / `false` (required) | Whether to use a subject in GitHub's default form |
| `include_claim_keys` | Whole list of the keys in "Accepted keys" below (one or more) | The claim keys that make up the subject. The order you write them in matters. Write it only with `use_default: false`, where it is required |
| `use_immutable_subject` | `true` / `false` | Whether to use the form that includes the owner ID and the repository ID in the repository part of the subject |

#### Accepted keys

`include_claim_keys` accepts only the keys that GitHub accepts. GitHub does not publish the list of keys, so the following table lists the keys that the reco developer confirmed are accepted on a public repository of a personal account. reco does not check key names, so a key that GitHub does not accept goes unnoticed in `plan`, and `apply` ends as `failed`. The value on GitHub does not change in that case.

| Category | Keys |
|---|---|
| Keys used in the examples of GitHub's official documentation | `repo`, `context` |
| Repository | `repository`, `repository_id`, `repository_owner`, `repository_owner_id`, `repository_visibility` |
| Branch, tag, environment | `ref`, `ref_type`, `base_ref`, `head_ref`, `environment`, `environment_node_id` |
| Workflow | `workflow`, `workflow_ref`, `workflow_sha`, `job_workflow_ref`, `job_workflow_sha` |
| Run | `event_name`, `run_id`, `run_number`, `run_attempt`, `check_run_id`, `runner_environment` |
| Actor | `actor`, `actor_id` |
| Token | `aud`, `iss` |

GitHub's official documentation tells you to write the repository key as `repo`, not `repository`.

### `variables`

The elements of `actions.variables` (repository variables) and `environments[].variables` (environment variables) have the same keys. On the GitHub settings page, repository variables correspond to the "Variables" tab of the "Actions" page under "Secrets and variables", and environment variables correspond to the "Environment variables" area of an environment on the "Environments" page.

| Key | Value | Meaning |
|---|---|---|
| `name` | String (required) | Name of the variable. Write it with ASCII uppercase letters, digits, and `_` |
| `value` | String | Value of the variable. Required in an element without `state`. `""` cannot be written |
| `state` | `absent` | That no variable with that name exists. Cannot be written together with `value` |

## `environments`

On the GitHub settings page, this corresponds to the list of environments on the "Environments" page and the items of each environment.

| Key | Value | Meaning | Settings page item |
|---|---|---|---|
| `name` | String (required) | Name of the environment | The list of environments on the "Environments" page |
| `deployment_branch_policy.mode` | `all` / `protected_branches` / `selected` (required if you write `deployment_branch_policy`) | Restriction on the branches and tags that can deploy to the environment. `all` is no restriction, `protected_branches` is only branches with protection rules, `selected` is only branches and tags that match `patterns` | The choices "No restriction", "Protected branches only", and "Selected branches and tags" under "Deployment branches" |
| `deployment_branch_policy.patterns` | Whole list of elements with the two keys below | Patterns of the branches and tags allowed to deploy. Write it only with `mode: selected`, where it is required. `[]` to allow none | The list of patterns added under "Selected branches and tags" |
| `deployment_branch_policy.patterns[].type` | `branch` / `tag` (required) | Whether the pattern matches branches or tags | |
| `deployment_branch_policy.patterns[].name` | String (required) | Pattern of branch names or tag names (such as `release/*`) | |
| `reviewers` | Whole list of elements with the two keys below (up to 6) | The reviewers who can approve deployment jobs that use the environment. `[]` for no reviewers | "Required reviewers" |
| `reviewers[].type` | `User` (required) | Type of the reviewer | |
| `reviewers[].id` | Positive integer (required) | Numeric ID of the reviewer | |
| `prevent_self_review` | `true` / `false` | Whether to prevent the user who triggered a deployment job from approving their own job, even when they are a reviewer | "Prevent self-review" under "Required reviewers" |
| `wait_timer` | Integer from `0` to `43199` | Time to wait from when a deployment job is triggered until it runs, in minutes. `0` is no wait | "Wait timer" |
| `can_admins_bypass` | `true` / `false` | Whether administrators can deploy by bypassing the protection rules of the environment (such as required reviewers and the wait timer) | "Allow administrators to bypass configured protection rules" |
| `variables` | List by name of [`variables`](#variables) elements | Environment variables | The "Environment variables" area |
| `state` | `absent` | That no environment with that name exists. Cannot be written together with keys other than `name` | |

## `security`

Apart from `dependabot_alerts` and `dependabot_security_updates`, these can be written for public repositories only.

| Key | Value | Meaning | Settings page item |
|---|---|---|---|
| `dependabot_alerts` | `true` / `false` | Whether Dependabot alerts notify you of vulnerabilities in dependencies | The "Dependabot alerts" item on the "Advanced Security" page |
| `dependabot_security_updates` | `true` / `false` | Whether Dependabot security updates open pull requests that fix vulnerabilities | The "Dependabot security updates" item on the "Advanced Security" page |
| `secret_scanning` | `true` / `false` | Whether secret scanning detects secrets pushed to the repository | The "Secret Protection" item on the "Advanced Security" page |
| `secret_scanning_push_protection` | `true` / `false` | Whether the repository's push protection rejects pushes that contain secrets | The "Push protection" item in the "Secret Protection" area of the "Advanced Security" page |
| `private_vulnerability_reporting` | `true` / `false` | Whether vulnerabilities people find can be reported to the maintainers without being made public | The "Private vulnerability reporting" item on the "Advanced Security" page |
| `code_scanning_default_setup.state` | `configured` / `not-configured` | Whether CodeQL code scanning whose configuration GitHub decides (default setup) is configured or not configured | The "CodeQL analysis" row on the "Advanced Security" page |
| `code_scanning_default_setup.languages` | Whole list of language names (one or more) | Languages that default setup analyzes. Write them in GitHub's spelling, such as `actions`, `c-cpp`, `csharp`, `go`, `java-kotlin`, `javascript-typescript`, `python`, `ruby`, `swift` | The "Languages" area of the screen opened by "View CodeQL configuration" in the "CodeQL analysis" row |
| `code_scanning_default_setup.query_suite` | `default` / `extended` | The set of CodeQL queries that default setup uses (query suite) | The "Query suite" row in the "Scan settings" area of the same screen |
| `code_scanning_default_setup.threat_model` | `remote` / `remote_and_local` | The sources of input that default setup analyzes (threat model). `remote_and_local` also includes local input (files, command-line arguments, environment variables, and so on) | The "Threat model" row in the "Scan settings" area of the same screen |

## `rulesets`

Public repositories only. In an element without `state`, every key other than `state` is required. On the GitHub settings page, this corresponds to the "Rulesets" page.

| Key | Value | Meaning |
|---|---|---|
| `name` | String (required) | Name of the ruleset |
| `target` | `branch` / `tag` (required) | What the ruleset applies to. `branch` is branches, `tag` is tags |
| `enforcement` | `active` / `disabled` (required) | Whether the rules are enforced |
| `conditions.ref_name.include` | Whole list of patterns (required, `[]` allowed) | Branches or tags to target. With `target: branch`: `~DEFAULT_BRANCH` (the default branch), `~ALL` (all branches), or a pattern that starts with `refs/heads/` (such as `refs/heads/release/*`). With `target: tag`: `~ALL` (all tags), or a pattern that starts with `refs/tags/` (such as `refs/tags/v*`) |
| `conditions.ref_name.exclude` | Whole list of patterns (required, `[]` allowed) | Branches or tags to exclude from the target. The patterns you can write are the same as for `include` |
| `bypass_actors` | Whole list of [`bypass_actors`](#rulesetsbypass_actors) elements (required, `[]` allowed) | Actors that can bypass the rules |
| `rules` | Whole list of [`rules`](#rulesetsrules) elements (required, `[]` allowed) | Rules to enforce. Only one of each `type` |
| `state` | `absent` | That no ruleset with that name exists. Cannot be written together with keys other than `name` |

### `rulesets[].bypass_actors`

| Key | Value | Meaning |
|---|---|---|
| `actor_type` | `RepositoryRole` / `User` / `Integration` / `DeployKey` (required) | Type of the actor |
| `actor_id` | Integer (required except for `DeployKey`) | Numeric ID of the actor. For `RepositoryRole`, one of `2`, `4`, `5`. Do not write it for `DeployKey` |
| `bypass_mode` | `always` / `pull_request` / `exempt` (required) | How the actor bypasses. `pull_request` is for `target: branch` only. `DeployKey` allows `always` only |

### `rulesets[].rules`

Write `type` in each element, and also write `parameters` for a `type` whose `parameters` column says "Required". "Name on the settings page" is the name of the rule on GitHub's ruleset settings page.

| `type` | Name on the settings page | Rule enforced | `parameters` | Allowed `target` |
|---|---|---|---|---|
| `creation` | Restrict creations | Only the actors written in `bypass_actors` can create the branch or tag. The repository owner cannot create it either unless written there | Not written | `branch`, `tag` |
| `update` | Restrict updates | Only the actors written in `bypass_actors` can update the branch or tag. The repository owner cannot update it either unless written there | Not written | `branch`, `tag` |
| `deletion` | Restrict deletions | Restricts deletion of the branch or tag | Not written | `branch`, `tag` |
| `required_linear_history` | Require linear history | Merge commits cannot be pushed | Not written | `branch`, `tag` |
| `required_deployments` | Require deployments to succeed before merging | Requires successful deployments to environments | [Required](#required_deployments-parameters) | `branch`, `tag` |
| `required_signatures` | Require signed commits | Only commits with verified signatures can be pushed | Not written | `branch`, `tag` |
| `pull_request` | Require a pull request before merging | Requires changes to go through a pull request | [Required](#pull_request-parameters) | `branch` |
| `required_status_checks` | Require status checks to pass before merging | Requires status checks to pass | [Required](#required_status_checks-parameters) | `branch`, `tag` |
| `non_fast_forward` | Block force pushes | Restricts force pushes | Not written | `branch`, `tag` |
| `code_scanning` | Require code scanning results | Requires code scanning results | [Required](#code_scanning-parameters) | `branch` |

### `required_deployments` parameters

| Key | Value | Meaning |
|---|---|---|
| `required_deployment_environments` | Whole list of environment names (required, `[]` allowed) | Environments that must have a successful deployment before a push to the target branch. Write each name exactly as the environment on GitHub, including case |

### `pull_request` parameters

| Key | Value | Meaning |
|---|---|---|
| `required_approving_review_count` | Integer from `0` to `10` (required) | Number of approvals needed before merging |
| `dismiss_stale_reviews_on_push` | `true` / `false` (required) | Whether to dismiss earlier approvals when a new commit is pushed |
| `require_code_owner_review` | `true` / `false` (required) | Whether a pull request that changes files with a designated code owner requires that code owner's approval |
| `require_last_push_approval` | `true` / `false` (required) | Whether the last push must be approved by someone other than the person who pushed it |
| `required_review_thread_resolution` | `true` / `false` (required) | Whether all conversations on the code must be resolved before merging |
| `allowed_merge_methods` | Whole list of `merge` / `squash` / `rebase` (required, one or more) | Methods by which pull requests can be merged |
| `require_extra_approval_for_unattributed_changes` | `true` / `false` (required) | Whether a Copilot pull request with no human collaborator requires one more approval |

### `required_status_checks` parameters

| Key | Value | Meaning |
|---|---|---|
| `required_status_checks` | Whole list of elements with the two keys below (required, `[]` allowed) | Status checks that must pass |
| `required_status_checks[].context` | String (required) | Name of the status check. Write the name exactly as it appears in the list of checks on a pull request |
| `required_status_checks[].integration_id` | Positive integer | ID of the GitHub App allowed to send the check. GitHub Actions is `15368`. When omitted, the check is accepted from any source |
| `strict_required_status_checks_policy` | `true` / `false` (required) | Whether the pull request branch must be tested again with the latest contents of the target branch |
| `do_not_enforce_on_create` | `true` / `false` (required) | Whether to allow the target branch to be created even when the checks have not passed |

### `code_scanning` parameters

| Key | Value | Meaning |
|---|---|---|
| `code_scanning_tools` | Whole list of elements with the three keys below (required, one or more) | Code scanning tools whose results are required before the target branch is updated |
| `code_scanning_tools[].tool` | String (required) | Name of the tool. `CodeQL` to require the results of CodeQL default setup. Case-sensitive. Neither reco nor GitHub checks the name, so with a misspelled name the tool's results may never arrive and the target branch may become impossible to update |
| `code_scanning_tools[].alerts_threshold` | `none` / `errors` / `errors_and_warnings` / `all` (required) | The severity from which results that raise alerts block the update |
| `code_scanning_tools[].security_alerts_threshold` | `none` / `critical` / `high_or_higher` / `medium_or_higher` / `all` (required) | The severity from which results that raise security alerts block the update |

## References

The documents in this repository listed below are written in Japanese.

- [Configuration specification](../../spec/configuration.md): Keys and values, required and optional keys, how lists are read (section 2.1)
- [GitHub API research](../../research/README.md): The REST API fields that the configuration keys correspond to, and the sources of the item names on the GitHub settings page
- [Update a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#update-a-repository): The meaning of the values of `general`, and of `secret_scanning` and `secret_scanning_push_protection` in `security`
- [REST API endpoints for GitHub Actions permissions](https://docs.github.com/en/rest/actions/permissions?apiVersion=2026-03-10): The meaning of the values of `permissions`, `workflow_permissions`, `access`, `fork_pr_contributor_approval`, `fork_pr_workflows_private_repos`, and `artifact_and_log_retention` in `actions`
- [Set the customization template for an OIDC subject claim for a repository](https://docs.github.com/en/rest/actions/oidc?apiVersion=2026-03-10#set-the-customization-template-for-an-oidc-subject-claim-for-a-repository): The meaning of the values of `actions.oidc_subject`
- [GitHub Actions OIDC API](../../research/actions-oidc.md): The keys GitHub accepts and does not accept in `include_claim_keys` (chapter 2)
- [REST API endpoints for GitHub Actions variables](https://docs.github.com/en/rest/actions/variables?apiVersion=2026-03-10): The rules for names and values of `actions.variables` and `environments[].variables`
- [Create or update an environment](https://docs.github.com/en/rest/deployments/environments?apiVersion=2026-03-10#create-or-update-an-environment): The meaning of the values of `environments`
- [Create a deployment branch policy](https://docs.github.com/en/rest/deployments/branch-policies?apiVersion=2026-03-10#create-a-deployment-branch-policy): `name` and `type` of the elements of `deployment_branch_policy.patterns`
- [Enable vulnerability alerts](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#enable-vulnerability-alerts): The operation that `security.dependabot_alerts` corresponds to. The key is taken from the feature name "Dependabot alerts" and differs from the API name (`vulnerability-alerts`)
- [Enable Dependabot security updates](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#enable-dependabot-security-updates): The operation that `security.dependabot_security_updates` corresponds to
- [Enable private vulnerability reporting for a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#enable-private-vulnerability-reporting-for-a-repository): The operation that `security.private_vulnerability_reporting` corresponds to
- [Update a code scanning default setup configuration](https://docs.github.com/en/rest/code-scanning/code-scanning?apiVersion=2026-03-10#update-a-code-scanning-default-setup-configuration): The operation that the four keys of `security.code_scanning_default_setup` correspond to, and the language names that can be written in `languages`
- [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset): The meaning of the values of `rulesets`
- [GitHub Rules API](../../research/rules.md): The sources of the rule names on the settings page (section 8.2)
