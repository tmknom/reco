package cmd

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/tmknom/reco/internal/present/progressview"
)

// noProgressFlag は --no-progress の値。
// 定義と書き手の組み立てをここに閉じ、進行ログを表示するかどうかを、コマンドごとに別々に判定させない。
type noProgressFlag struct {
	suppressed bool
}

func (f *noProgressFlag) register(c *cobra.Command) {
	c.Flags().BoolVar(&f.suppressed, "no-progress", false, "do not write the progress log to stderr")
}

func (f *noProgressFlag) writer(stderr io.Writer) progressview.Writer {
	if f.suppressed {
		return progressview.Writer{}
	}
	return progressview.New(stderr)
}
