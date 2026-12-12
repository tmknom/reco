package configuration

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestDocumentEnvironments は、environments の並びが持つ規則 (空の拒否、同一とみなす名前の重複、宣言の並びの保持) を確かめる。
// 拒否のケースは、受理される入力 (base) の条件を 1 つだけ変えて作る。
//
//trace:checks FR-001
func TestDocumentEnvironments(t *testing.T) {
	const base = "- name: staging\n- name: production\n"
	declaration := func(name string) EnvironmentDeclaration {
		return EnvironmentDeclaration{Name: mustEnvironmentName(t, name), Desired: setting.Present()}
	}
	cases := []struct {
		name       string
		src        string
		want       []EnvironmentDeclaration
		wantPath   string
		wantReason string
	}{
		{name: "declarations are read in the declared order, not sorted by name", src: base, want: []EnvironmentDeclaration{declaration("staging"), declaration("production")}},
		{name: "names differing in more than letter case are both accepted", src: "- name: staging\n- name: staging2\n", want: []EnvironmentDeclaration{declaration("staging"), declaration("staging2")}},
		{name: "empty sequence is rejected", src: "[]\n", wantPath: "E", wantReason: "must not be empty"},
		{name: "same name as an earlier declaration is rejected at the later declaration", src: base + "- name: staging\n", wantPath: "E[2]", wantReason: `duplicate name "staging"; same as E[0] (compared ignoring letter case)`},
		{name: "name differing only in letter case is rejected as a duplicate naming the earlier index", src: base + "- name: PRODUCTION\n", wantPath: "E[2]", wantReason: `duplicate name "PRODUCTION"; same as E[1] (compared ignoring letter case)`},
		{name: "invalid item is rejected at the item", src: "- name: staging\n- deployment_branch_policy:\n    mode: all\n", wantPath: "E[1]", wantReason: `missing key "name"`},
		{name: "declaration of absence is read in the declared order beside an existing environment", src: "- name: staging\n- name: production\n  state: absent\n", want: []EnvironmentDeclaration{declaration("staging"), {Name: mustEnvironmentName(t, "production"), Desired: setting.Absent()}}},
		{name: "declaration of absence differing only in letter case from an earlier existence is rejected as a duplicate", src: "- name: staging\n- name: STAGING\n  state: absent\n", wantPath: "E[1]", wantReason: `duplicate name "STAGING"; same as E[0] (compared ignoring letter case)`},
		{name: "existence differing only in letter case from an earlier declaration of absence is rejected as a duplicate", src: "- name: staging\n  state: absent\n- name: STAGING\n", wantPath: "E[1]", wantReason: `duplicate name "STAGING"; same as E[0] (compared ignoring letter case)`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.environments(doc.root, "E")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("environments() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("environments() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("environments() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("environments() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("environments() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentEnvironment は、一つの Environment の宣言が持つ規則 (name の形式、キーの集合、デプロイ元制限の省略) を確かめる。
// 拒否のケースは、受理される入力 (base) の条件を 1 つだけ変えて作る。
//
//trace:checks FR-001
func TestDocumentEnvironment(t *testing.T) {
	const base = "name: staging\ndeployment_branch_policy:\n  mode: all\n"
	cases := []struct {
		name       string
		src        string
		want       EnvironmentDeclaration
		wantPath   string
		wantReason string
	}{
		{
			name: "name with deployment_branch_policy is read into both fields",
			src:  base,
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), DeploymentBranchPolicy: new(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll))},
		},
		{
			name: "name alone is read, leaving deployment_branch_policy omitted",
			src:  "name: staging\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present()},
		},
		{name: "missing name is rejected", src: "deployment_branch_policy:\n  mode: all\n", wantPath: "E", wantReason: `missing key "name"`},
		{name: "non-string name is rejected", src: strings.Replace(base, "staging", "42", 1), wantPath: "E.name", wantReason: "must be a string"},
		{name: "non-ASCII name is rejected at the name", src: strings.Replace(base, "staging", "café", 1), wantPath: "E.name", wantReason: `must consist of printable ASCII characters; got "café"`},
		{name: "unknown key is rejected", src: base + "labels: {}\n", wantPath: "E", wantReason: `unknown key "labels"; expected name, deployment_branch_policy, reviewers, prevent_self_review, wait_timer, can_admins_bypass, variables, state`},
		{
			name: "can_admins_bypass false is read as a non-nil false",
			src:  "name: staging\ncan_admins_bypass: false\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), AdminBypass: new(false)},
		},
		{name: "quoted can_admins_bypass is rejected", src: "name: staging\ncan_admins_bypass: \"false\"\n", wantPath: "E.can_admins_bypass", wantReason: "must be true or false; got the quoted string"},
		{
			name:       "invalid can_admins_bypass is reported before the reviewers combination",
			src:        "name: staging\nreviewers: []\nprevent_self_review: true\ncan_admins_bypass: 1\n",
			wantPath:   "E.can_admins_bypass",
			wantReason: "must be true or false",
		},
		{name: "can_admins_bypass with state absent is rejected before the later variables", src: "name: staging\nvariables:\n  - name: A\n    value: x\ncan_admins_bypass: false\nstate: absent\n", wantPath: "E.can_admins_bypass", wantReason: `can_admins_bypass is not allowed when state is "absent"`},
		{
			name: "prevent_self_review and wait_timer are read into pointers",
			src:  "name: staging\nprevent_self_review: true\nwait_timer: 30\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), PreventSelfReview: new(true), WaitTimer: new(30)},
		},
		{
			name: "prevent_self_review false is read as a non-nil false",
			src:  "name: staging\nprevent_self_review: false\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), PreventSelfReview: new(false)},
		},
		{
			name: "wait_timer 0 is accepted as the lower bound",
			src:  "name: staging\nwait_timer: 0\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), WaitTimer: new(0)},
		},
		{
			name: "wait_timer 43199 is accepted as the upper bound",
			src:  "name: staging\nwait_timer: 43199\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), WaitTimer: new(43199)},
		},
		{name: "wait_timer 43200 is rejected", src: "name: staging\nwait_timer: 43200\n", wantPath: "E.wait_timer", wantReason: "must be an integer from 0 to 43199; got 43200"},
		{name: "negative wait_timer is rejected", src: "name: staging\nwait_timer: -1\n", wantPath: "E.wait_timer", wantReason: `must be an integer; got "-1"`},
		{name: "float wait_timer is rejected", src: "name: staging\nwait_timer: 2.0\n", wantPath: "E.wait_timer", wantReason: `must be an integer; got "2.0"`},
		{name: "string wait_timer is rejected", src: "name: staging\nwait_timer: \"30\"\n", wantPath: "E.wait_timer", wantReason: `must be an integer; got "30"`},
		{name: "True prevent_self_review is rejected", src: "name: staging\nprevent_self_review: True\n", wantPath: "E.prevent_self_review", wantReason: "must be true or false"},
		{
			name:       "empty reviewers with prevent_self_review true is rejected at prevent_self_review",
			src:        "name: staging\nreviewers: []\nprevent_self_review: true\n",
			wantPath:   "E.prevent_self_review",
			wantReason: "must not be true when reviewers is []; GitHub keeps prevent_self_review only while the environment has reviewers",
		},
		{
			name: "empty reviewers with prevent_self_review false is accepted",
			src:  "name: staging\nreviewers: []\nprevent_self_review: false\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), ReviewerSet: new(setting.ReviewerSetOf(nil)), PreventSelfReview: new(false)},
		},
		{
			name: "omitted reviewers with prevent_self_review true is accepted",
			src:  "name: staging\nprevent_self_review: true\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), PreventSelfReview: new(true)},
		},
		{
			name: "one reviewer with prevent_self_review true is accepted",
			src:  "name: staging\nreviewers:\n  - type: User\n    id: 1\nprevent_self_review: true\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), ReviewerSet: new(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})), PreventSelfReview: new(true)},
		},
		{
			name:       "invalid wait_timer is reported before the reviewers combination",
			src:        "name: staging\nreviewers: []\nprevent_self_review: true\nwait_timer: -1\n",
			wantPath:   "E.wait_timer",
			wantReason: `must be an integer; got "-1"`,
		},
		{
			name: "reviewers is read into a non-nil set in the declared order",
			src:  "name: staging\nreviewers:\n  - type: User\n    id: 2\n  - type: User\n    id: 1\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), ReviewerSet: new(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 2}, {Type: setting.ReviewerUser, ID: 1}}))},
		},
		{
			name: "empty reviewers is read as a non-nil empty set",
			src:  "name: staging\nreviewers: []\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), ReviewerSet: new(setting.ReviewerSetOf(nil))},
		},
		{name: "invalid reviewers is rejected at reviewers", src: "name: staging\nreviewers:\n  - type: User\n    id: 0\n", wantPath: "E.reviewers[0].id", wantReason: "must be a positive integer; got 0"},
		{
			name: "variables are read in the declared order into Variables",
			src:  "name: staging\nvariables:\n  - name: GO_VERSION\n    value: \"1.27\"\n  - name: GO_ARCH\n    value: amd64\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), Variables: []VariableDeclaration{
				{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.27")},
				{Name: mustVariableName(t, "GO_ARCH"), Desired: setting.VariableValue("amd64")},
			}},
		},
		{name: "duplicate variable name is rejected at the later variable", src: "name: staging\nvariables:\n  - name: A\n    value: x\n  - name: A\n    value: y\n", wantPath: "E.variables[1]", wantReason: `duplicate name "A"`},
		{name: "variables without name is rejected for the missing name", src: "variables:\n  - name: A\n    value: x\n", wantPath: "E", wantReason: `missing key "name"`},
		{name: "invalid deployment_branch_policy is rejected at deployment_branch_policy", src: strings.Replace(base, "mode: all", "mode: custom", 1), wantPath: "E.deployment_branch_policy.mode", wantReason: "must be all, protected_branches, or selected"},
		{name: "name with state absent is read as the declaration of absence", src: "name: staging\nstate: absent\n", want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Absent()}},
		{name: "name without state is not the declaration of absence", src: "name: staging\n", want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present()}},
		{name: "deployment_branch_policy with state absent is rejected at the key", src: base + "state: absent\n", wantPath: "E.deployment_branch_policy", wantReason: `deployment_branch_policy is not allowed when state is "absent"`},
		{name: "reviewers with state absent is rejected at the key", src: "name: staging\nreviewers: []\nstate: absent\n", wantPath: "E.reviewers", wantReason: `reviewers is not allowed when state is "absent"`},
		{name: "prevent_self_review with state absent is rejected at the key", src: "name: staging\nprevent_self_review: false\nstate: absent\n", wantPath: "E.prevent_self_review", wantReason: `prevent_self_review is not allowed when state is "absent"`},
		{name: "wait_timer with state absent is rejected at the key", src: "name: staging\nwait_timer: 0\nstate: absent\n", wantPath: "E.wait_timer", wantReason: `wait_timer is not allowed when state is "absent"`},
		{name: "variables with state absent is rejected at the key", src: "name: staging\nvariables:\n  - name: A\n    value: x\nstate: absent\n", wantPath: "E.variables", wantReason: `variables is not allowed when state is "absent"`},
		{name: "two keys with state absent show the earlier key in the fixed order, not the declared order", src: "name: staging\nwait_timer: 0\nreviewers: []\nstate: absent\n", wantPath: "E.reviewers", wantReason: `reviewers is not allowed when state is "absent"`},
		{name: "variables of absent variables only with state absent is rejected at variables", src: "name: staging\nvariables:\n  - name: A\n    state: absent\nstate: absent\n", wantPath: "E.variables", wantReason: `variables is not allowed when state is "absent"`},
		{name: "invalid state with wait_timer is rejected at the state before the combination", src: "name: staging\nwait_timer: 0\nstate: present\n", wantPath: "E.state", wantReason: `must be absent; got "present"`},
		{name: "state absent with invalid wait_timer is rejected as the combination before the content", src: "name: staging\nwait_timer: -1\nstate: absent\n", wantPath: "E.wait_timer", wantReason: `wait_timer is not allowed when state is "absent"`},
		{name: "invalid name with state absent is rejected at the name", src: "name: café\nstate: absent\n", wantPath: "E.name", wantReason: `must consist of printable ASCII characters; got "café"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.environment(doc.root, "E")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("environment() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("environment() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("environment() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("environment() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("environment() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentDeploymentBranchPolicy は、デプロイ元制限の宣言の方式と patterns の組み合わせを確かめる。
//
//trace:checks FR-001
func TestDocumentDeploymentBranchPolicy(t *testing.T) {
	const base = "mode: selected\npatterns:\n  - type: branch\n    name: main\n"
	main := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
	cases := []struct {
		name       string
		src        string
		want       setting.DeploymentBranchPolicy
		wantReason string
	}{
		{name: "all is read without patterns", src: "mode: all\n", want: setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll)},
		{name: "protected_branches is read without patterns", src: "mode: protected_branches\n", want: setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches)},
		{name: "selected with patterns is read into mode and patterns", src: base, want: setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{main})},
		{name: "selected with empty patterns is read as an empty set", src: "mode: selected\npatterns: []\n", want: setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{})},
		{name: "selected without patterns is rejected at the policy", src: "mode: selected\n", wantReason: `P (line 1, column 1): mode "selected" requires patterns`},
		{name: "selected with null patterns is rejected", src: "mode: selected\npatterns:\n", wantReason: "P.patterns (line 2, column 10): must not be null or empty"},
		{name: "all with patterns is rejected at patterns", src: "mode: all\npatterns:\n  - type: branch\n    name: main\n", wantReason: `P.patterns (line 3, column 3): patterns is allowed only when mode is "selected"; got mode "all"`},
		{name: "protected_branches with empty patterns is rejected at patterns", src: "mode: protected_branches\npatterns: []\n", wantReason: `P.patterns (line 2, column 11): patterns is allowed only when mode is "selected"; got mode "protected_branches"`},
		{name: "all with invalid patterns is rejected by the combination", src: "mode: all\npatterns:\n  - main\n", wantReason: `patterns is allowed only when mode is "selected"`},
		{name: "unknown mode with patterns is rejected at the mode", src: "mode: custom\npatterns: []\n", wantReason: `P.mode (line 1, column 7): must be all, protected_branches, or selected; got "custom"`},
		{name: "non-string mode is rejected", src: "mode: 1\n", wantReason: "P.mode (line 1, column 7): must be a string"},
		{name: "only patterns is rejected for the missing mode", src: "patterns: []\n", wantReason: `missing key "mode"`},
		{name: "unknown key is rejected", src: base + "id: 1\n", wantReason: `unknown key "id"; expected mode, patterns`},
		{name: "empty mapping is rejected", src: "{}\n", wantReason: "must not be empty"},
		{name: "invalid pattern is reported at its path", src: "mode: selected\npatterns:\n  - type: Branch\n    name: main\n", wantReason: "P.patterns[0].type (line 3, column 11): must be branch or tag"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.deploymentBranchPolicy(doc.root, "P")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("deploymentBranchPolicy() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("deploymentBranchPolicy() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("deploymentBranchPolicy() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentDeploymentPatterns は、個別パターンの一覧の並び、空集合、重複の判定を確かめる。
//
//trace:checks FR-001
func TestDocumentDeploymentPatterns(t *testing.T) {
	branch := func(name string) setting.DeploymentPattern {
		return setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: name}
	}
	tag := func(name string) setting.DeploymentPattern {
		return setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: name}
	}
	cases := []struct {
		name       string
		src        string
		want       []setting.DeploymentPattern
		wantReason string
	}{
		{name: "two patterns are read in declaration order", src: "- {type: branch, name: release/*}\n- {type: tag, name: main}\n", want: []setting.DeploymentPattern{branch("release/*"), tag("main")}},
		{name: "empty sequence is read as no patterns", src: "[]\n", want: []setting.DeploymentPattern{}},
		{name: "non-sequence is rejected", src: "type: branch\n", wantReason: "S (line 1, column 1): must be a sequence"},
		{name: "duplicate pair is rejected at the later element", src: "- {type: branch, name: main}\n- {type: branch, name: main}\n", wantReason: `S[1] (line 2, column 3): duplicate pattern branch "main"; same as S[0]`},
		{name: "same name with different type is accepted", src: "- {type: branch, name: main}\n- {type: tag, name: main}\n", want: []setting.DeploymentPattern{branch("main"), tag("main")}},
		{name: "names differing only in letter case are accepted", src: "- {type: branch, name: main}\n- {type: branch, name: MAIN}\n", want: []setting.DeploymentPattern{branch("main"), branch("MAIN")}},
		{name: "escaped spelling of the same name is a duplicate", src: "- {type: branch, name: main}\n- {type: branch, name: \"\\x6dain\"}\n", wantReason: `S[1] (line 2, column 3): duplicate pattern branch "main"; same as S[0]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.deploymentPatterns(doc.root, "S")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("deploymentPatterns() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("deploymentPatterns() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("deploymentPatterns() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentDeploymentPattern は、個別パターン 1 件の type と name の規則を確かめる。
// 拒否のケースは、受理される入力 (base) の条件を 1 つだけ変えて作る。
//
//trace:checks FR-001
func TestDocumentDeploymentPattern(t *testing.T) {
	const base = "type: branch\nname: main\n"
	cases := []struct {
		name       string
		src        string
		want       setting.DeploymentPattern
		wantReason string
	}{
		{name: "branch is read", src: base, want: setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}},
		{name: "tag is read", src: "type: tag\nname: main\n", want: setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: "main"}},
		{name: "missing type is rejected without defaulting to branch", src: "name: main\n", wantReason: `missing key "type"`},
		{name: "missing name is rejected", src: "type: branch\n", wantReason: `missing key "name"`},
		{name: "type with different letter case is rejected", src: "type: Branch\nname: main\n", wantReason: `P.type (line 1, column 7): must be branch or tag; got "Branch"`},
		{name: "non-string type is rejected", src: "type: 1\nname: main\n", wantReason: "P.type (line 1, column 7): must be a string"},
		{name: "empty name is rejected", src: "type: branch\nname: \"\"\n", wantReason: `P.name (line 2, column 7): must not be empty or have leading or trailing whitespace; got ""`},
		{name: "name with leading space is rejected", src: "type: branch\nname: \" main\"\n", wantReason: `must not be empty or have leading or trailing whitespace; got " main"`},
		{name: "name with trailing space is rejected", src: "type: branch\nname: \"main \"\n", wantReason: `must not be empty or have leading or trailing whitespace; got "main "`},
		{name: "name surrounded by no-break spaces is rejected", src: "type: branch\nname: \"\\u00a0main\\u00a0\"\n", wantReason: "must not be empty or have leading or trailing whitespace"},
		{name: "name with inner space is rejected", src: "type: branch\nname: \"rel ease\"\n", wantReason: `P.name (line 2, column 7): must not contain ASCII spaces or C0 control characters; got "rel ease"`},
		{name: "name with inner control character is rejected", src: "type: branch\nname: \"rel\\x1fease\"\n", wantReason: "must not contain ASCII spaces or C0 control characters"},
		{name: "name with inner no-break space is read as written", src: "type: branch\nname: \"rel\\u00a0ease\"\n", want: setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "rel\u00a0ease"}},
		{name: "name with exclamation mark and DEL is read as written", src: "type: branch\nname: \"rel!\\x7fease\"\n", want: setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "rel!\x7fease"}},
		{name: "non-string name is rejected", src: "type: branch\nname: 1.0\n", wantReason: "P.name (line 2, column 7): must be a string"},
		{name: "unknown key is rejected", src: base + "id: 1\n", wantReason: `unknown key "id"; expected type, name`},
		{name: "non-mapping element is rejected", src: "main\n", wantReason: "P (line 1, column 1): must be a mapping"},
		{name: "name is read as written", src: "type: branch\nname: Release/v*.*\n", want: setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "Release/v*.*"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.deploymentPattern(doc.root, "P")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("deploymentPattern() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("deploymentPattern() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("deploymentPattern() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentReviewerSet は、担当者の集合の宣言の件数、並び、重複、誤りを示す順を確かめる。
//
//trace:checks FR-001
func TestDocumentReviewerSet(t *testing.T) {
	user := func(id int64) setting.Reviewer { return setting.Reviewer{Type: setting.ReviewerUser, ID: id} }
	const sixUsers = "- {type: User, id: 1}\n- {type: User, id: 2}\n- {type: User, id: 3}\n- {type: User, id: 4}\n- {type: User, id: 5}\n- {type: User, id: 6}\n"
	cases := []struct {
		name       string
		src        string
		want       []setting.Reviewer
		wantReason string
	}{
		{name: "empty sequence is read as an empty set", src: "[]\n", want: []setting.Reviewer{}},
		{name: "six reviewers are accepted", src: sixUsers, want: []setting.Reviewer{user(1), user(2), user(3), user(4), user(5), user(6)}},
		{name: "reviewers are read in declaration order", src: "- {type: User, id: 9}\n- {type: User, id: 3}\n", want: []setting.Reviewer{user(9), user(3)}},
		{name: "seven reviewers are rejected at the sequence", src: sixUsers + "- {type: User, id: 7}\n", wantReason: "S (line 1, column 1): must have at most 6 reviewers; got 7"},
		{name: "seven reviewers with an invalid first element report the count first", src: "- {type: Team, id: 0}\n" + sixUsers, wantReason: "S (line 1, column 1): must have at most 6 reviewers; got 7"},
		{name: "duplicate pair is rejected at the later element", src: "- {type: User, id: 1}\n- {type: User, id: 2}\n- {type: User, id: 1}\n", wantReason: "S[2] (line 3, column 3): duplicate reviewer User 1; same as S[0]"},
		{name: "invalid element after a valid one is reported at its path", src: "- {type: User, id: 1}\n- {type: User, id: 0}\n", wantReason: "S[1].id (line 2, column 20): must be a positive integer; got 0"},
		{name: "mapping is rejected as a non-sequence", src: "type: User\nid: 1\n", wantReason: "S (line 1, column 1): must be a sequence"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.reviewerSet(doc.root, "S")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("reviewerSet() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("reviewerSet() error = %v", err)
			}
			if !slices.Equal(got.Reviewers(), tc.want) {
				t.Errorf("reviewerSet().Reviewers() = %v, want %v", got.Reviewers(), tc.want)
			}
			// 宣言の空の並びは担当者のいない保護ルールではなく、空集合である
			if got.IsRuleWithoutReviewers() {
				t.Error("reviewerSet().IsRuleWithoutReviewers() = true, want false")
			}
			// 宣言は login を持たない。login は観測した担当者にだけ添える
			for _, reviewer := range got.Reviewers() {
				if login, ok := got.Login(reviewer); ok {
					t.Errorf("reviewerSet().Login(%v) = %q, want no login", reviewer, login)
				}
			}
		})
	}
}

// TestDocumentReviewer は、担当者 1 件の type と id の規則を確かめる。
//
//trace:checks FR-001
func TestDocumentReviewer(t *testing.T) {
	const base = "type: User\nid: 1234567\n"
	cases := []struct {
		name       string
		src        string
		want       setting.Reviewer
		wantReason string
	}{
		{name: "User with a positive id is read", src: base, want: setting.Reviewer{Type: setting.ReviewerUser, ID: 1234567}},
		{name: "Team is rejected with the reason", src: "type: Team\nid: 42\n", wantReason: `P.type (line 1, column 7): must be User; got "Team"; team reviewers are for organization-owned repositories, which reco does not support`},
		{name: "type with different letter case is rejected", src: "type: user\nid: 1\n", wantReason: `P.type (line 1, column 7): must be User; got "user"`},
		{name: "missing type is rejected without defaulting to User", src: "id: 1\n", wantReason: `missing key "type"`},
		{name: "missing id is rejected", src: "type: User\n", wantReason: `missing key "id"`},
		{name: "zero id is rejected", src: "type: User\nid: 0\n", wantReason: "P.id (line 2, column 5): must be a positive integer; got 0"},
		{name: "quoted id is rejected", src: "type: User\nid: \"1\"\n", wantReason: `P.id (line 2, column 5): must be an integer; got "1"`},
		{name: "unknown key login is rejected", src: base + "login: octocat\n", wantReason: `unknown key "login"; expected type, id`},
		{name: "non-mapping element is rejected", src: "User\n", wantReason: "P (line 1, column 1): must be a mapping"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.reviewer(doc.root, "P")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("reviewer() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("reviewer() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("reviewer() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-001
func TestDeclarableReviewerType(t *testing.T) {
	cases := []struct {
		reviewerType setting.ReviewerType
		want         bool
	}{
		{reviewerType: setting.ReviewerUser, want: true},
		{reviewerType: setting.ReviewerTeam, want: false},
	}
	for _, tc := range cases {
		t.Run(string(tc.reviewerType), func(t *testing.T) {
			if got := declarableReviewerType(tc.reviewerType); got != tc.want {
				t.Errorf("declarableReviewerType(%q) = %t, want %t", tc.reviewerType, got, tc.want)
			}
		})
	}
}

func TestDeclarableReviewerType_UndefinedTypePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("declarableReviewerType() did not panic for an undefined reviewer type")
		}
	}()
	_ = declarableReviewerType(setting.ReviewerType("Bot"))
}
