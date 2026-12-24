// Package e2e は、利用者の入口から要求を確かめる受け入れテストを置く。
package e2e

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tmknom/reco/cmd"
	"github.com/tmknom/reco/internal/githubtest"
)

const token = "token-of-acceptance-test"

// writeDeclaration は、設定宣言を既定のパスに置いた作業ディレクトリを返す。
func writeDeclaration(t *testing.T, declaration string) string {
	t.Helper()
	workDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(workDir, "reco.yaml"), []byte(declaration), 0o600); err != nil {
		t.Fatalf("write declaration: %v", err)
	}
	return workDir
}

// environment は、端末から workDir で実行する利用者の実行環境を返す。
// stderr は、失敗したテストの原因を読めるようにテストのログへ流す。
func environment(t *testing.T, workDir string, stdin io.Reader) cmd.Environment {
	return cmd.Environment{
		Stdout:          io.Discard,
		Stderr:          testLog{t},
		Stdin:           stdin,
		StdinIsTerminal: true,
		WorkDir:         workDir,
		Getenv: func(name string) string {
			if name == "GH_TOKEN" {
				return token
			}
			return ""
		},
	}
}

// トークンは environment が環境変数で渡すため、GitHub CLI からは得られないものとする。
func dependencies(server *githubtest.Server) cmd.Dependencies {
	return cmd.Dependencies{
		After: func(time.Duration) <-chan time.Time {
			elapsed := make(chan time.Time, 1)
			elapsed <- time.Time{}
			return elapsed
		},
		GitHubBaseURL: server.URL(),
		GitHubCLIToken: func(context.Context) (string, error) {
			return "", os.ErrNotExist
		},
	}
}
