# Safety

reco applies to GitHub only the changes you approved, and when it cannot confirm that a setting can be changed as approved, it stops without changing it. reco follows the rules below for every setting.

## Settings you do not write are not changed

reco changes only the settings whose values you write in the configuration file. Settings you do not write keep their current values.

reco deletes an environment, a variable, or a ruleset only when you write `state: absent` in the configuration file. Removing the element from the configuration file does not delete it on GitHub. For settings where the list you write becomes the whole list, such as topics and the rules of a ruleset, elements you do not write are removed by `apply`.

When a setting you wrote is changed, GitHub may change or delete other settings along with it. reco shows this on the `Side effect:` lines of the plan and asks you to approve it as part of the plan.

## Only what you approved is changed

`apply` shows the plan and asks for approval, and changes no setting until you approve. The plan shows the current value and the value after the change, the values that will be deleted, and the settings that change along with them. After approval, reco never swaps the target repositories or the contents of the changes.

## Changes start only after reco confirms they can be made safely

Before asking for approval, `apply` reads the whole configuration file and reads the settings of every target repository from GitHub. If it finds any one of the following, it stops without asking for approval and without changing any repository.

- A mistake in the configuration file
- A repository that cannot be read
- A change that cannot be made in the repository's current state (a change with an `Applicability: not applicable` line in the plan)

## reco stops if a setting changed after approval

Just before each update, reco checks that the related settings are still what you approved. If another person or system changed a setting after approval, reco stops without starting that update or any update after it. This keeps reco from overwriting or deleting a value it did not show before approval.

Even so, if a setting is changed in the brief interval between the check and the update, reco may not notice. Do not change the settings of the same repository by other means while `apply` is running.

## Nothing more is changed after a problem

When an update fails, or reco finds that the value after an update does not match the configuration file, it updates neither the remaining changes nor the repositories that follow. When it cannot tell whether GitHub accepted an update, it stops without sending the update again.

Changes that were already applied are not rolled back. What to do after reco stops is in [Troubleshooting](troubleshooting.md#apply-stopped-partway).

## A change is completed only after it is confirmed

reco does not treat a change as `completed` just because GitHub accepted the update. It reads the settings again and confirms that they match the configuration file, and that the settings that could change along with the update have not changed, apart from those shown as `Side effect:`. Only then does it report the change as completed.

## The token is not exposed

reco uses the token only to access GitHub. It does not save the token to a file or show it in output or errors. When you specify a renamed or transferred repository by its old name, reco stops with an error so that the token is not sent to an unintended destination.

The values of repository variables and environment variables are shown as they are in `show` and in the plan. Put secret information in secrets, not in variables.

## When you use `--auto-approve`

`apply` with `--auto-approve` does not ask for approval and starts changing settings right after it shows the plan. Every applicable change, including deletions and changes with `Side effect:` lines, runs **before a person reads the plan**. The other rules are the same as without the option.

Even with the same configuration file, the plan changes when the settings on GitHub change. For example, if you wrote `state: absent` for something that has not been deleted yet, contents that another person added to it afterward are deleted with it, without confirmation. When you use `--auto-approve`, check the plan with `plan` just before, or narrow the target with `--repo`.

Pass the token in an environment variable. Otherwise reco uses the token of the active `gh` account and does not show which account makes the changes ([Authentication](authentication.md)).

## References

The documents below are written in Japanese.

- [Requirements](../../spec/requirements.md): The full conditions of the rules in this document (invariants INV-001 to INV-005, reporting inapplicable changes together FR-008, interactive approval and automatic approval FR-009, rechecking the preconditions of a change after approval FR-010, confirmation after a change FR-012, not rolling back applied changes automatically FR-013, keeping credentials secret QR-001)
- [CLI specification](../../spec/cli.md): Handling of credentials (chapter 3), `apply` stopping when a change is not applicable, the ways to approve (including `--auto-approve`), not swapping the targets or the contents of changes after approval, stopping when something changed after approval, and neither updating the rest nor rolling back when a change does not complete (chapter 4), not following redirects (chapter 5)
- [Output specification](../../spec/output.md): Showing the values of repository variables and environment variables (chapter 2), how side effects and inapplicable changes are shown (section 3.4)
- [Architecture](../../design/architecture.md): Why reco does not follow redirects (section 5.2), the update method that leaves unwritten settings unchanged (section 5.3), not resending an update whose outcome is unknown (section 6.2)
- [Settings Design](../../design/settings/README.md): For each setting, the settings that change along with it, the conditions under which it is not applicable, what is checked just before an update, and the conflicts that cannot be prevented
