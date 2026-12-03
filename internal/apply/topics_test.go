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

// putTopics は、Topics の置き換えの要求。
const putTopics = "PUT /repos/owner/repo/topics"

// topicsRepository は、Topics の観測値だけを指定した、admin のアクセスを持つ公開のリポジトリの取得の正常応答。
func topicsRepository(topics ...string) response {
	return okRepositoryBody(githubtest.RepositoryBody{ID: 1, AllowMergeCommit: true, Topics: topics})
}

// okTopicsUpdate は、Topics の置き換えの正常応答。本文の names は更新の契約の確認にだけ使い、値は比べない。
func okTopicsUpdate() response {
	return response{status: http.StatusOK, body: `{"names":[]}`}
}

//trace:checks FR-010 FR-011 FR-012 FR-013 INV-001 INV-004
func TestRun_Topics(t *testing.T) {
	t.Run("topics are replaced by sending the whole declared set and complete when GitHub returns them reordered", func(t *testing.T) {
		source := "repositories:\n  - name: owner/repo\n    general:\n      topics: [yaml, go]\n"
		out, shown, server, err := runApproved(t, source, &delayRecorder{},
			[]response{topicsRepository("cli", "go")},
			[]response{topicsRepository("cli", "go"), okTopicsUpdate(), topicsRepository("go", "yaml")})
		if err != nil {
			t.Fatalf("Run() error = %v\n%s", err, out.String())
		}
		if want := []string{getRepository, getRepository, putTopics, getRepository}; !slices.Equal(server.RequestLines(), want) {
			t.Fatalf("requests = %v, want %v", server.RequestLines(), want)
		}
		if got, want := server.Bodies()[2], map[string]any{"names": []any{"yaml", "go"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("PUT body = %v, want %v", got, want)
		}
		if !strings.Contains(shown, `Topics to remove: ["cli"]`) || !strings.Contains(shown, `Topics to add: ["yaml"]`) {
			t.Errorf("shown before approval = %q, want the names to remove and add", shown)
		}
		if !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("Out = %q, want the repository completed", out.String())
		}
	})

	// 全体を置き換えるため、承認のあとに足された名前を、承認していないまま外さない
	t.Run("topics changed since approval are not replaced", func(t *testing.T) {
		source := "repositories:\n  - name: owner/repo\n    general:\n      topics: [go]\n"
		out, _, server, err := runApproved(t, source, &delayRecorder{},
			[]response{topicsRepository("cli")},
			[]response{topicsRepository("cli", "added-after-approval")})
		if err == nil {
			t.Fatal("Run() error = nil, want the precondition failure")
		}
		if want := []string{getRepository, getRepository}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v without the PUT", server.RequestLines(), want)
		}
		if !strings.Contains(out.String(), "Precondition: general.topics changed since approval") {
			t.Errorf("Out = %q, want the changed topics", out.String())
		}
	})

	// Topics の観測は General と同じ取得から読み、実行順は YAML 設定仕様の表の並びで、Topics は説明より後に並ぶ
	t.Run("topics and description are separate changes run in the table order with the update interval", func(t *testing.T) {
		delays := &delayRecorder{}
		source := "repositories:\n  - name: owner/repo\n    general:\n      topics: [go]\n      description: reco\n"
		before := okRepositoryBody(githubtest.RepositoryBody{ID: 1, AllowMergeCommit: true, Description: "old"})
		described := okRepositoryBody(githubtest.RepositoryBody{ID: 1, AllowMergeCommit: true, Description: "reco"})
		updated := okRepositoryBody(githubtest.RepositoryBody{ID: 1, AllowMergeCommit: true, Description: "reco", Topics: []string{"go"}})
		out, _, server, err := runApproved(t, source, delays,
			[]response{before},
			[]response{before, described, described},
			[]response{described, okTopicsUpdate(), updated})
		if err != nil {
			t.Fatalf("Run() error = %v\n%s", err, out.String())
		}
		want := []string{getRepository, getRepository, patchRepository, getRepository, getRepository, putTopics, getRepository}
		if !slices.Equal(server.RequestLines(), want) {
			t.Fatalf("requests = %v, want %v", server.RequestLines(), want)
		}
		bodies := server.Bodies()
		if got, want := []map[string]any{bodies[2], bodies[5]}, []map[string]any{{"description": "reco"}, {"names": []any{"go"}}}; !reflect.DeepEqual(got, want) {
			t.Errorf("update bodies = %v, want %v", got, want)
		}
		if wantDelays := []time.Duration{time.Second}; !slices.Equal(delays.delays, wantDelays) {
			t.Errorf("delays = %v, want %v", delays.delays, wantDelays)
		}
		if !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("Out = %q, want the repository completed", out.String())
		}
	})
}
