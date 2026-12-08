package observationview

import (
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestWriteEnvironments(t *testing.T) {
	unprotected := observation.EnvironmentProtection{
		WaitTimer: observation.Observed(0), ReviewerSet: observation.Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: observation.Observed(false), AdminBypass: true,
	}
	// patternsOf は、patterns を一覧の全体として読んだ個別パターンの観測結果。
	patternsOf := func(patterns ...setting.DeploymentPattern) observation.SettingObservation[observation.DeploymentPatterns] {
		return observation.Observed(observation.DeploymentPatterns{Existing: patterns})
	}
	// ruleOf は、rule の担当者を持つ required_reviewers の保護ルールの担当者の集合の観測結果。
	ruleOf := func(rule setting.RequiredReviewers) observation.SettingObservation[setting.ReviewerSet] {
		return observation.Observed(setting.ReviewerSetOfRule(&rule))
	}
	allMode := observation.Observed(setting.DeploymentBranchPolicyAll)
	selectedMode := observation.Observed(setting.DeploymentBranchPolicySelected)
	// 変数の行の規則は TestWriteEnvironmentVariables が確かめるため、ここでは一つもない Environment にする
	noVariables := observation.Variables{Existing: []observation.Variable{}}
	// withoutVariables は、e に Environment Variable を一つも持たせない。
	withoutVariables := func(e observation.Environment) observation.Environment {
		return e.WithVariables(noVariables)
	}
	cases := []struct {
		name         string
		environments []observation.Environment
		want         string
	}{
		{
			name:         "no environments shows none as a comment on the key",
			environments: []observation.Environment{},
			want:         "    # environments: none\n",
		},
		{
			name: "environments are shown in the given order without sorting",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{Name: "staging", DeploymentBranchPolicyMode: allMode, Protection: unprotected}),
				withoutVariables(observation.Environment{Name: "production", DeploymentBranchPolicyMode: allMode, Protection: unprotected}),
			},
			want: "    environments:\n" +
				"      - name: \"staging\"\n        deployment_branch_policy:\n          mode: all\n        reviewers: []\n        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: true\n        # variables: none\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: all\n        reviewers: []\n        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: true\n        # variables: none\n",
		},
		{
			name: "protected_branches shows only the mode",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{Name: "staging", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyProtectedBranches), Protection: unprotected}),
			},
			want: "    environments:\n" +
				"      - name: \"staging\"\n        deployment_branch_policy:\n          mode: protected_branches\n        reviewers: []\n        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: true\n        # variables: none\n",
		},
		{
			name: "selected shows each pattern as the type and the quoted name",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{Name: "production", DeploymentBranchPolicyMode: selectedMode, Protection: unprotected}.WithDeploymentPatterns(patternsOf(
					setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"},
					setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: "v*"},
				))),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: selected\n          patterns:\n" +
				"            - type: branch\n              name: \"main\"\n" +
				"            - type: tag\n              name: \"v*\"\n        reviewers: []\n        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: true\n        # variables: none\n",
		},
		{
			name: "selected without patterns shows the empty sequence",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{Name: "production", DeploymentBranchPolicyMode: selectedMode, Protection: unprotected}.WithDeploymentPatterns(patternsOf())),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: selected\n          patterns: []\n        reviewers: []\n        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: true\n        # variables: none\n",
		},
		{
			name: "wait_timer is shown in minutes as a trailing comment and followed by can_admins_bypass",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{
					Name:                       "production",
					DeploymentBranchPolicyMode: allMode,
					Protection:                 observation.EnvironmentProtection{WaitTimer: observation.Observed(30), ReviewerSet: unprotected.ReviewerSet, PreventSelfReview: observation.Observed(false), AdminBypass: false},
				}),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: all\n        reviewers: []\n        prevent_self_review: false\n        wait_timer: 30 # minutes\n        can_admins_bypass: false\n        # variables: none\n",
		},
		{
			name: "reviewers are shown in the given order with the login as a trailing comment",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{
					Name:                       "production",
					DeploymentBranchPolicyMode: allMode,
					Protection: observation.EnvironmentProtection{WaitTimer: observation.Observed(0), PreventSelfReview: observation.Observed(false), ReviewerSet: ruleOf(setting.RequiredReviewers{
						Reviewers: []setting.Reviewer{
							{Type: setting.ReviewerUser, ID: 1234567},
							{Type: setting.ReviewerUser, ID: 583231},
						},
						Logins: map[setting.Reviewer]string{
							{Type: setting.ReviewerUser, ID: 583231}:  "octocat",
							{Type: setting.ReviewerUser, ID: 1234567}: "hubot",
						},
					})},
				}),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: all\n" +
				"        reviewers:\n" +
				"          - type: User\n            id: 1234567 # hubot\n" +
				"          - type: User\n            id: 583231 # octocat\n" +
				"        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: false\n" +
				"        # variables: none\n",
		},
		{
			name: "prevent_self_review follows the reviewers and precedes wait_timer",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{
					Name:                       "production",
					DeploymentBranchPolicyMode: allMode,
					Protection: observation.EnvironmentProtection{
						WaitTimer:         observation.Observed(5),
						ReviewerSet:       ruleOf(setting.RequiredReviewers{Reviewers: []setting.Reviewer{{Type: setting.ReviewerUser, ID: 7}}}),
						PreventSelfReview: observation.Observed(true),
					},
				}),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: all\n" +
				"        reviewers:\n" +
				"          - type: User\n            id: 7\n" +
				"        prevent_self_review: true\n        wait_timer: 5 # minutes\n        can_admins_bypass: false\n" +
				"        # variables: none\n",
		},
		{
			name: "a user without an observed login has no comment and a team has none",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{
					Name:                       "production",
					DeploymentBranchPolicyMode: allMode,
					Protection: observation.EnvironmentProtection{WaitTimer: observation.Observed(0), PreventSelfReview: observation.Observed(false), ReviewerSet: ruleOf(setting.RequiredReviewers{
						Reviewers: []setting.Reviewer{
							{Type: setting.ReviewerUser, ID: 7},
							{Type: setting.ReviewerTeam, ID: 42},
						},
						// チームの ID と同じ値の利用者がいても、チームには付けない
						Logins: map[setting.Reviewer]string{{Type: setting.ReviewerUser, ID: 42}: "someone"},
					})},
				}),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: all\n" +
				"        reviewers:\n" +
				"          - type: User\n            id: 7\n" +
				"          - type: Team\n            id: 42\n" +
				"        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: false\n" +
				"        # variables: none\n",
		},
		{
			name: "a protection rule without reviewers is shown as a comment and still shows its prevent_self_review",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{
					Name:                       "production",
					DeploymentBranchPolicyMode: allMode,
					Protection:                 observation.EnvironmentProtection{WaitTimer: observation.Observed(10), ReviewerSet: ruleOf(setting.RequiredReviewers{}), PreventSelfReview: observation.Observed(true)},
				}),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: all\n" +
				"        # reviewers: no reviewers (a protection rule without reviewers remains)\n" +
				"        prevent_self_review: true\n        wait_timer: 10 # minutes\n        can_admins_bypass: false\n" +
				"        # variables: none\n",
		},
		{
			name: "a name with a newline is escaped onto one line",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{Name: "a\nb", DeploymentBranchPolicyMode: allMode, Protection: unprotected}),
			},
			want: "    environments:\n" +
				"      - name: \"a\\nb\"\n        deployment_branch_policy:\n          mode: all\n        reviewers: []\n        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: true\n        # variables: none\n",
		},
		{
			name: "a pattern name with a newline is escaped onto one line",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{Name: "production", DeploymentBranchPolicyMode: selectedMode, Protection: unprotected}.WithDeploymentPatterns(
					patternsOf(setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "a\nb"}),
				)),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: selected\n          patterns:\n" +
				"            - type: branch\n              name: \"a\\nb\"\n        reviewers: []\n        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: true\n        # variables: none\n",
		},
		{
			name: "variables follow wait_timer of their environment and precede the next environment",
			environments: []observation.Environment{
				observation.Environment{Name: "production", DeploymentBranchPolicyMode: selectedMode, Protection: unprotected}.
					WithDeploymentPatterns(patternsOf(setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"})).
					WithVariables(observation.Variables{Existing: []observation.Variable{{Name: "REGION", Value: "eu"}}}),
				withoutVariables(observation.Environment{Name: "staging", DeploymentBranchPolicyMode: allMode, Protection: unprotected}),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: selected\n          patterns:\n" +
				"            - type: branch\n              name: \"main\"\n" +
				"        reviewers: []\n" +
				"        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: true\n" +
				"        variables:\n          - name: \"REGION\"\n            value: \"eu\"\n" +
				"      - name: \"staging\"\n        deployment_branch_policy:\n          mode: all\n        reviewers: []\n        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: true\n        # variables: none\n",
		},
		{
			name: "an unknown deployment branch policy value is a comment in place of the whole key and the other lines are shown",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{Name: "production", DeploymentBranchPolicyMode: selectedMode, Protection: unprotected}.WithDeploymentPatterns(
					observation.Unavailable[observation.DeploymentPatterns](observation.UnverifiableUnknownValue),
				)),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n" +
				"        # deployment_branch_policy: unavailable (GitHub returned a value that reco does not know)\n" +
				"        reviewers: []\n        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: true\n        # variables: none\n",
		},
		{
			name: "unknown reviewers are a comment and prevent_self_review and wait_timer are shown",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{
					Name:                       "production",
					DeploymentBranchPolicyMode: allMode,
					Protection: observation.EnvironmentProtection{
						WaitTimer: observation.Observed(15), PreventSelfReview: observation.Observed(true),
						ReviewerSet: observation.Unavailable[setting.ReviewerSet](observation.UnverifiableUnknownValue),
					},
				}),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: all\n" +
				"        # reviewers: unavailable (GitHub returned a value that reco does not know)\n" +
				"        prevent_self_review: true\n        wait_timer: 15 # minutes\n        can_admins_bypass: false\n        # variables: none\n",
		},
		{
			name: "a deployment branch policy not returned is a comment in place of the whole key and the other lines are shown",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{
					Name:                       "production",
					DeploymentBranchPolicyMode: observation.Unavailable[setting.DeploymentBranchPolicyMode](observation.UnverifiableNotReturned),
					Protection:                 unprotected,
				}),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n" +
				"        # deployment_branch_policy: unavailable (GitHub did not return the value)\n" +
				"        reviewers: []\n        prevent_self_review: false\n        wait_timer: 0 # minutes\n        can_admins_bypass: true\n        # variables: none\n",
		},
		{
			name: "prevent_self_review not returned is a comment and wait_timer and can_admins_bypass are shown",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{
					Name:                       "production",
					DeploymentBranchPolicyMode: allMode,
					Protection: observation.EnvironmentProtection{
						WaitTimer: observation.Observed(15), ReviewerSet: ruleOf(setting.RequiredReviewers{Reviewers: []setting.Reviewer{{Type: setting.ReviewerUser, ID: 7}}}),
						PreventSelfReview: observation.Unavailable[bool](observation.UnverifiableNotReturned), AdminBypass: true,
					},
				}),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: all\n" +
				"        reviewers:\n          - type: User\n            id: 7\n" +
				"        # prevent_self_review: unavailable (GitHub did not return the value)\n" +
				"        wait_timer: 15 # minutes\n        can_admins_bypass: true\n        # variables: none\n",
		},
		{
			name: "wait_timer not returned is a comment and prevent_self_review and can_admins_bypass are shown",
			environments: []observation.Environment{
				withoutVariables(observation.Environment{
					Name:                       "production",
					DeploymentBranchPolicyMode: allMode,
					Protection: observation.EnvironmentProtection{
						WaitTimer: observation.Unavailable[int](observation.UnverifiableNotReturned), ReviewerSet: unprotected.ReviewerSet,
						PreventSelfReview: observation.Observed(true), AdminBypass: true,
					},
				}),
			},
			want: "    environments:\n" +
				"      - name: \"production\"\n        deployment_branch_policy:\n          mode: all\n        reviewers: []\n" +
				"        prevent_self_review: true\n" +
				"        # wait_timer: unavailable (GitHub did not return the value)\n" +
				"        can_admins_bypass: true\n        # variables: none\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeEnvironments(&b, observationtest.ResultOf(observationtest.Environments(tc.environments...)))
			if b.String() != tc.want {
				t.Errorf("writeEnvironments() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}

	panics := []struct {
		name        string
		environment observation.Environment
	}{
		{
			name: "deployment branch policy unavailable for a reason other than an unknown value or not returned panics",
			environment: withoutVariables(observation.Environment{Name: "production", DeploymentBranchPolicyMode: selectedMode, Protection: unprotected}.WithDeploymentPatterns(
				observation.Unavailable[observation.DeploymentPatterns](observation.RepositoryVisibility(repository.VisibilityPrivate)),
			)),
		},
		{
			name: "reviewers unavailable for a reason other than an unknown value or not returned panics",
			environment: withoutVariables(observation.Environment{
				Name: "production", DeploymentBranchPolicyMode: allMode, Protection: observation.EnvironmentProtection{
					WaitTimer: observation.Observed(0), ReviewerSet: observation.Unavailable[setting.ReviewerSet](observation.RepositoryVisibility(repository.VisibilityPrivate)), PreventSelfReview: observation.Observed(false),
				},
			}),
		},
		{
			name: "prevent_self_review unavailable for a reason other than not returned panics",
			environment: withoutVariables(observation.Environment{
				Name: "production", DeploymentBranchPolicyMode: allMode, Protection: observation.EnvironmentProtection{
					WaitTimer: observation.Observed(0), ReviewerSet: unprotected.ReviewerSet, PreventSelfReview: observation.Unavailable[bool](observation.UnverifiableUnknownValue),
				},
			}),
		},
		{
			name: "wait_timer unavailable for a reason other than not returned panics",
			environment: withoutVariables(observation.Environment{
				Name: "production", DeploymentBranchPolicyMode: allMode, Protection: observation.EnvironmentProtection{
					WaitTimer: observation.Unavailable[int](observation.UnverifiableUnknownValue), ReviewerSet: unprotected.ReviewerSet, PreventSelfReview: observation.Observed(false),
				},
			}),
		},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("writeEnvironments() did not panic")
				}
			}()
			var b strings.Builder
			writeEnvironments(&b, observationtest.ResultOf(observationtest.Environments(tc.environment)))
		})
	}
}
