# Configuration

reco reads a YAML configuration file that holds the setting values for each repository, compares it with the settings on GitHub, and changes the settings to the values you wrote. This document shows how to write the configuration file, organized by goal. All the keys and values you can write are listed in [Configuration Reference](configuration-reference.md).

## Location and structure of the configuration file

By default, reco reads `reco.yaml` in the current directory. To use a file in another location, specify it as in `reco plan --config path/to/file.yaml`.

The root of the configuration file holds only `repositories`. Under it, for each repository, write `name` in the form `OWNER/REPO` and the settings you want to manage.

```yaml
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: true

  - name: example/project-b
    general:
      delete_branch_on_merge: false
    security:
      dependabot_alerts: true
```

Settings are written under the following five keys. You can choose the settings to manage separately for each repository.

| Key | Settings |
|---|---|
| `general` | Merge methods, repository description and topics, features such as Issues, the default branch |
| `actions` | Which GitHub Actions may run, workflow permissions, variables |
| `environments` | Deployment environments, with their protection rules and variables |
| `security` | Dependabot, secret scanning, CodeQL default setup |
| `rulesets` | Rulesets that protect branches or tags |

## Rules common to every setting

reco changes only the settings whose values you write in the configuration file. Settings you do not write keep their current values. **Removing a line from the configuration file does not restore the value on GitHub.** To change a value, write the value you want instead of removing the line.

There are two kinds of lists, which differ in what happens when you remove an element. The tables in [Configuration Reference](configuration-reference.md) show which kind each list is.

| List | Applies to | When you remove an element from the list |
|---|---|---|
| **List by name** | Environments, variables, rulesets | It stays on GitHub. To delete it, write `state: absent` in the element |
| **Whole list** | Topics, environment reviewers, the rules of a ruleset, and so on | The list you write becomes the whole list on GitHub, so `apply` removes the element from GitHub as well |

You can check the current values with `reco show --repo OWNER/REPO`. The output has the same structure as the configuration file, so you can copy the lines of the settings you want to manage as they are.

If the file is written incorrectly, reco shows where the mistake is and why, and exits before accessing GitHub. Even when the file is written correctly, if a setting cannot be applied in the repository's current state, `plan` shows the reason and how to fix it ([Troubleshooting](troubleshooting.md#plan-cannot-be-applied-is-shown)). `plan` also shows, on `Side effect:` lines, the other settings GitHub changes along with a setting you wrote. You do not need to learn the rules for combinations beforehand. Write the file and run `plan` to check.

## Use completion and validation in your editor

When you write the following comment at the top of the configuration file, editors that use YAML Language Server (such as the YAML extension for Visual Studio Code) complete keys, show key descriptions, and point out misspelled keys and values of the wrong type. reco skips this line.

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/tmknom/reco/vX.Y.Z/schema/configuration.schema.json
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: true
```

Replace `vX.Y.Z` with the version of reco you use. If `reco --version` shows `1.2.3`, write `v1.2.3`. When the version is older than reco, the editor marks new keys as mistakes, and when it is newer, the editor completes keys that reco does not accept, so update this line whenever you update reco.

In JetBrains IDEs, write the same URL in the form `# $schema: <URL>`.

reco rejects some files even when the editor points out nothing. For mistakes such as writing other keys in an element with `state: absent`, or writing two rules of the same `type` in one ruleset, `reco plan` shows where the mistake is and why.

## Find how to write a setting by goal

| What you want to do | Keys to write |
|---|---|
| [Restrict the merge methods](#restrict-the-merge-methods) | `general.allow_squash_merge` and others |
| [Set the commit message for merges](#set-the-commit-message-for-merges) | `general.squash_merge_commit`, `general.merge_commit` |
| [Delete branches after merge and allow auto-merge](#delete-branches-after-merge-and-allow-auto-merge) | `general.delete_branch_on_merge`, `general.allow_auto_merge` |
| [Change the default branch](#change-the-default-branch) | `general.default_branch` |
| [Set the description, homepage, and topics](#set-the-description-homepage-and-topics) | `general.description`, `general.homepage`, `general.topics` |
| [Disable features you do not use](#disable-features-you-do-not-use) | `general.has_issues` and others |
| [Limit which actions can run](#limit-which-actions-can-run) | `actions.permissions` |
| [Limit `GITHUB_TOKEN` to read permissions](#limit-github_token-to-read-permissions) | `actions.workflow_permissions` |
| [Manage variables that workflows read](#manage-variables-that-workflows-read) | `actions.variables` |
| [Create an environment and limit the branches that can deploy](#create-an-environment-and-limit-the-branches-that-can-deploy) | `environments[].deployment_branch_policy` |
| [Require approval for deployments](#require-approval-for-deployments) | `environments[].reviewers` and others |
| [Give each environment its own variables](#give-each-environment-its-own-variables) | `environments[].variables` |
| [Delete an environment](#delete-an-environment) | `environments[].state` |
| [Alert on vulnerable dependencies and open pull requests that fix them](#alert-on-vulnerable-dependencies-and-open-pull-requests-that-fix-them) | `security.dependabot_alerts`, `security.dependabot_security_updates` |
| [Block pushes that contain secrets](#block-pushes-that-contain-secrets) | `security.secret_scanning`, `security.secret_scanning_push_protection` |
| [Accept vulnerability reports privately](#accept-vulnerability-reports-privately) | `security.private_vulnerability_reporting` |
| [Analyze code with CodeQL](#analyze-code-with-codeql) | `security.code_scanning_default_setup` |
| [Protect the default branch](#protect-the-default-branch) | `rulesets` |
| [Protect release tags](#protect-release-tags) | `rulesets` |
| [Bring an existing ruleset under management](#bring-an-existing-ruleset-under-management) | `rulesets` |
| [Delete a ruleset](#delete-a-ruleset) | `rulesets[].state` |

For the keys of settings that are not here, look in [Configuration Reference](configuration-reference.md). The examples below show only the inside of a repository element. In an actual configuration file, write them after `- name: OWNER/REPO` under `repositories`.

## Pull requests and merging

Write these under `general`. The list of keys is in [`general` in Configuration Reference](configuration-reference.md#general).

### Restrict the merge methods

Decide, for each of squash merge, merge commit, and rebase merge, whether pull requests can be merged that way. The following example allows squash merge only.

```yaml
    general:
      allow_squash_merge: true
      allow_merge_commit: false
      allow_rebase_merge: false
```

GitHub does not accept disabling all three, so set at least one to `true`.

### Set the commit message for merges

Write the form of the commit message that GitHub fills in first when merging with squash merge or merge commit, as a pair of a title (`title`) and a body (`message`). The following example makes the squash merge commit message the title and body of the pull request.

```yaml
    general:
      allow_squash_merge: true
      squash_merge_commit:
        title: PR_TITLE
        message: PR_BODY
```

Write the form for merge commits in `merge_commit` in the same way. The combinations of values you can write are in [Configuration Reference](configuration-reference.md#squash_merge_commit-and-merge_commit).

### Delete branches after merge and allow auto-merge

```yaml
    general:
      delete_branch_on_merge: true
      allow_auto_merge: true
      allow_update_branch: true
```

`delete_branch_on_merge` deletes the head branch automatically after a merge, and `allow_auto_merge` allows auto-merge for pull requests. `allow_update_branch` suggests updating the branch of a pull request that is behind its base branch.

### Change the default branch

```yaml
    general:
      default_branch: main
```

reco does not create branches. Push the branch with the name you write to GitHub beforehand.

Changing the default branch also changes the target of new pull requests and the branch on which scheduled workflows run. `plan` adds a `Note:` line to this change to tell you.

## Repository profile and features

Write these under `general`. The list of keys is in [`general` in Configuration Reference](configuration-reference.md#general).

### Set the description, homepage, and topics

```yaml
    general:
      description: "Declare GitHub repository settings in YAML"
      homepage: "https://example.com/project-a"
      topics:
        - cli
        - github
```

Write `""` to clear the description or the homepage, and `topics: []` to remove all topics. `topics` is a whole list, so names that are on GitHub but not written are removed by `apply`.

> [!WARNING]
> By GitHub's design, topic names are public even when they are set on a private repository. Do not use information you want to keep private as a name.

### Disable features you do not use

```yaml
    general:
      has_issues: true
      has_projects: false
      has_wiki: false
```

A feature set to `false` can no longer be used from the GitHub UI. For Issues and Wiki, disabling does not delete the existing issues and pages, and they can be used again when you set the value back to `true`.

## GitHub Actions

Write these under `actions`. The list of keys is in [`actions` in Configuration Reference](configuration-reference.md#actions).

### Limit which actions can run

The following example allows only actions created by GitHub and the actions listed individually, and requires pinning to a commit SHA.

```yaml
    actions:
      permissions:
        allowed_actions: selected
        selected_actions:
          github_owned_allowed: true
          verified_allowed: false
          patterns_allowed:
            - "example/deploy-action@*"
        sha_pinning_required: true
```

Choose `allowed_actions` from `all` (everything), `local_only` (local ones only), and `selected` (only the selected ones). Write `selected_actions` only with `selected`, and write all three of its keys.

To disable GitHub Actions itself, write only `enabled: false` in `permissions`.

```yaml
    actions:
      permissions:
        enabled: false
```

### Limit `GITHUB_TOKEN` to read permissions

```yaml
    actions:
      workflow_permissions:
        default_workflow_permissions: read
        can_approve_pull_request_reviews: false
```

`default_workflow_permissions` is the default permission of the workflow `GITHUB_TOKEN`, and `can_approve_pull_request_reviews` is whether GitHub Actions may create and approve pull requests.

### Manage variables that workflows read

List, by name, the repository variables that workflows read as `vars.<name>`.

```yaml
    actions:
      variables:
        - name: GO_VERSION
          value: "1.27"
        - name: DEPLOY_REGION
          value: ap-northeast-1
        - name: LEGACY_FLAG
          state: absent
```

Write names with uppercase letters, digits, and `_`. Quote values that look like a number, a boolean, or a date, such as `1.27` or `true`.

To delete a variable, write `state: absent` instead of `value` rather than removing the line. If you only remove the line, the variable stays on GitHub.

Values appear as they are in the output of `show` and `plan`. Put secret information such as tokens and passwords in secrets, not in variables.

## Deployment environments

Under `environments`, list environments by name. The list of keys is in [`environments` in Configuration Reference](configuration-reference.md#environments).

### Create an environment and limit the branches that can deploy

If an environment with the name you write does not exist on GitHub, reco creates it. The following example limits deployments to `production` to branches with protection rules, and deployments to `staging` to the `main` branch and tags that start with `v`.

```yaml
    environments:
      - name: production
        deployment_branch_policy:
          mode: protected_branches
      - name: staging
        deployment_branch_policy:
          mode: selected
          patterns:
            - type: branch
              name: "main"
            - type: tag
              name: "v*"
```

Choose `mode` from `all` (no restriction), `protected_branches` (only branches with protection rules), and `selected` (only branches and tags that match `patterns`). `patterns` is a whole list. A name that starts with `*` cannot be read unless it is quoted, so write pattern names in quotes.

By GitHub's design, in a repository with no branch that has protection rules, every branch can deploy even with `protected_branches`.

### Require approval for deployments

Require a reviewer's approval before a deployment job that uses the environment runs.

```yaml
    environments:
      - name: production
        reviewers:
          - type: User
            id: 583231
          - type: User
            id: 1234567
        prevent_self_review: true
        wait_timer: 30
        can_admins_bypass: false
```

`reviewers` is a whole list, and the deployment job proceeds when one of the reviewers approves. Write the numeric ID in `id`, not the login. You can copy the IDs of the current reviewers from the output of `reco show`, and look up the ID of someone who is not a reviewer yet with `gh api users/<login> --jq .id`.

Write the other three keys only as needed.

- **`prevent_self_review`**: Prevents the person who triggered a deployment job from approving their own job. If you set it to `true` when there is only one reviewer, nobody can approve the jobs that reviewer triggers
- **`wait_timer`**: The time to wait before the deployment job runs, in minutes
- **`can_admins_bypass`**: When `false`, administrators cannot bypass these protection rules either

By GitHub's design, required reviewers and the wait timer cannot be set on private repositories owned by GitHub Free, Pro, or Team accounts.

### Give each environment its own variables

For each environment, list the environment variables that jobs using the environment read as `vars.<name>`.

```yaml
    environments:
      - name: production
        variables:
          - name: REGION
            value: ap-northeast-1
      - name: staging
        variables:
          - name: REGION
            value: us-west-2
```

They are written and deleted in the same way as [repository variables](#manage-variables-that-workflows-read).

### Delete an environment

If you only remove the element, the environment stays on GitHub. To delete it, write only `name` and `state: absent`.

```yaml
    environments:
      - name: legacy
        state: absent
```

> [!WARNING]
> GitHub deletes the variables and secrets of an environment along with the environment. `plan` shows the names and values of the variables and the names of the secrets that will be deleted on `Side effect:` lines. Secret values cannot be recovered once deleted.

Before you delete an environment, fix the workflows that refer to it. If a workflow runs while a reference remains, GitHub creates an environment with the same name that has neither protection rules nor secrets, and the job runs in that environment.

## Security

Write these under `security`. The list of keys is in [`security` in Configuration Reference](configuration-reference.md#security). Apart from the two Dependabot keys, they can be written only for public repositories.

### Alert on vulnerable dependencies and open pull requests that fix them

```yaml
    security:
      dependabot_alerts: true
      dependabot_security_updates: true
```

Dependabot security updates can be enabled only in a repository where Dependabot alerts are enabled, so write the two together.

### Block pushes that contain secrets

```yaml
    security:
      secret_scanning: true
      secret_scanning_push_protection: true
```

`secret_scanning` detects secrets that were pushed, and `secret_scanning_push_protection` rejects pushes that contain secrets. Push protection can be enabled only in a repository where secret scanning is enabled, so write the two together.

### Accept vulnerability reports privately

```yaml
    security:
      private_vulnerability_reporting: true
```

### Analyze code with CodeQL

Configure CodeQL code scanning whose configuration GitHub decides (default setup).

```yaml
    security:
      code_scanning_default_setup:
        state: configured
```

If you write only `state: configured`, GitHub chooses the languages to analyze and the other options. To decide them yourself, add `languages`, `query_suite`, and `threat_model`.

```yaml
    security:
      code_scanning_default_setup:
        state: configured
        languages: ["actions", "go"]
        query_suite: extended
```

`languages` is a whole list, so languages you do not write are no longer analyzed. Default setup cannot be configured in a repository where GitHub Actions is disabled. An `apply` that configures default setup with `languages` from the not-configured state, or that adds a language or changes `query_suite` or `threat_model`, takes about one to two minutes while GitHub validates the configuration.

Once default setup is configured, GitHub stops processing CodeQL analysis results uploaded from elsewhere, such as workflows you prepared yourself (advanced setup). In a repository that uses CodeQL with advanced setup, check the GitHub settings page before you configure default setup.

## Protecting branches and tags

Under `rulesets`, list by name the rulesets that restrict operations on branches or tags. The list of keys is in [`rulesets` in Configuration Reference](configuration-reference.md#rulesets). Rulesets can be written only for public repositories.

**What you write for a ruleset becomes the whole ruleset.** Rules and bypass actors that are in the ruleset on GitHub but not in the configuration file are removed by `apply`. reco does not fill in what you leave out with default values, so write every ruleset key and rule parameter that the tables in Configuration Reference mark as required.

### Protect the default branch

The following example requires, for changes to the default branch, a pull request with one approval and a successful `test` check, and blocks branch deletion and force pushes.

```yaml
    rulesets:
      - name: protect-default-branch
        target: branch
        enforcement: active
        conditions:
          ref_name:
            include: ["~DEFAULT_BRANCH"]
            exclude: []
        bypass_actors: []
        rules:
          - type: pull_request
            parameters:
              required_approving_review_count: 1
              dismiss_stale_reviews_on_push: true
              require_code_owner_review: false
              require_last_push_approval: false
              required_review_thread_resolution: true
              allowed_merge_methods: [squash]
              require_extra_approval_for_unattributed_changes: false
          - type: required_status_checks
            parameters:
              required_status_checks:
                - context: "test"
              strict_required_status_checks_policy: true
              do_not_enforce_on_create: false
          - type: deletion
          - type: non_fast_forward
```

Starting from this example, adjust the following points for your repository.

- **Target branches**: Write them in `include`. `~DEFAULT_BRANCH` is the default branch and `~ALL` is every branch. Write an individual branch starting from `refs/heads/`, as in `refs/heads/release/*`
- **Rules**: Remove the whole element of a rule you do not need, and add other rules chosen from [`rules` in Configuration Reference](configuration-reference.md#rulesetsrules)
- **Check names**: In `context`, copy the name of a check that actually ran on a pull request to that branch
- **Merge methods**: Match `allowed_merge_methods` to the merge methods enabled in `general`

> [!WARNING]
> reco does not check whether a check with the name you wrote actually runs, or whether the merge methods you allowed are enabled in `general`. If you require a check that never runs, pull requests to the target branch can no longer be merged. Merging may also be impossible if you allow only merge methods that are disabled in `general`.

### Protect release tags

For a tag ruleset, write `target: tag` and write patterns starting from `refs/tags/`. The following example applies the `deletion` and `non_fast_forward` rules to tags that start with `v`.

```yaml
    rulesets:
      - name: protect-release-tags
        target: tag
        enforcement: active
        conditions:
          ref_name:
            include: ["refs/tags/v*"]
            exclude: []
        bypass_actors: []
        rules:
          - type: deletion
          - type: non_fast_forward
```

### Bring an existing ruleset under management

For a ruleset that already exists on GitHub, copy its element from the `rulesets` output of `reco show` into the configuration file. The output uses the same keys and values as the configuration file, so `plan` shows no difference for that ruleset after you copy it. However, a ruleset whose output has an `unavailable` comment, or one with a value that cannot be written in the configuration file, such as `enforcement: evaluate`, cannot be brought in as it is.

### Delete a ruleset

If you only remove the element, the ruleset stays on GitHub. To delete it, write only `name` and `state: absent`.

```yaml
    rulesets:
      - name: legacy
        state: absent
```

## Common mistakes

When the configuration file has a mistake, reco shows where it is (line and column) and why, and exits before accessing GitHub. The mistakes you are most likely to make are as follows.

| Mistake | Example | Fix |
|---|---|---|
| Quoting a boolean | `allow_auto_merge: "true"` | Write `true` without quotes |
| A string value looks like a number or a boolean | `value: 1.27`, `topics: [2026]` | Quote it, as in `"1.27"` or `"2026"` |
| Not quoting a value that contains `:` or `#` | `description: reco: a CLI` | Quote it, as in `"reco: a CLI"` |
| Not quoting a value that starts with `*` | `name: *-release` | Quote it, as in `"*-release"` |
| Leaving a key empty to mean an empty list | `topics:`, `description:` | Write `topics: []` or `description: ""` |
| Using YAML anchors (`&`), aliases (`*`), or merge keys (`<<`) | `general: *defaults` | reco does not support them, so write the values for each repository |

## References

The documents in this repository listed below are written in Japanese.

- [Configuration specification](../../spec/configuration.md): Keys and values, the rules for combinations, how lists are read (section 2.1), the keys that cannot be written together with `state: absent` on an environment (section 11.6), ruleset parameters not being omittable (section 13.5)
- [Configuration Schema](../../../schema/configuration.schema.json): The definitions of keys, types, and allowed values that editors read
- [Configuration Policy](../../contributing/configuration-policy.md): How the Configuration Schema is published, and which rules the schema expresses and which it does not (chapter 9)
- [YAML Language Server](https://github.com/redhat-developer/yaml-language-server): Specifying a schema with a comment at the top of the file
- [Settings Design](../../design/settings/README.md): The conditions under which a setting is not applicable, the settings that change along with a setting you wrote, and the changes to which `plan` adds `Note:`
- [GitHub API research](../../research/README.md): The settings available for each visibility, topic names being public, the plans on which required reviewers and the wait timer can be set for private repositories, deleting an environment also deleting its variables and secrets, GitHub creating an environment when a workflow that refers to a nonexistent environment runs, and the rules and targets that rulesets accept
