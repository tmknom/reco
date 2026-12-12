package setting

import (
	"slices"
)

// CodeScanningDefaultSetupState は、CodeQL Default setup の状態が取り得る値。値は GitHub REST API の文字列で、表示にもそのまま使う。
type CodeScanningDefaultSetupState string

const (
	CodeScanningDefaultSetupConfigured    CodeScanningDefaultSetupState = "configured"
	CodeScanningDefaultSetupNotConfigured CodeScanningDefaultSetupState = "not-configured"
)

// CodeScanningQuerySuite は、構成済みの CodeQL Default setup の Query suite が取り得る値。値は GitHub REST API の文字列で、表示にもそのまま使う。
type CodeScanningQuerySuite string

const (
	CodeScanningQuerySuiteDefault  CodeScanningQuerySuite = "default"
	CodeScanningQuerySuiteExtended CodeScanningQuerySuite = "extended"
)

// CodeScanningThreatModel は、構成済みの CodeQL Default setup の Threat model が取り得る値。値は GitHub REST API の文字列で、表示にもそのまま使う。
type CodeScanningThreatModel string

const (
	CodeScanningThreatModelRemote         CodeScanningThreatModel = "remote"
	CodeScanningThreatModelRemoteAndLocal CodeScanningThreatModel = "remote_and_local"
)

// CodeScanningDefaultSetupStates は、CodeQL Default setup の状態が取り得る値のすべてを、定数の宣言の並びで返す。
func CodeScanningDefaultSetupStates() []CodeScanningDefaultSetupState {
	return []CodeScanningDefaultSetupState{CodeScanningDefaultSetupConfigured, CodeScanningDefaultSetupNotConfigured}
}

// ParseCodeScanningDefaultSetupState は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseCodeScanningDefaultSetupState(s string) (CodeScanningDefaultSetupState, bool) {
	return parseEnumeration(s, CodeScanningDefaultSetupStates())
}

// CodeScanningQuerySuites は、CodeQL Default setup の Query suite が取り得る値のすべてを、定数の宣言の並びで返す。
func CodeScanningQuerySuites() []CodeScanningQuerySuite {
	return []CodeScanningQuerySuite{CodeScanningQuerySuiteDefault, CodeScanningQuerySuiteExtended}
}

// ParseCodeScanningQuerySuite は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseCodeScanningQuerySuite(s string) (CodeScanningQuerySuite, bool) {
	return parseEnumeration(s, CodeScanningQuerySuites())
}

// CodeScanningThreatModels は、CodeQL Default setup の Threat model が取り得る値のすべてを、定数の宣言の並びで返す。
func CodeScanningThreatModels() []CodeScanningThreatModel {
	return []CodeScanningThreatModel{CodeScanningThreatModelRemote, CodeScanningThreatModelRemoteAndLocal}
}

// ParseCodeScanningThreatModel は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseCodeScanningThreatModel(s string) (CodeScanningThreatModel, bool) {
	return parseEnumeration(s, CodeScanningThreatModels())
}

// languageSet は、解析する言語の順序と重複を値の違いにしないため、引数を書き換えずに写しを整列して重複を除く。
// 言語の集合は解析の対象を決め、GitHub が言語を返す順序はその範囲を変えない (Security の設計の設定と管理の単位)。
func languageSet(languages []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(languages)))
}
