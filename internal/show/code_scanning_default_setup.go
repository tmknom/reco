package show

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// writeCodeScanningDefaultSetup は security.code_scanning_default_setup を書く。
// 状態は値の行で示す。解析する言語、Query suite、Threat model は宣言を受け付けないため、未知のキーとして読ませないよう、案内の行に続けて YAML のコメントにする。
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
		panic(fmt.Sprintf("show: undefined unavailable reason %d for languages", int(c.Languages.UnavailableReason())))
	}
	b.WriteString("        # reco does not accept these CodeQL default setup settings in the configuration file yet\n")
	writeDefaultSetupLanguages(b, languages)
	b.WriteString(defaultSetupEnumLine("query_suite", c.QuerySuite))
	b.WriteString(defaultSetupEnumLine("threat_model", c.ThreatModel))
}

// writeUnavailableDefaultSetupState は、状態が観測不能のときの行を書く。
// state は code_scanning_default_setup の唯一のキーのため、値のないマッピングを残さないようマッピングごとコメントにする。
// 観測が作らない理由は、別の文言で黙って示さないよう不変条件の破れとして panic する。
func writeUnavailableDefaultSetupState(b *strings.Builder, reason github.UnavailableReason) {
	b.WriteString("      # code_scanning_default_setup:\n")
	if reason == github.UnavailablePrivateRepository {
		b.WriteString("      #   state: unavailable (the repository is private)\n")
		return
	}
	requireUnknownValue("code_scanning_default_setup.state", reason)
	b.WriteString("      #   state: " + unknownValueText + "\n")
}

// writeDefaultSetupLanguages は languages を書く。
// 言語は GitHub が返した reco の検証していない文字列のため、quote で一行にし、改行を含む値がコメントの外に出ないようにする。
func writeDefaultSetupLanguages(b *strings.Builder, languages []string) {
	if len(languages) == 0 {
		b.WriteString("        # languages: []\n")
		return
	}
	b.WriteString("        # languages:\n")
	for _, language := range languages {
		fmt.Fprintf(b, "        #   - %s\n", quote(language))
	}
}

// defaultSetupEnumLine は、構成済みの Default setup の列挙の項目 key の行を返す。知らない値のときは値の位置に理由を示す。
func defaultSetupEnumLine[T ~string](key string, o github.SettingObservation[T]) string {
	if v, ok := o.Value(); ok {
		return fmt.Sprintf("        # %s: %s\n", key, v)
	}
	requireUnknownValue("code_scanning_default_setup."+key, o.UnavailableReason())
	return "        # " + key + ": " + unknownValueText + "\n"
}
