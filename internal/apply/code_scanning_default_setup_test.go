package apply

import (
	"net/http"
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
)

// TestRun_CodeScanningDefaultSetupState は、Default setup の状態の更新要求を送り、
// 更新操作の成功のあと、更新後の観測で状態が一致してから完了にすることを確かめる (Security の設計の更新方式)。
//
//trace:checks FR-011 FR-012
func TestRun_CodeScanningDefaultSetupState(t *testing.T) {
	t.Run("configuring sends state and is updated once the state is configured after 202", func(t *testing.T) {
		accepted := response{status: http.StatusAccepted, body: `{"run_id":42,"run_url":"https://api.github.com/repos/owner/repo/actions/runs/42"}`}
		out, shown, server, err := runSecurity(t, securityConfigPrefix+configuredLine, &delayRecorder{},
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
		// 構成すると言語が既定値に変わるが、比べない設定のため予期しない変化にしない
		if !strings.Contains(out.String(), "owner/repo: updated") || strings.Contains(out.String(), "Other settings:") {
			t.Errorf("Out = %q, want the repository updated without other settings", out.String())
		}
	})

	t.Run("not configuring shows the discarded settings before approval and is updated after 200", func(t *testing.T) {
		out, shown, server, err := runSecurity(t, securityConfigPrefix+notConfiguredLine, &delayRecorder{},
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
		if !slices.Equal(server.RequestLines(), want) || !strings.Contains(out.String(), "owner/repo: updated") {
			t.Errorf("requests = %v, Out = %q, want %v and the repository updated", server.RequestLines(), out.String(), want)
		}
	})

	t.Run("202 with the state never changing is failed after the last re-observation without a possible cause", func(t *testing.T) {
		delays := &delayRecorder{}
		observations := [][]response{
			codeScanningDefaultSetupObservation(notConfiguredSetup),
			codeScanningDefaultSetupObservation(notConfiguredSetup), {{status: http.StatusAccepted, body: `{"run_id":0,"run_url":""}`}},
		}
		for range 6 {
			observations = append(observations, codeScanningDefaultSetupObservation(notConfiguredSetup))
		}
		out, _, _, err := runSecurity(t, securityConfigPrefix+configuredLine, delays, observations...)
		if err == nil {
			t.Fatal("Run() error = nil, want the failed change")
		}
		for _, want := range []string{"owner/repo: failed", "Update request: succeeded", "Desired state: does not match"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("Out = %q, want it to contain %q", out.String(), want)
			}
		}
		if strings.Contains(out.String(), "Possible cause:") {
			t.Errorf("Out = %q, want no possible cause", out.String())
		}
		if want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}; !slices.Equal(delays.delays, want) {
			t.Errorf("delays = %v, want %v", delays.delays, want)
		}
	})

	t.Run("409 is failed without resending or observing after the update", func(t *testing.T) {
		conflict := response{status: http.StatusConflict, body: `{"message":"Configuration update already in progress."}`}
		out, _, server, err := runSecurity(t, securityConfigPrefix+configuredLine, &delayRecorder{},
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
			out, _, server, err := runSecurity(t, securityConfigPrefix+tc.line, &delayRecorder{},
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

// codeScanningDefaultSetupObservation は、Default setup の領域を読む公開リポジトリの観測に、body を返す応答の並び。
func codeScanningDefaultSetupObservation(body githubtest.CodeScanningDefaultSetupBody) []response {
	return []response{okRepository(1, false, false), {status: http.StatusOK, body: body.JSON()}}
}
