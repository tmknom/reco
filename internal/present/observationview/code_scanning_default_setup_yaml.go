package observationview

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// writeCodeScanningDefaultSetup は security.code_scanning_default_setup を書く。
// 状態と、構成済みのときの解析する言語、Query suite、Threat model を値の行で示す。
func writeCodeScanningDefaultSetup(b *strings.Builder, observed observation.Result) {
	stateObservation := observation.Convert(repositorySetting(observed, setting.DefaultSetupState), setting.Value.CodeScanningDefaultSetupState)
	state, ok := stateObservation.Value()
	if !ok {
		writeUnavailableDefaultSetupState(b, stateObservation.UnavailableReason())
		return
	}
	b.WriteString(mappingLine("      ", setting.DefaultSetupMappingKey))
	b.WriteString(keyLine("        ", setting.DefaultSetupState, string(state)))
	if state == setting.CodeScanningDefaultSetupNotConfigured {
		return
	}
	writeDefaultSetupLanguages(b, observation.Convert(repositorySetting(observed, setting.DefaultSetupLanguages), setting.Value.CodeScanningLanguages))
	b.WriteString(defaultSetupEnumLine(setting.DefaultSetupQuerySuite, observation.Convert(repositorySetting(observed, setting.DefaultSetupQuerySuite), setting.Value.CodeScanningQuerySuite)))
	b.WriteString(defaultSetupEnumLine(setting.DefaultSetupThreatModel, observation.Convert(repositorySetting(observed, setting.DefaultSetupThreatModel), setting.Value.CodeScanningThreatModel)))
}

// writeUnavailableDefaultSetupState は、状態が観測不能のときの行を書く。
// このとき示すキーは state だけになるため、値のないマッピングを残さないようマッピングごとコメントにする。
// 観測が作らない理由は、別の文言で黙って示さないよう止まる。
func writeUnavailableDefaultSetupState(b *strings.Builder, reason observation.UnavailableReason) {
	b.WriteString(mappingLine("      # ", setting.DefaultSetupMappingKey))
	if reason == observation.RepositoryVisibility(repository.VisibilityPrivate) {
		b.WriteString(keyLine("      #   ", setting.DefaultSetupState, privateRepositoryText))
		return
	}
	b.WriteString(keyLine("      #   ", setting.DefaultSetupState, unknownOrNotReturnedText(setting.DefaultSetupState, reason)))
}

// writeDefaultSetupLanguages は、構成済みの Default setup の languages を書く。値が返らなかったときは、その行だけをコメントにする。
// 言語は GitHub が返した reco の検証していない文字列のため、quote で一行にし、改行を含む値が別の行として読まれないようにする。
// 空の一覧は、構成の検証の実行の途中と言語のない構成とを取得で区別できず、宣言も受け付けないため、どちらであり得るかを行末に添える (Security の設計の観測)。
func writeDefaultSetupLanguages(b *strings.Builder, o observation.SettingObservation[[]string]) {
	languages, ok := o.Value()
	if !ok {
		requireNotReturned(setting.DefaultSetupLanguages, o.UnavailableReason())
		b.WriteString(commentedKeyLine("        ", setting.DefaultSetupLanguages, notReturnedText))
		return
	}
	if len(languages) == 0 {
		b.WriteString(keyLine("        ", setting.DefaultSetupLanguages, "[] # none until the default setup run finishes, or none configured"))
		return
	}
	b.WriteString(mappingLine("        ", setting.DefaultSetupLanguages.DeclaredKeyName()))
	for _, language := range languages {
		fmt.Fprintf(b, "          - %s\n", quote(language))
	}
}

// defaultSetupEnumLine は、構成済みの Default setup の列挙の項目 key の行を返す。知らない値か返らなかったときはその行だけをコメントにし、値の位置に理由を示す。
func defaultSetupEnumLine[T ~string](key setting.Key, o observation.SettingObservation[T]) string {
	if v, ok := o.Value(); ok {
		return keyLine("        ", key, string(v))
	}
	return commentedKeyLine("        ", key, unknownOrNotReturnedText(key, o.UnavailableReason()))
}
