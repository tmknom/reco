package apply

import (
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tmknom/reco/internal/githubtest"
)

const (
	// getCodeScanningDefaultSetup は、CodeQL Default setup の取得の要求。
	getCodeScanningDefaultSetup = "GET /repos/owner/repo/code-scanning/default-setup"
	// patchCodeScanningDefaultSetup は、CodeQL Default setup の更新の要求。
	patchCodeScanningDefaultSetup = "PATCH /repos/owner/repo/code-scanning/default-setup"
	// configuredLine と notConfiguredLine は、Default setup の状態を宣言する設定ファイルの行。
	configuredLine    = "      code_scanning_default_setup:\n        state: configured\n"
	notConfiguredLine = "      code_scanning_default_setup:\n        state: not-configured\n"
)

var (
	// defaultSetupReads は、Default setup の領域を読む公開リポジトリの観測の要求の並び。
	defaultSetupReads = []string{getRepository, getCodeScanningDefaultSetup}
	// notConfiguredSetup は、言語つきの応答を返す未構成の Default setup。未構成のときの言語は保存された値ではない。
	notConfiguredSetup = githubtest.CodeScanningDefaultSetupBody{State: "not-configured", Languages: []string{"go"}}
	// configuringSetup は、構成の検証の実行の完了前で、言語をまだ返さない構成済みの Default setup。
	configuringSetup = githubtest.CodeScanningDefaultSetupBody{State: "configured", Languages: []string{}}
	// extendedSetup は、構成済みで Query suite が extended の Default setup。
	extendedSetup = githubtest.CodeScanningDefaultSetupBody{State: "configured", Languages: []string{"go", "actions"}, QuerySuite: "extended"}
	// defaultSuiteSetup は、extendedSetup と Query suite だけが違い、default の Default setup。
	defaultSuiteSetup = githubtest.CodeScanningDefaultSetupBody{State: "configured", Languages: []string{"go", "actions"}, QuerySuite: "default"}
)

// TestRun_CodeScanningDefaultSetupState は、Default setup の状態の更新要求を送り、
// 更新操作の成功のあと、更新後の観測で状態が一致してから完了にすることを確かめる (Security の設計の更新方式)。
//
//trace:checks FR-011 FR-012
func TestRun_CodeScanningDefaultSetupState(t *testing.T) {
	t.Run("configuring sends state and is completed once the state is configured after 202", func(t *testing.T) {
		accepted := response{status: http.StatusAccepted, body: `{"run_id":42,"run_url":"https://api.github.com/repos/owner/repo/actions/runs/42"}`}
		out, shown, server, err := runApproved(t, securityConfigPrefix+configuredLine, &delayRecorder{},
			codeScanningDefaultSetupObservation(notConfiguredSetup),
			codeScanningDefaultSetupObservation(notConfiguredSetup), []response{accepted},
			codeScanningDefaultSetupObservation(configuringSetup))
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if want := "  security.code_scanning_default_setup.state: not-configured -> configured\n"; !strings.Contains(shown, want) {
			t.Errorf("Out at approval = %q, want it to contain %q", shown, want)
		}
		if strings.Contains(shown, "Side effect:") {
			t.Errorf("Out at approval = %q, want no side effect for configuring", shown)
		}
		want := slices.Concat(defaultSetupReads, defaultSetupReads, []string{patchCodeScanningDefaultSetup}, defaultSetupReads)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		// 構成すると言語が既定値に変わるが、更新直前は未構成を理由とする観測不能のため比べず、予期しない変化にしない
		if !strings.Contains(out.String(), "owner/repo: completed") || strings.Contains(out.String(), "Other settings:") {
			t.Errorf("Out = %q, want the repository completed without other settings", out.String())
		}
	})

	t.Run("not configuring shows the discarded settings before approval and is completed after 200", func(t *testing.T) {
		out, shown, server, err := runApproved(t, securityConfigPrefix+notConfiguredLine, &delayRecorder{},
			codeScanningDefaultSetupObservation(extendedSetup),
			codeScanningDefaultSetupObservation(extendedSetup), []response{{status: http.StatusOK, body: "{}"}},
			codeScanningDefaultSetupObservation(notConfiguredSetup))
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		for _, line := range []string{
			"    Side effect: GitHub discards the current languages of the default setup ([\"go\", \"actions\"])\n",
			"    Side effect: GitHub discards the current query_suite of the default setup (extended)\n",
			"    Side effect: GitHub discards the current threat_model of the default setup (remote)\n",
		} {
			if !strings.Contains(shown, line) {
				t.Errorf("Out at approval = %q, want it to contain %q", shown, line)
			}
		}
		want := slices.Concat(defaultSetupReads, defaultSetupReads, []string{patchCodeScanningDefaultSetup}, defaultSetupReads)
		if !slices.Equal(server.RequestLines(), want) || !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("requests = %v, Out = %q, want %v and the repository completed", server.RequestLines(), out.String(), want)
		}
	})

	t.Run("202 with the state never changing is failed after the last re-observation", func(t *testing.T) {
		delays := &delayRecorder{}
		observations := [][]response{
			codeScanningDefaultSetupObservation(notConfiguredSetup),
			codeScanningDefaultSetupObservation(notConfiguredSetup), {{status: http.StatusAccepted, body: `{"run_id":0,"run_url":""}`}},
		}
		for range 6 {
			observations = append(observations, codeScanningDefaultSetupObservation(notConfiguredSetup))
		}
		out, _, _, err := runApproved(t, securityConfigPrefix+configuredLine, delays, observations...)
		if err == nil {
			t.Fatal("Run() error = nil, want the failed change")
		}
		for _, want := range []string{"owner/repo: failed", "Update request: succeeded", "Desired state: does not match"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("Out = %q, want it to contain %q", out.String(), want)
			}
		}
	})

	t.Run("409 is failed without resending or observing after the update", func(t *testing.T) {
		conflict := response{status: http.StatusConflict, body: `{"message":"Configuration update already in progress."}`}
		out, _, server, err := runApproved(t, securityConfigPrefix+configuredLine, &delayRecorder{},
			codeScanningDefaultSetupObservation(notConfiguredSetup),
			codeScanningDefaultSetupObservation(notConfiguredSetup), []response{conflict})
		if err == nil {
			t.Fatal("Run() error = nil, want the rejected update")
		}
		if want := slices.Concat(defaultSetupReads, defaultSetupReads, []string{patchCodeScanningDefaultSetup}); !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if !strings.Contains(out.String(), "owner/repo: failed") || !strings.Contains(out.String(), "Update request: rejected") {
			t.Errorf("Out = %q, want the failed change with the rejected update", out.String())
		}
	})
}

// TestRun_CodeScanningDefaultSetupStatePrecondition は、承認のあとに状態か、未構成にする変更で副作用として示した設定が変わっていたら、
// 更新要求を送らないことを確かめる (Security の設計の適用可能性と副作用)。
//
//trace:checks INV-004
func TestRun_CodeScanningDefaultSetupStatePrecondition(t *testing.T) {
	cases := []struct {
		name          string
		line          string
		planned       githubtest.CodeScanningDefaultSetupBody
		beforeUpdate  githubtest.CodeScanningDefaultSetupBody
		wantCondition string
	}{
		{
			name: "state configured after approval stops the update", line: configuredLine,
			planned: notConfiguredSetup, beforeUpdate: configuringSetup,
			wantCondition: "Precondition: security.code_scanning_default_setup.state changed since approval",
		},
		{
			name: "languages returned after approval stop not configuring the setup planned while configuring", line: notConfiguredLine,
			planned: configuringSetup, beforeUpdate: githubtest.CodeScanningDefaultSetupBody{State: "configured", Languages: []string{"go"}},
			wantCondition: "Precondition: security.code_scanning_default_setup.languages changed since approval",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, _, server, err := runApproved(t, securityConfigPrefix+tc.line, &delayRecorder{},
				codeScanningDefaultSetupObservation(tc.planned),
				codeScanningDefaultSetupObservation(tc.beforeUpdate))
			if err == nil {
				t.Fatal("Run() error = nil, want the precondition failure")
			}
			if want := slices.Concat(defaultSetupReads, defaultSetupReads); !slices.Equal(server.RequestLines(), want) {
				t.Errorf("requests = %v, want %v without the PATCH", server.RequestLines(), want)
			}
			if !strings.Contains(out.String(), tc.wantCondition) {
				t.Errorf("Out = %q, want it to contain %q", out.String(), tc.wantCondition)
			}
		})
	}
}

// TestRun_CodeScanningDefaultSetupSettingsUnderState は、解析する言語、Query suite、Threat model の変更予定を状態の変更予定と一つの更新要求にまとめ、
// 構成の検証の実行が終わるまで反映されない更新のために、更新後の観測し直しを延ばした上限まで続けることを確かめる (Security の設計の更新方式、変更の実行の設計)。
//
//trace:checks FR-011 FR-012 INV-001
func TestRun_CodeScanningDefaultSetupSettingsUnderState(t *testing.T) {
	extendedDelays := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second, 64 * time.Second, 128 * time.Second}
	accepted := response{status: http.StatusAccepted, body: `{"run_id":42,"run_url":"https://api.github.com/repos/owner/repo/actions/runs/42"}`}

	t.Run("configuring with languages and a query suite sends one request with only the declared fields", func(t *testing.T) {
		line := configuredLine + "        languages: [go]\n        query_suite: extended\n"
		configured := githubtest.CodeScanningDefaultSetupBody{State: "configured", Languages: []string{"go"}, QuerySuite: "extended"}
		out, _, server, err := runApproved(t, securityConfigPrefix+line, &delayRecorder{},
			codeScanningDefaultSetupObservation(notConfiguredSetup),
			codeScanningDefaultSetupObservation(notConfiguredSetup), []response{accepted},
			codeScanningDefaultSetupObservation(configured))
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if want := slices.Concat(defaultSetupReads, defaultSetupReads, []string{patchCodeScanningDefaultSetup}, defaultSetupReads); !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if want := []map[string]any{{"state": "configured", "languages": []any{"go"}, "query_suite": "extended"}}; !reflect.DeepEqual(patchBodies(server), want) {
			t.Errorf("request bodies = %v, want %v", patchBodies(server), want)
		}
		if !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("Out = %q, want the repository completed", out.String())
		}
	})

	t.Run("a query suite reflected after 31 seconds is completed within the extended re-observation", func(t *testing.T) {
		delays := &delayRecorder{}
		observations := [][]response{
			codeScanningDefaultSetupObservation(defaultSuiteSetup),
			codeScanningDefaultSetupObservation(defaultSuiteSetup), {accepted},
		}
		// 更新直後と 1、2、4、8、16、32 秒の待機のあとの観測は変更前の値を返し、64 秒の待機のあとで反映される
		for range 7 {
			observations = append(observations, codeScanningDefaultSetupObservation(defaultSuiteSetup))
		}
		observations = append(observations, codeScanningDefaultSetupObservation(extendedSetup))
		out, _, server, err := runApproved(t, securityConfigPrefix+"      code_scanning_default_setup:\n        query_suite: extended\n", delays, observations...)
		if err != nil {
			t.Fatalf("Run() error = %v\nOut = %s", err, out.String())
		}
		if want := []map[string]any{{"query_suite": "extended"}}; !reflect.DeepEqual(patchBodies(server), want) {
			t.Errorf("request bodies = %v, want %v", patchBodies(server), want)
		}
		if want := extendedDelays[:7]; !slices.Equal(delays.delays, want) {
			t.Errorf("delays = %v, want %v", delays.delays, want)
		}
		if !strings.Contains(out.String(), "owner/repo: completed") || strings.Contains(out.String(), "Other settings:") {
			t.Errorf("Out = %q, want the repository completed without other settings", out.String())
		}
	})

	t.Run("a query suite never reflected is failed after the extended re-observation with a possible cause", func(t *testing.T) {
		delays := &delayRecorder{}
		observations := [][]response{
			codeScanningDefaultSetupObservation(defaultSuiteSetup),
			codeScanningDefaultSetupObservation(defaultSuiteSetup), {accepted},
		}
		for range 9 {
			observations = append(observations, codeScanningDefaultSetupObservation(defaultSuiteSetup))
		}
		out, _, _, err := runApproved(t, securityConfigPrefix+"      code_scanning_default_setup:\n        query_suite: extended\n", delays, observations...)
		if err == nil {
			t.Fatal("Run() error = nil, want the failed change")
		}
		for _, want := range []string{"owner/repo: failed", "Desired state: does not match", "Possible cause: GitHub may not have finished the code scanning default setup run"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("Out = %q, want it to contain %q", out.String(), want)
			}
		}
		if !slices.Equal(delays.delays, extendedDelays) {
			t.Errorf("delays = %v, want %v", delays.delays, extendedDelays)
		}
	})

	t.Run("an undeclared setting changed by the update of another setting is an unexpected change", func(t *testing.T) {
		changedModel := extendedSetup
		changedModel.ThreatModel = "remote_and_local"
		out, _, _, err := runApproved(t, securityConfigPrefix+"      code_scanning_default_setup:\n        query_suite: extended\n", &delayRecorder{},
			codeScanningDefaultSetupObservation(defaultSuiteSetup),
			codeScanningDefaultSetupObservation(defaultSuiteSetup), []response{accepted},
			codeScanningDefaultSetupObservation(changedModel))
		if err == nil {
			t.Fatal("Run() error = nil, want the failed change")
		}
		if want := "Other settings: security.code_scanning_default_setup.threat_model changed remote -> remote_and_local"; !strings.Contains(out.String(), want) {
			t.Errorf("Out = %q, want it to contain %q", out.String(), want)
		}
	})

	t.Run("not configured after the update of a setting is a confirmation failure", func(t *testing.T) {
		observations := [][]response{
			codeScanningDefaultSetupObservation(defaultSuiteSetup),
			codeScanningDefaultSetupObservation(defaultSuiteSetup), {accepted},
		}
		for range 9 {
			observations = append(observations, codeScanningDefaultSetupObservation(notConfiguredSetup))
		}
		out, _, _, err := runApproved(t, securityConfigPrefix+"      code_scanning_default_setup:\n        query_suite: extended\n", &delayRecorder{}, observations...)
		if err == nil {
			t.Fatal("Run() error = nil, want the failed change")
		}
		for _, want := range []string{
			"owner/repo: failed",
			"Desired state: not in effect (default setup not configured)",
			"Other settings: security.code_scanning_default_setup.state changed configured -> not-configured",
		} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("Out = %q, want it to contain %q", out.String(), want)
			}
		}
	})

}

// TestRun_CodeScanningDefaultSetupSettingsUnderStatePrecondition は、承認のあとに宣言した3設定の値が変わったか、Default setup が未構成になっていたら、
// 更新要求を送らないことを確かめる (Security の設計の適用可能性と副作用)。
//
//trace:checks INV-004
func TestRun_CodeScanningDefaultSetupSettingsUnderStatePrecondition(t *testing.T) {
	cases := []struct {
		name          string
		beforeUpdate  githubtest.CodeScanningDefaultSetupBody
		wantCondition string
	}{
		{name: "languages changed after approval stop the update", beforeUpdate: githubtest.CodeScanningDefaultSetupBody{State: "configured", Languages: []string{"go"}}, wantCondition: "Precondition: security.code_scanning_default_setup.languages changed since approval"},
		{name: "default setup not configured after approval stops the update", beforeUpdate: notConfiguredSetup, wantCondition: "Precondition: security.code_scanning_default_setup.languages changed since approval"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, _, server, err := runApproved(t, securityConfigPrefix+"      code_scanning_default_setup:\n        languages: [actions]\n", &delayRecorder{},
				codeScanningDefaultSetupObservation(defaultSuiteSetup),
				codeScanningDefaultSetupObservation(tc.beforeUpdate))
			if err == nil {
				t.Fatal("Run() error = nil, want the precondition failure")
			}
			if want := slices.Concat(defaultSetupReads, defaultSetupReads); !slices.Equal(server.RequestLines(), want) {
				t.Errorf("requests = %v, want %v without the PATCH", server.RequestLines(), want)
			}
			if !strings.Contains(out.String(), tc.wantCondition) {
				t.Errorf("Out = %q, want it to contain %q", out.String(), tc.wantCondition)
			}
		})
	}
}

// patchBodies は、server が受け取った PATCH の本文を、届いた順に返す。
func patchBodies(server *githubtest.Server) []map[string]any {
	var bodies []map[string]any
	for _, r := range server.Requests() {
		if r.Method == http.MethodPatch {
			bodies = append(bodies, r.Body)
		}
	}
	return bodies
}

// codeScanningDefaultSetupObservation は、Default setup の領域を読む公開リポジトリの観測に、body を返す応答の並び。
func codeScanningDefaultSetupObservation(body githubtest.CodeScanningDefaultSetupBody) []response {
	return []response{okRepository(1, false, false), {status: http.StatusOK, body: body.JSON()}}
}

// TestRun_DisablingActionsWithDefaultSetup は、Actions を無効にする変更が、副作用として示した構成済みの Default setup と、
// 副作用を示さなかった未構成の Default setup を、更新直前の観測で確かめることを確かめる (Actions の設計の適用可能性と副作用)。
//
//trace:checks INV-004
func TestRun_DisablingActionsWithDefaultSetup(t *testing.T) {
	const disablingSource = "repositories:\n  - name: owner/repo\n    actions:\n      permissions:\n        enabled: false\n"
	reads := []string{getRepository, "GET /repos/owner/repo/actions/permissions", getCodeScanningDefaultSetup}
	observation := func(state string) []response {
		return []response{okRepository(1, false, false), okAllowedActions("all", false), okDefaultSetup(state)}
	}
	cases := []struct {
		name          string
		planned       string
		beforeUpdate  string
		wantShown     string
		wantCondition string
	}{
		{
			name: "default setup not configured after approval stops disabling actions shown with the side effect", planned: "configured", beforeUpdate: "not-configured",
			wantShown:     "    Side effect: GitHub treats the default setup as not configured until GitHub Actions is enabled again, keeping its configuration (currently configured)\n",
			wantCondition: "Precondition: security.code_scanning_default_setup.state changed since approval",
		},
		{
			name: "default setup configured after approval stops disabling actions planned without a side effect", planned: "not-configured", beforeUpdate: "configured",
			wantShown:     "  actions.permissions.enabled: true -> false\n",
			wantCondition: "Precondition: security.code_scanning_default_setup.state changed since approval",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, shown, server, err := runApproved(t, disablingSource, &delayRecorder{}, observation(tc.planned), observation(tc.beforeUpdate))
			if err == nil {
				t.Fatal("Run() error = nil, want the precondition failure")
			}
			if !strings.Contains(shown, tc.wantShown) {
				t.Errorf("Out at approval = %q, want it to contain %q", shown, tc.wantShown)
			}
			if want := slices.Concat(reads, reads); !slices.Equal(server.RequestLines(), want) {
				t.Errorf("requests = %v, want %v without the PUT", server.RequestLines(), want)
			}
			if !strings.Contains(out.String(), tc.wantCondition) {
				t.Errorf("Out = %q, want it to contain %q", out.String(), tc.wantCondition)
			}
		})
	}
}
