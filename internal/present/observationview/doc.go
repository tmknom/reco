// Package observationview は、観測結果を、show の YAML と JSON と、設定の識別と設定の値と観測結果の JSON の表現にする。
//
// JSON の出力用の型は、使う側が要素の型に埋め込んで並べる (例：struct{ Identifier; Observation })。
// MarshalJSON を持たせないのは、埋め込むとフィールドを並べられず、内側の json.Marshal が HTML 向けのエスケープをするため。
package observationview
