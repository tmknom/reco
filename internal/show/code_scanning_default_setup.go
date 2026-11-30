package show

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// writeCodeScanningDefaultSetup は security.code_scanning_default_setup を書く。
// 状態と、構成済みのときの解析する言語、Query suite、Threat model を値の行で示す。
func writeCodeScanningDefaultSetup(b *strings.Builder, c github.CodeScanningDefaultSetup) {
	state, ok := c.State.Value()
	if !ok {
		writeUnavailableDefaultSetupState(b, c.State.UnavailableReason())
		return
	}
	b.WriteString("      code_scanning_default_setup:\n")
	fmt.Fprintf(b, "        state: %s\n", state)
	if state == setting.CodeScanningDefaultSetupNotConfigured {
		return
	}
	languages, ok := c.Languages.Value()
	if !ok {
		// 構成済みと観測したとき、観測は言語を必ず観測値にする
		invariant.Violated[struct{}]("show: undefined unavailable reason %d for languages", int(c.Languages.UnavailableReason()))
	}
	writeDefaultSetupLanguages(b, languages)
	b.WriteString(defaultSetupEnumLine("query_suite", c.QuerySuite))
	b.WriteString(defaultSetupEnumLine("threat_model", c.ThreatModel))
}

// writeUnavailableDefaultSetupState は、状態が観測不能のときの行を書く。
// このとき示すキーは state だけになるため、値のないマッピングを残さないようマッピングごとコメントにする。
// 観測が作らない理由は、別の文言で黙って示さないよう止まる。
func writeUnavailableDefaultSetupState(b *strings.Builder, reason github.UnavailableReason) {
	b.WriteString("      # code_scanning_default_setup:\n")
	if reason == github.UnavailablePrivateRepository {
		fmt.Fprintf(b, "      #   state: %s\n", privateRepositoryText)
		return
	}
	requireUnknownValue("code_scanning_default_setup.state", reason)
	b.WriteString("      #   state: " + unknownValueText + "\n")
}

// writeDefaultSetupLanguages は languages を書く。
// 言語は GitHub が返した reco の検証していない文字列のため、quote で一行にし、改行を含む値が別の行として読まれないようにする。
// 空の一覧は、構成の検証の実行の途中と言語のない構成とを取得で区別できず、宣言も受け付けないため、どちらであり得るかを行末に添える (Security の設計の観測)。
func writeDefaultSetupLanguages(b *strings.Builder, languages []string) {
	if len(languages) == 0 {
		b.WriteString("        languages: [] # none until the default setup run finishes, or none configured\n")
		return
	}
	b.WriteString("        languages:\n")
	for _, language := range languages {
		fmt.Fprintf(b, "          - %s\n", quote(language))
	}
}

// defaultSetupEnumLine は、構成済みの Default setup の列挙の項目 key の行を返す。知らない値のときはその行だけをコメントにし、値の位置に理由を示す。
func defaultSetupEnumLine[T ~string](key string, o github.SettingObservation[T]) string {
	if v, ok := o.Value(); ok {
		return fmt.Sprintf("        %s: %s\n", key, v)
	}
	requireUnknownValue("code_scanning_default_setup."+key, o.UnavailableReason())
	return "        # " + key + ": " + unknownValueText + "\n"
}
