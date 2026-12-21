package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/jsonoutputtest"
)

// 特性テストは、内部の型や package の分け方によらず、GitHub の stub に対する plan と apply の出力と、stub が受けた要求を golden に固定する。
// 期待値は現行の出力で、仕様から導いていないため、golden と実行から仕様で決まる性質 (表示と JSON の一致、更新を始めない条件と止まる条件) も確かめる。
// 役割、場面を置く条件、golden を書き直す手順はテスト戦略が定める。
// 要求の記録は、メソッド、エスケープしたパスとクエリ、本文で、ヘッダーは含めない。ヘッダーは GitHub のクライアントの一か所で決まり、その単体テストが確かめるため。
//
// 場面は testdata/characterization/<場面>.txt に、golden は同じ名前の .golden に置く。場面の名前は、その場面が出力に現す項目を示す。
// 場面のファイルは「-- 名前 --」の行で区切り、次の節を持つ。
//
//   - reco.yaml：設定宣言
//   - 「メソッド パス」(例：GET /repos/owner/repo)：その要求への応答。1行目が状態コード、2行目以降が本文。パスはデコードした形で書き、クエリは書かない。
//     同じ要求の節を複数書くと、届いた順に一つずつ返し、使い切ったあとは最後の応答を返し続ける
//   - 「メソッド パス after メソッド パス」(例：GET /repos/owner/repo after PATCH /repos/owner/repo)：after の後ろの要求が届いたあとの応答。
//     更新要求で変わった GitHub の状態を表す。after の後ろに「#N」を続けると、その要求が N 件届いたあとの応答になる。
//     after の節が複数当てはまるときは、ファイルの後ろの節を使い、当てはまらないあいだは前の規則で選ぶ
//   - interrupt：1行目の「メソッド パス」の要求が届いたら、応答を返さずに実行の中止を求める
//
// 本文を「@名前」で始めると、bodies.json のその名前の本文を使う。続けて「-項目」(入れ子は「.」でつなぐ) を並べるとその項目を除き、
// 最後に JSON のオブジェクトを書くと、その項目で上書きする。オブジェクトは入れ子ごとに重ね、null は項目を除かずに null にする。
// GitHub が項目を返さない応答と null を返す応答は、reco の読み方が違うため書き分ける。場面ごとに違う項目だけを書き、応答の差分を読めるようにするため。
// どの実行でも使われない節は、場面の書き誤りとしてテストを失敗させる。
//
// golden は、通常の実行では比べるだけで書き換えない。
var updateGolden = flag.Bool("update", false, "rewrite the golden files of the characterization tests from the current output")

const characterizationDir = "testdata/characterization"

// normalizedStubHost は、golden で stub の接続先 host を置き換えた固定の表記。
const normalizedStubHost = "github.test"

// characterizationRuns は、各場面で実行するコマンド。apply は承認の入力を読まないよう自動承認で実行する。
var characterizationRuns = [][]string{
	{"plan"},
	{"plan", "--format", "json"},
	{"apply", "--auto-approve"},
	{"apply", "--auto-approve", "--format", "json"},
}

// characterizationScenario は、場面のファイルから読んだ設定宣言と stub の応答。
type characterizationScenario struct {
	config string
	// sections は、応答の節を場面のファイルの並びで持つ。
	sections  []responseSection
	interrupt string
}

// responseSection は、場面のファイルの応答の節の一つ。
type responseSection struct {
	header string
	// request は、この節が応える要求の「メソッド パス」。
	request string
	// after は、この節を使い始める条件の要求の「メソッド パス」で、count 件届いたあとに使う。届いた順に返す節では空。
	after    string
	count    int
	response githubtest.Response
}

func TestCharacterization(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(characterizationDir, "*.txt"))
	if err != nil {
		t.Fatalf("list scenarios: %v", err)
	}
	if len(paths) == 0 {
		t.Fatalf("got no scenarios in %s", characterizationDir)
	}
	for _, name := range goldenNames(t) {
		if !slices.Contains(paths, filepath.Join(characterizationDir, name+".txt")) {
			t.Errorf("got %s.golden without its scenario %s.txt", name, name)
		}
	}
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".txt")
		t.Run(name, func(t *testing.T) {
			scenario := readCharacterizationScenario(t, path)
			used := make([]bool, len(scenario.sections))
			var got strings.Builder
			for _, args := range characterizationRuns {
				got.WriteString(runCharacterization(t, scenario, used, args))
			}
			for i, s := range scenario.sections {
				if !used[i] {
					t.Errorf("section %q is never used", s.header)
				}
			}
			goldenPath := filepath.Join(characterizationDir, name+".golden")
			if *updateGolden {
				if err := os.WriteFile(goldenPath, []byte(got.String()), 0o600); err != nil {
					t.Fatalf("write golden: %v", err)
				}
				return
			}
			want, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}
			if got.String() != string(want) {
				t.Errorf("output differs from %s; rerun with -update only if the change is intended\ngot:\n%s", goldenPath, got.String())
			}
		})
	}
}

// TestCharacterization_CoversEnumerations は、場面の golden の JSON に、列挙のすべての値が現れることを確かめる。
// 値の一覧は JSON Schema から読む。Go の列挙と JSON Schema の列挙の一致は、列挙を持つ package のテストが確かめているため、
// Go の列挙に値を足せば JSON Schema にも足され、場面のない値としてここで失敗する。
func TestCharacterization_CoversEnumerations(t *testing.T) {
	defs, _ := jsonoutputtest.Document(t, schemaPath)["$defs"].(map[string]any)
	cases := []struct {
		name string
		// schemaPath は、JSON Schema の $defs の下で列挙を持つ場所。
		schemaPath []string
		// unreachable は、場面を置かない値。reco の不具合でしか起きない値と、自動承認の実行では起きず cmd のほかのテストが確かめる値。
		unreachable []string
	}{
		{name: "status", schemaPath: []string{"status"}, unreachable: []string{"not_approved", "errored"}},
		{name: "key", schemaPath: []string{"known_key"}},
		{name: "unavailable_reason", schemaPath: []string{"unavailable_reason", "anyOf", "0"}},
		{name: "not_applicable_reason", schemaPath: []string{"not_applicable_reason", "anyOf", "0"}},
		{name: "side_effect_kind", schemaPath: []string{"known_side_effect_kind"}},
		{name: "note_kind", schemaPath: []string{"note_kind", "anyOf", "0"}},
		{name: "resume_certainty", schemaPath: []string{"resume_certainty"}},
		// not_determined は、reco の不具合で変更結果を組み立てられなかった対象リポジトリにだけ現れる
		{name: "repository_result", schemaPath: []string{"apply_repository", "properties", "result"}, unreachable: []string{"not_determined"}},
		{name: "logical_change_result", schemaPath: []string{"logical_change", "properties", "result"}},
		// internal_error は、更新を始めたあとに reco の不変条件が破れたときにだけ現れる
		{name: "logical_change_reason", schemaPath: []string{"logical_change_reason", "anyOf", "0"}, unreachable: []string{"internal_error"}},
	}
	got := characterizedValues(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			values := schemaEnumeration(t, defs, tc.schemaPath)
			for _, value := range tc.unreachable {
				if !slices.Contains(values, value) {
					t.Errorf("got unreachable value %q that the schema does not list", value)
				}
			}
			for _, value := range values {
				if !got[tc.name][value] && !slices.Contains(tc.unreachable, value) {
					t.Errorf("got no scenario whose JSON output has %s %q", tc.name, value)
				}
			}
		})
	}
}

// TestCharacterization_JSONConformsToSchema は、golden に固定した JSON の出力が、公開する JSON Schema に従うことを確かめる。
// golden を書き直すときに、JSON の契約に反する出力を正解として固定しないため。
//
//trace:checks FR-014
func TestCharacterization_JSONConformsToSchema(t *testing.T) {
	strict := jsonoutputtest.Strict(t, schemaPath, nil)
	for _, name := range goldenNames(t) {
		for _, result := range goldenJSONResults(t, name) {
			if err := strict.Validate(result); err != nil {
				t.Errorf("%s.golden: the JSON output does not conform to the schema: %v", name, err)
			}
		}
	}
}

// TestCharacterization_UpdateRequests は、golden に固定した要求が、更新を始めない条件と後続の更新を止める条件に従うことを確かめる。
// 更新要求の成否を受けて止まることは、stub が実行中に確かめる (characterizationScenario.handler)。
//
//trace:checks INV-002 INV-003 INV-004 INV-005
func TestCharacterization_UpdateRequests(t *testing.T) {
	for _, name := range goldenNames(t) {
		t.Run(name, func(t *testing.T) {
			runs := goldenRuns(t, name)
			var result map[string]any
			for _, run := range runs {
				if run.isJSON() && run.args[0] == "apply" {
					result = run.result(t)
				}
			}
			for _, run := range runs {
				command := strings.Join(run.args, " ")
				updates := run.updates()
				if run.args[0] == "plan" && len(updates) > 0 {
					t.Errorf("reco %s: got update requests %v, want none", command, updates)
				}
				if run.args[0] == "apply" && result["status"] == "not_applicable" && len(updates) > 0 {
					t.Errorf("reco %s: got update requests %v for a plan that cannot be applied, want none", command, updates)
				}
				for _, line := range updates {
					if n := slices.Index(updates, line); slices.Index(updates[n+1:], line) >= 0 {
						t.Errorf("reco %s: got update request %s twice, want it sent once", command, line)
					}
				}
				if run.args[0] == "apply" {
					for _, repository := range notStartedRepositories(result) {
						for _, line := range updates {
							if path := strings.Fields(line)[1]; strings.HasPrefix(path+"/", "/repos/"+repository+"/") {
								t.Errorf("reco %s: got update request %s to %s where no change started", command, line, repository)
							}
						}
					}
				}
			}
			stopped := false
			for _, repository := range objects(result["repositories"]) {
				for _, change := range objects(repository["logical_changes"]) {
					if stopped && change["result"] != "not_attempted" {
						t.Errorf("got %s result %v after a change that did not complete, want not_attempted", repository["name"], change["result"])
					}
					stopped = stopped || change["result"] != "completed"
				}
			}
		})
	}
}

// notStartedRepositories は、JSON の結果 result のうち、論理的な設定変更をどれも始めなかった対象リポジトリの名前を返す。
func notStartedRepositories(result map[string]any) []string {
	var got []string
	for _, repository := range objects(result["repositories"]) {
		changes := objects(repository["logical_changes"])
		if len(changes) > 0 && !slices.ContainsFunc(changes, func(c map[string]any) bool { return c["result"] != "not_attempted" }) {
			got = append(got, repository["name"].(string))
		}
	}
	return got
}

// sectionHeader は、場面のファイルの節の見出しの行。
var sectionHeader = regexp.MustCompile(`(?m)^-- (.+) --\n`)

func readCharacterizationScenario(t *testing.T, path string) characterizationScenario {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read scenario: %v", err)
	}
	src := string(data)
	headers := sectionHeader.FindAllStringSubmatchIndex(src, -1)
	if len(headers) == 0 || headers[0][0] != 0 {
		t.Fatalf("scenario %s must start with a section header", path)
	}
	bodies := readCharacterizationBodies(t)
	var scenario characterizationScenario
	for i, h := range headers {
		header := src[h[2]:h[3]]
		end := len(src)
		if i+1 < len(headers) {
			end = headers[i+1][0]
		}
		content := src[h[1]:end]
		switch header {
		case "reco.yaml":
			scenario.config = content
		case "interrupt":
			scenario.interrupt = strings.TrimSpace(content)
		default:
			status, body, _ := strings.Cut(content, "\n")
			code, err := strconv.Atoi(status)
			if err != nil {
				t.Fatalf("scenario %s: section %q must start with a status code: %v", path, header, err)
			}
			section := responseSection{header: header, request: header, response: githubtest.Response{Status: code, Body: resolveBody(t, bodies, strings.TrimSpace(body))}}
			if request, after, ok := strings.Cut(header, " after "); ok {
				section.request, section.after, section.count = request, after, 1
				if condition, count, ok := strings.Cut(after, " #"); ok {
					n, err := strconv.Atoi(count)
					if err != nil {
						t.Fatalf("scenario %s: section %q must end with a request count: %v", path, header, err)
					}
					section.after, section.count = condition, n
				}
			}
			scenario.sections = append(scenario.sections, section)
		}
	}
	if scenario.config == "" {
		t.Fatalf("scenario %s has no reco.yaml section", path)
	}
	return scenario
}

// handler は、要求を record に記録し、場面の応答を返す。登録のない要求は 500 を返し、テストの失敗として報告する。
// 使った節の位置を used に記録する。interrupt の要求が届いたら、応答を返さずに cancel で実行の中止を求める。
func (s characterizationScenario) handler(t *testing.T, cancel context.CancelFunc, used []bool, record func(string)) http.Handler {
	var mu sync.Mutex
	arrived := map[string]int{}
	// notSucceeded は、成功しなかった更新要求 (2xx 以外の応答か、応答のない中止)。そのあとに届く更新要求は INV-005 に反する。
	notSucceeded := ""
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record(requestLine(t, r))
		line := r.Method + " " + r.URL.Path
		update := r.Method != http.MethodGet
		mu.Lock()
		if update && notSucceeded != "" {
			t.Errorf("got update request %s after %s did not succeed, want no update request after it", line, notSucceeded)
		}
		if update && line == s.interrupt {
			notSucceeded = line
		}
		mu.Unlock()
		if line == s.interrupt {
			// 応答を返さずに、クライアントが中止で接続を閉じるのを待つ。応答と中止のどちらが先に届くかで出力が変わらないようにするため
			cancel()
			<-r.Context().Done()
			return
		}
		mu.Lock()
		i, ok := s.response(line, arrived)
		arrived[line]++
		if ok {
			used[i] = true
			if status := s.sections[i].response.Status; update && (status < 200 || status > 299) {
				notSucceeded = line
			}
		}
		mu.Unlock()
		if !ok {
			t.Errorf("got request %s, want one of the registered requests", line)
			githubtest.Response{Status: http.StatusInternalServerError}.ServeHTTP(w, r)
			return
		}
		s.sections[i].response.ServeHTTP(w, r)
	})
}

// response は、要求 line に返す節の位置を選ぶ。arrived は、この要求より前に届いた要求の数を要求ごとに持つ。
func (s characterizationScenario) response(line string, arrived map[string]int) (int, bool) {
	for i, section := range slices.Backward(s.sections) {
		if section.request == line && section.after != "" && arrived[section.after] >= section.count {
			return i, true
		}
	}
	var sequence []int
	for i, section := range s.sections {
		if section.request == line && section.after == "" {
			sequence = append(sequence, i)
		}
	}
	if len(sequence) == 0 {
		return 0, false
	}
	return sequence[min(arrived[line], len(sequence)-1)], true
}

// goldenNames は、golden のファイル名から拡張子を除いた名前を返す。
func goldenNames(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(characterizationDir, "*.golden"))
	if err != nil {
		t.Fatalf("list golden files: %v", err)
	}
	names := make([]string, len(paths))
	for i, path := range paths {
		names[i] = strings.TrimSuffix(filepath.Base(path), ".golden")
	}
	return names
}

// runCharacterization は、場面を args で一度実行し、終了コード、stdout、stderr、stub が受けた要求を golden の1節にして返す。
// 実行ごとに stub を立て直し、応答の並びを最初から使う。
func runCharacterization(t *testing.T, scenario characterizationScenario, used []bool, args []string) string {
	t.Helper()
	var stderr bytes.Buffer
	code, stdout, requests, host := executeCharacterization(t, scenario, used, args, &stderr)
	return formatCharacterizationRun(args, code, stdout, stderr.String(), requests, host)
}

// executeCharacterization は、場面を args で一度実行し、stderr を stderr に書かせて、終了コード、stdout、stub が受けた要求、stub の接続先 host を返す。
func executeCharacterization(t *testing.T, scenario characterizationScenario, used []bool, args []string, stderr io.Writer) (code int, stdout string, requests []string, host string) {
	t.Helper()
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", scenario.config)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	record := func(line string) {
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, line)
	}
	// 要求の本文を読む前に記録する必要があるため、本文を読んでから handler を呼ぶ githubtest.Server を使わない
	server := httptest.NewServer(scenario.handler(t, cancel, used, record))
	defer server.Close()
	host = server.Listener.Addr().String()

	var out bytes.Buffer
	env := Environment{
		Stdout: &out, Stderr: stderr, Stdin: unreadableReader{t}, WorkDir: workDir,
		Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}),
	}
	code = execute(ctx, args, env, testDependencies([]github.Option{github.WithBaseURL(&url.URL{Scheme: "http", Host: host})}))

	mu.Lock()
	defer mu.Unlock()
	return code, out.String(), slices.Clone(requests), host
}

// formatCharacterizationRun は、args の実行の終了コード、stdout、stderr、stub が受けた要求を golden の1節にする。
func formatCharacterizationRun(args []string, code int, stdout, stderr string, requests []string, host string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "=== reco %s ===\nexit code: %d\n", strings.Join(args, " "), code)
	writeCharacterizationOutput(&b, "stdout", normalizeCharacterizationOutput(stdout, host))
	writeCharacterizationOutput(&b, "stderr", normalizeCharacterizationOutput(stderr, host))
	b.WriteString("--- requests ---\n")
	for _, line := range requests {
		b.WriteString(line + "\n")
	}
	return b.String()
}

// requestLine は、要求 r を、メソッド、エスケープしたパスとクエリ、本文の1行にする。
// 本文はキーを並べ替えた JSON にし、数値の表記と null は送ったとおりに残す。キーの並びは JSON の意味に関わらないため。
func requestLine(t *testing.T, r *http.Request) string {
	line := r.Method + " " + r.URL.EscapedPath()
	if r.URL.RawQuery != "" {
		line += "?" + r.URL.RawQuery
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("read request body: %v", err)
	}
	if len(raw) == 0 {
		return line
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var body any
	if err := decoder.Decode(&body); err != nil {
		t.Errorf("decode request body %q: %v", raw, err)
		return line + " " + string(raw)
	}
	canonical, err := json.Marshal(body)
	if err != nil {
		t.Errorf("encode request body: %v", err)
	}
	return line + " " + string(canonical)
}

// timeAttribute は、ログのレコードの時刻。実行のたびに変わるため golden から除く。
var timeAttribute = regexp.MustCompile(`"time":"[^"]*",`)

// normalizeCharacterizationOutput は、実行のたびに変わる値 (ログの時刻、stub の接続先 host) を固定の表記に置き換える。
func normalizeCharacterizationOutput(output, host string) string {
	output = timeAttribute.ReplaceAllString(output, "")
	return strings.ReplaceAll(output, host, normalizedStubHost)
}

// writeCharacterizationOutput は、出力 output を名前 name の節として書く。末尾の改行の有無も出力の一部として残す。
func writeCharacterizationOutput(b *strings.Builder, name, output string) {
	b.WriteString("--- " + name + " ---\n")
	b.WriteString(output)
	if output != "" && !strings.HasSuffix(output, "\n") {
		b.WriteString("\n[no newline at end]\n")
	}
}

// readCharacterizationBodies は、場面が「@名前」で参照する応答本文を読む。
func readCharacterizationBodies(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(characterizationDir, "bodies.json"))
	if err != nil {
		t.Fatalf("read bodies: %v", err)
	}
	var bodies map[string]json.RawMessage
	if err := json.Unmarshal(data, &bodies); err != nil {
		t.Fatalf("decode bodies: %v", err)
	}
	return bodies
}

// resolveBody は、「@名前 -項目... {上書き}」の本文を、bodies の本文から項目を除き、上書きを重ねた本文にする。ほかの本文はそのまま返す。
func resolveBody(t *testing.T, bodies map[string]json.RawMessage, body string) string {
	t.Helper()
	ref, ok := strings.CutPrefix(body, "@")
	if !ok {
		return body
	}
	name, rest, _ := strings.Cut(ref, " ")
	base, ok := bodies[name]
	if !ok {
		t.Fatalf("got a reference to an undefined body %q", name)
	}
	var resolved any
	if err := json.Unmarshal(base, &resolved); err != nil {
		t.Fatalf("decode body %q: %v", name, err)
	}
	for strings.HasPrefix(rest, "-") {
		var field string
		field, rest, _ = strings.Cut(rest[1:], " ")
		removeField(t, resolved, strings.Split(field, "."))
	}
	if rest != "" {
		var overrides any
		if err := json.Unmarshal([]byte(rest), &overrides); err != nil {
			t.Fatalf("decode the overrides of body %q: %v", name, err)
		}
		resolved = overrideFields(resolved, overrides)
	}
	data, err := json.Marshal(resolved)
	if err != nil {
		t.Fatalf("encode body %q: %v", name, err)
	}
	return string(data)
}

// removeField は、JSON のオブジェクト body から、入れ子の項目 path を除く。ない項目を除こうとしたら、場面の書き誤りとして止める。
func removeField(t *testing.T, body any, path []string) {
	t.Helper()
	object, ok := body.(map[string]any)
	if !ok {
		t.Fatalf("got no object to remove %v from", path)
	}
	if _, ok := object[path[0]]; !ok {
		t.Fatalf("got no field %q to remove", path[0])
	}
	if len(path) == 1 {
		delete(object, path[0])
		return
	}
	removeField(t, object[path[0]], path[1:])
}

// overrideFields は、base に overrides を重ねた値を返す。両方がオブジェクトなら項目ごとに重ね、そうでなければ overrides を返す。
// JSON Merge Patch (RFC 7386) と違い、null は項目を除かずに null の値にする。
func overrideFields(base, overrides any) any {
	o, ok := overrides.(map[string]any)
	if !ok {
		return overrides
	}
	b, _ := base.(map[string]any)
	merged := maps.Clone(b)
	if merged == nil {
		merged = map[string]any{}
	}
	for k, v := range o {
		merged[k] = overrideFields(merged[k], v)
	}
	return merged
}

// characterizedValues は、golden の JSON の出力に現れた、列挙と同じ名前の値を、名前ごとに返す。
func characterizedValues(t *testing.T) map[string]map[string]bool {
	t.Helper()
	got := map[string]map[string]bool{}
	add := func(name string, value any) {
		if s, ok := value.(string); ok {
			if got[name] == nil {
				got[name] = map[string]bool{}
			}
			got[name][s] = true
		}
	}
	for _, name := range goldenNames(t) {
		for _, result := range goldenJSONResults(t, name) {
			add("status", result["status"])
			for _, repository := range objects(result["repositories"]) {
				add("repository_result", repository["result"])
				for _, c := range objects(repository["changes"]) {
					add("key", c["key"])
					current, _ := c["current"].(map[string]any)
					add("unavailable_reason", current["unavailable_reason"])
					applicability, _ := c["applicability"].(map[string]any)
					add("not_applicable_reason", applicability["reason"])
					for _, e := range objects(c["side_effects"]) {
						add("side_effect_kind", e["kind"])
					}
					for _, n := range objects(c["notes"]) {
						add("note_kind", n["kind"])
					}
					for _, r := range objects(c["resumed_settings"]) {
						add("resume_certainty", r["certainty"])
					}
				}
				for _, l := range objects(repository["logical_changes"]) {
					add("logical_change_result", l["result"])
					add("logical_change_reason", l["reason"])
				}
			}
		}
	}
	return got
}

// goldenRun は、golden の1節。場面を一つのコマンドで実行した記録である。
type goldenRun struct {
	args     []string
	exitCode string
	stdout   string
	stderr   string
	// requests は、stub が受けた要求の行を届いた順に持つ。
	requests []string
}

// goldenRunHeader は、golden の1節の見出しの行。
var goldenRunHeader = regexp.MustCompile(`(?m)^=== reco (.+) ===\n`)

// goldenRuns は、golden の name を節に分けて返す。節の並びが characterizationRuns と違えば、検査が黙って別の実行を読まないよう止める。
func goldenRuns(t *testing.T, name string) []goldenRun {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(characterizationDir, name+".golden"))
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	src := string(data)
	headers := goldenRunHeader.FindAllStringSubmatchIndex(src, -1)
	if len(headers) != len(characterizationRuns) {
		t.Fatalf("got %d runs in %s.golden, want %d", len(headers), name, len(characterizationRuns))
	}
	runs := make([]goldenRun, len(headers))
	for i, h := range headers {
		args := src[h[2]:h[3]]
		if args != strings.Join(characterizationRuns[i], " ") {
			t.Fatalf("got run %q at %d in %s.golden, want %q", args, i, name, strings.Join(characterizationRuns[i], " "))
		}
		end := len(src)
		if i+1 < len(headers) {
			end = headers[i+1][0]
		}
		runs[i] = readGoldenRun(characterizationRuns[i], src[h[1]:end])
	}
	return runs
}

// readGoldenRun は、args で実行した golden の1節の、見出しの行より後ろの body を読む。
func readGoldenRun(args []string, body string) goldenRun {
	exitLine, rest, _ := strings.Cut(body, "\n--- stdout ---\n")
	stdout, rest, _ := strings.Cut(rest, "--- stderr ---\n")
	stderr, requests, _ := strings.Cut(rest, "--- requests ---\n")
	return goldenRun{
		args: args, exitCode: strings.TrimPrefix(exitLine, "exit code: "), stdout: stdout, stderr: stderr,
		requests: strings.Split(strings.TrimSuffix(requests, "\n"), "\n"),
	}
}

// isJSON は、run が --format json で実行した節かを返す。
func (r goldenRun) isJSON() bool {
	return slices.Contains(r.args, "json")
}

// result は、--format json で実行した節の stdout を JSON として読んで返す。
func (r goldenRun) result(t *testing.T) map[string]any {
	t.Helper()
	var result map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &result); err != nil {
		t.Fatalf("decode the JSON output of reco %s: %v", strings.Join(r.args, " "), err)
	}
	return result
}

// updates は、要求の行のうち、読み取りでない要求の行を返す。
func (r goldenRun) updates() []string {
	var got []string
	for _, line := range r.requests {
		if line != "" && !strings.HasPrefix(line, http.MethodGet+" ") {
			got = append(got, line)
		}
	}
	return got
}

// goldenJSONResults は、golden の name から、--format json で実行した節の stdout を JSON として読んで返す。
func goldenJSONResults(t *testing.T, name string) []map[string]any {
	t.Helper()
	var results []map[string]any
	for _, run := range goldenRuns(t, name) {
		if run.isJSON() {
			results = append(results, run.result(t))
		}
	}
	return results
}

// objects は、JSON の配列 v の要素のうちオブジェクトを返す。配列でなければ nil を返す。
func objects(v any) []map[string]any {
	elements, _ := v.([]any)
	var got []map[string]any
	for _, e := range elements {
		if o, ok := e.(map[string]any); ok {
			got = append(got, o)
		}
	}
	return got
}

// schemaEnumeration は、JSON Schema の $defs の下の path にある列挙の値を返す。
func schemaEnumeration(t *testing.T, defs map[string]any, path []string) []string {
	t.Helper()
	var node any = defs
	for _, p := range path {
		switch n := node.(type) {
		case map[string]any:
			node = n[p]
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i >= len(n) {
				t.Fatalf("got no element %q in the schema path %v", p, path)
			}
			node = n[i]
		}
	}
	object, _ := node.(map[string]any)
	values, _ := object["enum"].([]any)
	if len(values) == 0 {
		t.Fatalf("got no enumeration at the schema path %v", path)
	}
	var got []string
	for _, v := range values {
		s, _ := v.(string)
		got = append(got, s)
	}
	return got
}
