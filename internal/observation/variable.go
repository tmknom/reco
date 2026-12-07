package observation

import "github.com/tmknom/reco/internal/setting"

// Variables は、変数の一覧の全ページを読めた観測で確認できた、属する先に存在するすべての Variable である。
type Variables struct {
	// Existing は GitHub が返した順のまま持つ。
	Existing []Variable
}

// Variable は、存在すると確かめた一つの Variable の観測結果である。
type Variable struct {
	// Name は GitHub が返した綴りのまま持つ。
	Name string
	// Value は GitHub が返したとおりに持つ。
	Value string
}

// Lookup は、名前 name の Variable の観測結果を、一覧の全体と突き合わせて返す。
// 一覧は全ページを読めているため、名前のない Variable は存在しないと確かめたことになる。
func (v Variables) Lookup(name setting.VariableName) SettingObservation[setting.Value] {
	for _, variable := range v.Existing {
		if name.Matches(variable.Name) {
			return Observed(setting.VariableValue(variable.Value))
		}
	}
	return Observed(setting.Absent())
}
