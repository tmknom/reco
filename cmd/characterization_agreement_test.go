package cmd

import (
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/present/progressview"
)

// TestCharacterization_JSONAgreesWithDefault は、同じ場面を default と json で実行した記録が、同じ終了コードと要求を持ち、同じ結論を示すことを確かめる。
// 結論は default の表示のうち表示仕様の固定の語で書かれた行から読む。確かめる性質はテスト戦略の特性テストの検査が定める。
//
//trace:checks FR-007 FR-013 FR-014
func TestCharacterization_JSONAgreesWithDefault(t *testing.T) {
	for _, name := range goldenNames(t) {
		t.Run(name, func(t *testing.T) {
			runs := goldenRuns(t, name)
			declared := declaredRepositories(readCharacterizationScenario(t, filepath.Join(characterizationDir, name+".txt")).config)
			for _, shown := range runs {
				if shown.isJSON() {
					continue
				}
				i := slices.IndexFunc(runs, func(r goldenRun) bool {
					return slices.Equal(r.args, append(slices.Clone(shown.args), "--format", "json"))
				})
				written := runs[i]
				command := strings.Join(shown.args, " ")
				result := written.result(t)
				if shown.exitCode != written.exitCode {
					t.Errorf("reco %s: got exit code %s, and %s in JSON mode", command, shown.exitCode, written.exitCode)
				}
				if !slices.Equal(shown.requests, written.requests) {
					t.Errorf("reco %s: got requests\n%v\nand in JSON mode\n%v", command, shown.requests, written.requests)
				}
				// JSON 表示仕様のとおり、選択したすべての対象リポジトリを、変更予定がなくても設定宣言の並びで持つ
				var names []string
				for _, repository := range objects(result["repositories"]) {
					names = append(names, repository["name"].(string))
				}
				if !slices.Equal(names, declared) {
					t.Errorf("reco %s: got repositories %v in JSON mode, want every declared repository %v", command, names, declared)
				}
				if got, want := shownPlanConclusion(t, shown.stdout), jsonPlanConclusion(result); !reflect.DeepEqual(got, want) {
					t.Errorf("reco %s: got plan conclusion %+v, and %+v in JSON mode", command, got, want)
				}
				if shown.args[0] == "apply" {
					if got, want := shownRepositoryResults(t, shown.stdout), jsonRepositoryResults(result); !reflect.DeepEqual(got, want) {
						t.Errorf("reco %s: got change results %+v, and %+v in JSON mode", command, got, want)
					}
					// 表示仕様の apply の承認前の提示と変更結果の構成のとおり、すべて変更不要なら No changes. を、すべて完了か変更不要なら Apply complete. を示す
					succeeded := strings.Contains(shown.stdout, "\nApply complete.\n") || strings.HasPrefix(shown.stdout, "No changes.\n")
					if want := result["status"] == "succeeded"; succeeded != want {
						t.Errorf("reco %s: got the default output succeeded %t, and status %v in JSON mode", command, succeeded, result["status"])
					}
				}
				for _, message := range messages(result) {
					if !strings.Contains(shown.stdout, message) {
						t.Errorf("reco %s: got message %q in JSON mode that the default output does not show", command, message)
					}
				}
			}
		})
	}
}

// TestCharacterization_DetailedExitCode は、すべての場面で plan --detailed-exitcode を default と json で実行し、
// 終了コードが指定しない実行の golden から CLI 仕様のとおりに導いた値になり、stdout と要求がその golden と同じであることを確かめる。
//
//trace:checks FR-007 FR-014
func TestCharacterization_DetailedExitCode(t *testing.T) {
	for _, name := range goldenNames(t) {
		t.Run(name, func(t *testing.T) {
			scenario := readCharacterizationScenario(t, filepath.Join(characterizationDir, name+".txt"))
			golden := goldenRuns(t, name)
			want := golden[0].exitCode
			if want == "0" && slices.ContainsFunc(objects(golden[1].result(t)["repositories"]), func(r map[string]any) bool { return len(objects(r["changes"])) > 0 }) {
				want = "2"
			}
			for i, args := range [][]string{{"plan", "--detailed-exitcode"}, {"plan", "--detailed-exitcode", "--format", "json"}} {
				output, _ := runCharacterization(t, scenario, make([]bool, len(scenario.sections)), args)
				got := readGoldenRun(args, output[goldenRunHeader.FindStringIndex(output)[1]:])
				if got.exitCode != want {
					t.Errorf("reco %s: got exit code %s, want %s", strings.Join(args, " "), got.exitCode, want)
				}
				if got.stdout != golden[i].stdout || !slices.Equal(got.requests, golden[i].requests) {
					t.Errorf("reco %s: got stdout\n%s\nrequests %v\nwant the same as reco %s\n%s\nrequests %v",
						strings.Join(args, " "), got.stdout, got.requests, strings.Join(golden[i].args, " "), golden[i].stdout, golden[i].requests)
				}
			}
		})
	}
}

// TestCharacterization_DebugLogLevel は、すべての場面を --log-level debug で実行し、CLI 仕様の診断ログの約束を確かめる。確かめる性質はテスト戦略の特性テストの検査が定める。
// 要求のログの行は msg やキーではなく、stub の URL の値で見分ける。CLI 仕様が msg とフィールドの名前を契約にしないため。
//
//trace:checks QR-001
func TestCharacterization_DebugLogLevel(t *testing.T) {
	for _, name := range goldenNames(t) {
		t.Run(name, func(t *testing.T) {
			scenario := readCharacterizationScenario(t, filepath.Join(characterizationDir, name+".txt"))
			golden := goldenRuns(t, name)
			for i, args := range characterizationRuns {
				debugArgs := append([]string{"--log-level", "debug"}, args...)
				command := strings.Join(debugArgs, " ")
				output, stderr := runCharacterization(t, scenario, make([]bool, len(scenario.sections)), debugArgs)
				if strings.Contains(output+stderr, ghEnvValue) {
					t.Errorf("reco %s: got output containing the token", command)
				}
				got := readGoldenRun(debugArgs, output[goldenRunHeader.FindStringIndex(output)[1]:])
				if got.exitCode != golden[i].exitCode || got.stdout != golden[i].stdout || !slices.Equal(got.requests, golden[i].requests) {
					t.Errorf("reco %s: got exit code %s, stdout\n%s\nrequests %v\nwant the same as reco %s", command, got.exitCode, got.stdout, got.requests, strings.Join(args, " "))
				}
				// stderr は golden に固定しないため、同じ場面をオプションなしで実行した stderr と比べる
				_, plain := runCharacterization(t, scenario, make([]bool, len(scenario.sections)), args)
				debug, rest := splitDebugRecords(stderr)
				if rest != plain {
					t.Errorf("reco %s: got stderr without DEBUG records\n%s\nwant the same as reco %s\n%s", command, rest, strings.Join(args, " "), plain)
				}

				var logged []string
				for _, record := range debug {
					for _, value := range record {
						if s, ok := value.(string); ok && strings.HasPrefix(s, "http://"+normalizedStubHost+"/") {
							logged = append(logged, strings.TrimPrefix(s, "http://"+normalizedStubHost))
						}
					}
				}
				var received []string
				for _, line := range golden[i].requests {
					if line != "" {
						received = append(received, strings.Fields(line)[1])
					}
				}
				if scenario.interrupt == "" && !slices.Equal(logged, received) ||
					scenario.interrupt != "" && (len(logged) < len(received) || !slices.Equal(logged[:len(received)], received)) {
					t.Errorf("reco %s: got request logs for %v, want one for each received request %v", command, logged, received)
				}
			}
		})
	}
}

// recordedWrite は、writeRecorder が受けた書き込みの一つ。
type recordedWrite struct {
	text string
	// fromProgressLog は、書き込みの呼び出し元に、進行ログの文言の package の関数があったかを示す。
	fromProgressLog bool
}

type writeRecorder struct {
	writes []recordedWrite
}

func (r *writeRecorder) Write(p []byte) (int, error) {
	// package のパスを型から取り、package を移したときに見分けが黙って外れないようにする
	progressLog := reflect.TypeFor[progressview.Writer]().PkgPath() + "."
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	write := recordedWrite{text: string(p)}
	for {
		frame, more := frames.Next()
		if strings.HasPrefix(frame.Function, progressLog) {
			write.fromProgressLog = true
			break
		}
		if !more {
			break
		}
	}
	r.writes = append(r.writes, write)
	return len(p), nil
}

// TestCharacterization_NoProgress は、すべての場面を --no-progress で実行し、進行ログだけが止まることを確かめる。確かめる性質はテスト戦略の特性テストの検査が定める。
func TestCharacterization_NoProgress(t *testing.T) {
	for _, name := range goldenNames(t) {
		t.Run(name, func(t *testing.T) {
			scenario := readCharacterizationScenario(t, filepath.Join(characterizationDir, name+".txt"))
			golden := goldenRuns(t, name)
			for i, args := range characterizationRuns {
				shownArgs := append(slices.Clone(args), "--no-progress=false")
				var recorder writeRecorder
				code, stdout, requests, host := executeCharacterization(t, scenario, make([]bool, len(scenario.sections)), shownArgs, &recorder)
				var all, withoutProgressLog strings.Builder
				progressLogs := 0
				for _, write := range recorder.writes {
					all.WriteString(write.text)
					if write.fromProgressLog {
						progressLogs++
						continue
					}
					withoutProgressLog.WriteString(write.text)
				}
				output := formatCharacterizationRun(shownArgs, code, stdout, requests, host)
				shown := readGoldenRun(shownArgs, output[goldenRunHeader.FindStringIndex(output)[1]:])
				if shown.exitCode != golden[i].exitCode || shown.stdout != golden[i].stdout || !slices.Equal(shown.requests, golden[i].requests) {
					t.Errorf("reco %s: got\n%s\nwant the same as reco %s", strings.Join(shownArgs, " "), output, strings.Join(args, " "))
					continue
				}
				// stderr は golden に固定しないため、同じ場面をオプションなしで実行した stderr と比べる
				_, plain := runCharacterization(t, scenario, make([]bool, len(scenario.sections)), args)
				if shownStderr := normalizeCharacterizationOutput(all.String(), host); shownStderr != plain {
					t.Errorf("reco %s: got stderr\n%s\nwant the same as reco %s\n%s", strings.Join(shownArgs, " "), shownStderr, strings.Join(args, " "), plain)
					continue
				}
				// CLI 仕様のとおり、観測の最初の読み取り要求の前に進行ログが出る。見分けが外れたまま、何も除かない比較で通ることを防ぐ
				if len(requests) > 0 && progressLogs == 0 {
					t.Errorf("reco %s: got no write from the progress log, want at least one before the requests %v", strings.Join(shownArgs, " "), requests)
					continue
				}

				suppressedArgs := append(slices.Clone(args), "--no-progress")
				got, gotStderr := runCharacterization(t, scenario, make([]bool, len(scenario.sections)), suppressedArgs)
				want := formatCharacterizationRun(suppressedArgs, code, stdout, requests, host)
				wantStderr := normalizeCharacterizationOutput(withoutProgressLog.String(), host)
				if got != want || gotStderr != wantStderr {
					t.Errorf("reco %s: got\n%sstderr\n%s\nwant the run without the option less the progress log\n%sstderr\n%s", strings.Join(suppressedArgs, " "), got, gotStderr, want, wantStderr)
				}
			}
		})
	}
}

// scenarioRepositoryLine は、場面の設定宣言で対象リポジトリを宣言する行。場面の設定宣言は repositories の要素を2字下げで書く。
var scenarioRepositoryLine = regexp.MustCompile(`(?m)^  - name: (\S+)$`)

// declaredRepositories は、場面の設定宣言 config が宣言する対象リポジトリの名前を並びのまま返す。
func declaredRepositories(config string) []string {
	var got []string
	for _, m := range scenarioRepositoryLine.FindAllStringSubmatch(config, -1) {
		got = append(got, m[1])
	}
	return got
}

// planConclusion は、変更計画の結論。表示仕様の固定の語で書かれた行から読めるものに限る。
type planConclusion struct {
	checked              int
	repositories         []string
	toUpdate             int
	changes              int
	notApplicableReasons []string
	resumedChanges       int
	noChanges            bool
	cannotApply          bool
}

var (
	checkedLine       = regexp.MustCompile(`(?m)^Repositories checked: (\d+)$`)
	repositoryLine    = regexp.MustCompile(`(?m)^Repository: (\S+)$`)
	summaryLine       = regexp.MustCompile(`(?m)^Plan: (\d+) repositor(?:y|ies) to update, (\d+) changes?$`)
	notApplicableLine = regexp.MustCompile(`(?m)^    Cannot apply: (.+)$`)
	plannedChangeLine = regexp.MustCompile(`^  \S`)
)

// shownPlanConclusion は、default の表示 shown から変更計画の結論を読む。
func shownPlanConclusion(t *testing.T, shown string) planConclusion {
	t.Helper()
	checked := checkedLine.FindStringSubmatch(shown)
	if checked == nil {
		t.Fatalf("got no Repositories checked line in:\n%s", shown)
	}
	c := planConclusion{
		checked:        atoi(t, checked[1]),
		resumedChanges: shownResumedChanges(shown),
		noChanges:      strings.Contains(shown, "\nNo changes.\n") || strings.HasPrefix(shown, "No changes.\n"),
		cannotApply:    strings.Contains(shown, "\nPlan cannot be applied.\n"),
	}
	for _, m := range repositoryLine.FindAllStringSubmatch(shown, -1) {
		c.repositories = append(c.repositories, m[1])
	}
	for _, m := range notApplicableLine.FindAllStringSubmatch(shown, -1) {
		c.notApplicableReasons = append(c.notApplicableReasons, m[1])
	}
	if summary := summaryLine.FindStringSubmatch(shown); summary != nil {
		c.toUpdate, c.changes = atoi(t, summary[1]), atoi(t, summary[2])
	}
	return c
}

// shownResumedChanges は、default の表示 shown で、Resumed settings: の行を一つ以上添えた変更予定の数を返す。
// 必ず残る設定は一行にまとまるため、行ではなく変更予定を数える。
func shownResumedChanges(shown string) int {
	count, counted := 0, false
	for line := range strings.Lines(shown) {
		switch {
		case plannedChangeLine.MatchString(line):
			counted = false
		case strings.HasPrefix(line, "    Resumed settings: ") && !counted:
			count, counted = count+1, true
		}
	}
	return count
}

// jsonPlanConclusion は、JSON の結果 result から変更計画の結論を読む。
func jsonPlanConclusion(result map[string]any) planConclusion {
	repositories := objects(result["repositories"])
	c := planConclusion{checked: len(repositories), cannotApply: result["status"] == "not_applicable"}
	for _, repository := range repositories {
		changes := objects(repository["changes"])
		if len(changes) > 0 {
			c.repositories = append(c.repositories, repository["name"].(string))
		}
		c.changes += len(changes)
		for _, change := range changes {
			if applicability, _ := change["applicability"].(map[string]any); applicability["state"] == "not_applicable" {
				c.notApplicableReasons = append(c.notApplicableReasons, applicability["message"].(string))
			}
			if len(objects(change["resumed_settings"])) > 0 {
				c.resumedChanges++
			}
		}
	}
	c.toUpdate, c.noChanges = len(c.repositories), c.changes == 0
	return c
}

// repositoryResult は、対象リポジトリの変更結果。changes は、論理的な設定変更ごとの変更結果を実行順に持ち、対象リポジトリの行が結果を示すときは nil である。
// 論理的な設定変更の名前は、Environment などの名前をキーに埋め込む表記が表示仕様の契約でないため比べない。
type repositoryResult struct {
	name    string
	result  string
	changes []string
}

var (
	repositoryResultLine = regexp.MustCompile(`^  (\S+): (completed|failed|not attempted|no change needed)$`)
	repositoryNameLine   = regexp.MustCompile(`^  (\S+)$`)
	changeResultLine     = regexp.MustCompile(`^    \S.*: (completed|failed|not attempted)$`)
)

// shownRepositoryResults は、default の表示 shown の Applying changes... に続く変更結果を読む。
func shownRepositoryResults(t *testing.T, shown string) []repositoryResult {
	t.Helper()
	_, report, ok := strings.Cut(shown, "\nApplying changes...\n")
	if !ok {
		return nil
	}
	var got []repositoryResult
	for line := range strings.Lines(report) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			break
		}
		if m := repositoryResultLine.FindStringSubmatch(line); m != nil {
			got = append(got, repositoryResult{name: m[1], result: m[2]})
		} else if m := repositoryNameLine.FindStringSubmatch(line); m != nil {
			got = append(got, repositoryResult{name: m[1], result: "not completed", changes: []string{}})
		} else if m := changeResultLine.FindStringSubmatch(line); m != nil {
			if len(got) == 0 || got[len(got)-1].changes == nil {
				t.Fatalf("got a change result line %q outside a repository without its own result", line)
			}
			got[len(got)-1].changes = append(got[len(got)-1].changes, m[1])
		}
	}
	return got
}

// jsonRepositoryResults は、JSON の結果 result から、default の表示が示すはずの変更結果を読む。
// 表示仕様の変更結果の構成のとおり、完了しなかった対象リポジトリ (not_completed) は、論理的な設定変更が1件なら対象リポジトリの行に結果を示し、
// 2件以上なら論理的な設定変更ごとに示す。先行する対象リポジトリが完了しなかった対象リポジトリは not_attempted で、対象リポジトリの行に示す。
func jsonRepositoryResults(result map[string]any) []repositoryResult {
	var got []repositoryResult
	for _, repository := range objects(result["repositories"]) {
		word, ok := repository["result"].(string)
		if !ok {
			return nil
		}
		r := repositoryResult{name: repository["name"].(string), result: strings.ReplaceAll(word, "_", " ")}
		if word == "not_completed" {
			changes := objects(repository["logical_changes"])
			r.changes = []string{}
			for _, change := range changes {
				r.changes = append(r.changes, strings.ReplaceAll(change["result"].(string), "_", " "))
			}
			if len(changes) == 1 {
				r.result, r.changes = r.changes[0], nil
			}
		}
		got = append(got, r)
	}
	return got
}

// messages は、JSON の値 v に含まれる人向けの文 (message) を返す。
func messages(v any) []string {
	var got []string
	switch value := v.(type) {
	case map[string]any:
		for key, field := range value {
			if s, ok := field.(string); ok && key == "message" {
				got = append(got, s)
			}
			got = append(got, messages(field)...)
		}
	case []any:
		for _, element := range value {
			got = append(got, messages(element)...)
		}
	}
	return got
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatalf("got a non-number %q: %v", s, err)
	}
	return n
}
