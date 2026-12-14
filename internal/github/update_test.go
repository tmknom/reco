package github

import (
	"bufio"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestRequestOfKind_ActionsPermissions は、Actions 権限の要求の本文が、送る値にある設定のフィールドだけを持つことを確かめる。
// 必須の項目 enabled を併送するかは送る値を導く側が決めるため、GitHub 連携は送る値にない enabled を足さない。
// enabled のない送る値は契約との照合 (settingdef.Definitions.CheckSentValues) が止めるため、照合のあとの本文の写し方を requestOfKind で確かめる。
//
//trace:checks INV-001 FR-011
func TestRequestOfKind_ActionsPermissions(t *testing.T) {
	cases := []struct {
		name   string
		values []settingdef.SentValue
		want   map[string]any
	}{
		{
			name:   "sha_pinning_required without enabled does not add enabled",
			values: []settingdef.SentValue{sendSetting(setting.SHAPinningRequired, setting.BoolValue(true))},
			want:   map[string]any{"sha_pinning_required": true},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := New(testToken).requestOfKind(mustReference(t, "owner/repo"), repositorySettingEndpoint(setting.ActionsEnabled), tc.values, UpdateDestination{})
			var got map[string]any
			if err := json.Unmarshal(request.body, &got); err != nil {
				t.Fatalf("request body %q is not JSON: %v", request.body, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("request body = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestUpdate_CoversUpdateEndpointContracts は、どの更新エンドポイントの契約についても、受け付ける設定をそれぞれ一つの要求にでき、
// 受け付けない設定は要求を作る前に止まり、更新エンドポイントの種類が違えばメソッドとパスの組が違うことを確かめる。
// 契約に設定を足して送り方を書き忘れることと、二つの種類の宛先を写し間違えることを検出する。
//
//trace:checks INV-001 FR-012
func TestUpdate_CoversUpdateEndpointContracts(t *testing.T) {
	c := New(testToken)
	reference := mustReference(t, sampleReference)
	destination := sampleDestination()
	kinds := map[string]settingdef.UpdateEndpointKind{}
	for _, contract := range settingdef.All().UpdateEndpointContracts {
		sample := sampleOf(t, contract)
		for _, key := range contract.Accepts {
			for _, values := range sampleSentValues(t, contract, key) {
				request, stopped := requestOf(c, reference, sample, values, destination)
				if stopped != nil {
					t.Errorf("update endpoint %d stopped to send %s: %v", contract.Endpoint, key, stopped)
					continue
				}
				shape := request.method + " " + request.url.EscapedPath()
				if other, ok := kinds[shape]; ok && other != contract.Endpoint {
					t.Errorf("update endpoints %d and %d both send %s", other, contract.Endpoint, shape)
				}
				kinds[shape] = contract.Endpoint
			}
		}
		for _, key := range setting.Keys() {
			if slices.Contains(contract.Accepts, key) {
				continue
			}
			values := []settingdef.SentValue{settingdef.SendValue(sampleUnit(t, key), sampleValues(t, key)[0])}
			if _, stopped := requestOf(c, reference, sample, values, destination); stopped == nil {
				t.Errorf("update endpoint %d made a request for %s, which it does not accept", contract.Endpoint, key)
			}
		}
	}
}

// TestRequestOfKind_StopsOnUndefinedKind は、要求の形を決められない更新エンドポイントの種類では、要求を作らずに止まることを確かめる。
//
//trace:checks INV-001
func TestRequestOfKind_StopsOnUndefinedKind(t *testing.T) {
	assertPanics(t, func() {
		_ = New(testToken).requestOfKind(mustReference(t, "owner/repo"), settingdef.UpdateEndpoint{}, nil, UpdateDestination{})
	})
}

// requestOf は、updateRequestOf の要求と、止まったときはその値を返す。
func requestOf(c *Client, reference repository.Reference, endpoint settingdef.UpdateEndpoint, values []settingdef.SentValue, destination UpdateDestination) (request updateRequest, stopped any) {
	defer func() { stopped = recover() }()
	return c.updateRequestOf(reference, endpoint, values, destination), nil
}

// TestUpdate_SendsToObservedEnvironmentSpelling は、Environment に宛てるどの更新エンドポイントの要求も、
// 宛先の材料の観測の綴りへ送り、宣言の綴りへ送らないことを確かめる。綴りを引く規則は TestEnvironmentDestinationOf が確かめ、
// ここでは更新エンドポイントの種類ごとに宛先の材料から綴りを引くつなぎ目を確かめる。
//
//trace:checks INV-001 INV-004
func TestUpdate_SendsToObservedEnvironmentSpelling(t *testing.T) {
	// 宣言の sample-environment と英字の大文字小文字だけが違う綴り
	const observed = "Sample-Environment"
	var mu sync.Mutex
	var gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotPath = r.URL.EscapedPath()
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	reference := mustReference(t, sampleReference)
	destination := sampleDestinationSpelled(observed)
	addressed := 0
	for _, contract := range settingdef.All().UpdateEndpointContracts {
		sample := sampleOf(t, contract)
		for _, key := range contract.Accepts {
			for _, values := range sampleSentValues(t, contract, key) {
				// Environment に宛てるかは、宣言の綴りの宛先で作った要求で決める。観測の綴りの宛先で要求を送らなかった種類も見逃さないため
				if !strings.Contains(c.updateRequestOf(reference, sample, values, sampleDestination()).url.EscapedPath(), "/environments/") {
					continue
				}
				addressed++
				mu.Lock()
				gotPath = ""
				mu.Unlock()
				// 応答の読み方はこのテストの対象でないため、更新操作の結果は見ない
				_, _ = c.Update(t.Context(), reference, sample, values, destination)
				mu.Lock()
				path := gotPath
				mu.Unlock()
				if !strings.Contains(path, "/environments/"+observed) || strings.Contains(path, sampleEnvironment) {
					t.Errorf("update endpoint %d sent %s to %q, want a request to the observed spelling %q", contract.Endpoint, key, path, observed)
				}
			}
		}
	}
	if addressed == 0 {
		t.Error("no update endpoint sent a request to an environment")
	}
}

// TestCharacterizationScenariosSendToEveryUpdateEndpoint は、cmd の特性テストの要求の記録が、どの更新エンドポイントの契約についても、
// 送り得るメソッドとパスの組をすべて含むことを確かめる。
// 更新エンドポイントか要求の形を足して、送る要求を固定する場面を足し忘れることを検出する。
// 見本の要求の、リポジトリと名前の部分を任意の文字列にしたメソッドとパスの形で照合する。
func TestCharacterizationScenariosSendToEveryUpdateEndpoint(t *testing.T) {
	recorded := characterizationRequests(t)
	c := New(testToken)
	reference := mustReference(t, sampleReference)
	destination := sampleDestination()
	for _, contract := range settingdef.All().UpdateEndpointContracts {
		sample := sampleOf(t, contract)
		for _, key := range contract.Accepts {
			for _, values := range sampleSentValues(t, contract, key) {
				request := c.updateRequestOf(reference, sample, values, destination)
				line := request.method + " " + request.url.EscapedPath()
				if !slices.ContainsFunc(recorded, requestShape(request.method, request.url.EscapedPath()).MatchString) {
					t.Errorf("no characterization scenario sends %s to update endpoint %d", line, contract.Endpoint)
				}
			}
		}
	}
}

// characterizationRequests は、cmd の特性テストの golden が記録した、読み取りでない要求のメソッドとパスを返す。
func characterizationRequests(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob("../../cmd/testdata/characterization/*.golden")
	if err != nil || len(paths) == 0 {
		t.Fatalf("glob characterization golden files: %v, %d files", err, len(paths))
	}
	line := regexp.MustCompile(`^(PUT|PATCH|POST|DELETE) [^ ?]+`)
	var requests []string
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			t.Fatalf("open %s: %v", path, err)
		}
		scanner := bufio.NewScanner(f)
		scanner.Buffer(nil, 1<<20)
		for scanner.Scan() {
			if request := line.FindString(scanner.Text()); request != "" {
				requests = append(requests, request)
			}
		}
		if err := scanner.Err(); err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		_ = f.Close()
	}
	return requests
}

// requestShape は、見本の要求のメソッド method とパス path から、リポジトリと名前の部分を任意のパス要素にした形を返す。
func requestShape(method, path string) *regexp.Regexp {
	pattern := regexp.QuoteMeta(method + " " + path)
	for _, name := range []string{sampleReference, sampleEnvironment, sampleVariable, strconv.Itoa(sampleRulesetID), strconv.Itoa(samplePatternID)} {
		element := `[^/]+`
		if strings.Contains(name, "/") {
			element = `[^/]+/[^/]+`
		}
		pattern = strings.ReplaceAll(pattern, regexp.QuoteMeta(name), element)
	}
	return regexp.MustCompile("^" + pattern + "$")
}

// TestUpdate_StopsBeforeSending は、宛先の材料（Environment の一覧、個別パターン、Ruleset の ID）が足りなければ、要求を送る前に止まることを確かめる。
// 受け付けない設定の形は TestUpdate_CoversUpdateEndpointContracts が確かめる。
//
//trace:checks INV-001
func TestUpdate_StopsBeforeSending(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	policy := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production)
	existing := observation.Environment{ID: 1, Name: "production", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicySelected)}
	withPatterns := observation.Environments{Existing: []observation.Environment{existing.WithDeploymentPatterns(observation.Observed(observation.DeploymentPatterns{
		IDs: map[setting.DeploymentPattern]observation.DeploymentPatternID{{Type: setting.DeploymentPatternBranch, Name: "main"}: 1},
	}))}}
	cases := []struct {
		name        string
		endpoint    settingdef.UpdateEndpoint
		values      []settingdef.SentValue
		destination UpdateDestination
	}{
		{
			name:     "environment without the read of environments",
			endpoint: settingdef.EnvironmentEndpoint(production),
			values:   []settingdef.SentValue{settingdef.SendValue(setting.EnvironmentUnit(production), setting.Present())},
		},
		{
			name:        "a deployment pattern to remove from an absent environment",
			endpoint:    settingdef.DeploymentPatternRemovalEndpoint(production),
			values:      []settingdef.SentValue{settingdef.SendDeploymentPattern(policy, samplePattern)},
			destination: inNoEnvironments(),
		},
		{
			name:        "a deployment pattern to remove that is not in the read",
			endpoint:    settingdef.DeploymentPatternRemovalEndpoint(production),
			values:      []settingdef.SentValue{settingdef.SendDeploymentPattern(policy, samplePattern)},
			destination: UpdateDestination{}.InEnvironments(withPatterns),
		},
		{
			name:     "a ruleset value update without the ruleset ID",
			endpoint: settingdef.RulesetValueUpdateEndpoint(mustRulesetName(t, "protect")),
			values:   []settingdef.SentValue{settingdef.SendValue(setting.RulesetUnit(mustRulesetName(t, "protect")), setting.RulesetValue(interpretedRulesetValue()))},
		},
		{
			name:     "a ruleset deletion without the ruleset ID",
			endpoint: settingdef.RulesetDeletionEndpoint(mustRulesetName(t, "protect")),
			values:   []settingdef.SentValue{settingdef.SendValue(setting.RulesetUnit(mustRulesetName(t, "protect")), setting.Absent())},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name+" stops before sending", func(t *testing.T) {
			c := newTestClient(t, func(http.ResponseWriter, *http.Request) {
				t.Error("Update() sent a request")
			})
			assertPanics(t, func() {
				_, _ = c.Update(t.Context(), mustReference(t, "owner/repo"), tc.endpoint, tc.values, tc.destination)
			})
		})
	}
}

// TestUpdate_NotFoundHasNoReadNextStep は、更新要求の 404 のエラーが、読み取りの 404 の次にすることを含まないことを確かめる。
//
//trace:checks FR-013
func TestUpdate_NotFoundHasNoReadNextStep(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	values := []settingdef.SentValue{sendSetting(setting.DeleteBranchOnMerge, setting.BoolValue(true))}

	_, err := c.Update(t.Context(), mustReference(t, "owner/repo"), repositorySettingEndpoint(setting.DeleteBranchOnMerge), values, UpdateDestination{})

	if !errors.Is(err, observation.ErrNotFound) {
		t.Fatalf("Update() error = %v, want %v", err, observation.ErrNotFound)
	}
	for _, step := range []string{repositoryNotFoundNextStep, permissionNextStep} {
		if strings.Contains(err.Error(), step) {
			t.Errorf("error = %q, must not carry the next step of a read %q", err, step)
		}
	}
}
