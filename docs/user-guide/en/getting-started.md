# Getting Started

Change one setting of one repository with reco.

## What you need

- `reco`, installed by following [Installation](installation.md)
- The GitHub CLI (`gh`) logged in to github.com. reco uses the `gh` token
- A GitHub repository on which you have the Admin role

Replace `example/project-a` below with your own repository (in the form `OWNER/REPO`), both in the commands and in `reco.yaml`.

## Check the current settings

Use `show` to display the current settings of the repository.

```bash
$ reco show --repo example/project-a
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: false
      allow_auto_merge: false
      allow_squash_merge: true
      ...
    actions:
      ...
    security:
      dependabot_alerts: true
      dependabot_security_updates: true
      ...
```

The example omits parts with `...`. The output has the same structure as the configuration file. Here, the repository has `delete_branch_on_merge` under `general` (whether to delete the head branch automatically after a pull request is merged) set to `false`, and you will change it to `true`.

## Write your first configuration file

Create the configuration file `reco.yaml`, copy the output of `show` into it, delete the lines of every setting other than `delete_branch_on_merge`, and change the value to `true`.

```yaml
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: true
```

## Check the plan

Use `plan` to show the plan, which compares the configuration file with the current settings.

```bash
$ reco plan
Reading example/project-a (1 of 1)...
Configuration: ./reco.yaml

Repository: example/project-a
  general.delete_branch_on_merge: false -> true

Plan: 1 repository to update, 1 change
Repositories checked: 1
```

`general.delete_branch_on_merge: false -> true` means that the current value on GitHub is `false` and the value in the configuration file is `true`. Once you have checked the difference from the current settings, apply it.

## Approve and apply

When you run `apply`, it shows a plan in the same form as `plan` and asks for approval. If the plan is what you intend, type `y` and press Enter.

```bash
$ reco apply
Reading example/project-a (1 of 1)...
Configuration: ./reco.yaml

Repository: example/project-a
  general.delete_branch_on_merge: false -> true

Plan: 1 repository to update, 1 change
Repositories checked: 1

Apply these changes? [y/N]: # <- type y
```

The setting of the `example/project-a` repository is then changed as follows.

```bash
Apply these changes? [y/N]: y
Applying changes...
example/project-a: applying general.delete_branch_on_merge...
  example/project-a: completed

Apply complete.
Repositories completed: 1
```

If you type anything other than `y` or `yes` when asked for approval, reco exits without changing anything.

## Check that it was applied

Run `plan` again.

```bash
$ reco plan
Reading example/project-a (1 of 1)...
No changes.
Repositories checked: 1
```

This time there is no difference between the current settings and the configuration file, so `No changes.` is shown.

## If you want to undo the change

To undo it, change `delete_branch_on_merge` in `reco.yaml` back to the original value (`false` in this example) and run `apply` again.

## References

- [Installation](installation.md): How to install `reco`
- [Configuration](configuration.md): The other settings you can manage, and how settings you do not write are treated
- [Commands](commands.md): How to read the output of each command, and the input accepted as approval
- [Authentication](authentication.md): When reco uses the `gh` token, how to pass a token in an environment variable, and the role the token owner needs
- [Operations](operations.md): How to add repositories to manage
- [Troubleshooting](troubleshooting.md): What to do when reco stops with an error
