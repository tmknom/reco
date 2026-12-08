package observationview

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// writeRepositoryVariables は actions.variables を書く。
func writeRepositoryVariables(b *strings.Builder, observed observation.Result) {
	v := observed.RepositoryVariables()
	if len(v.Existing) == 0 {
		b.WriteString(commentedKeyLine("      ", setting.RepositoryVariable, "none"))
		return
	}
	writeVariableLines(b, "      ", setting.RepositoryVariable, v)
}

// writeEnvironmentVariables は environments[].variables を書く。
func writeEnvironmentVariables(b *strings.Builder, v observation.Variables) {
	if len(v.Existing) == 0 {
		b.WriteString(commentedKeyLine("        ", setting.EnvironmentVariable, "none"))
		return
	}
	writeVariableLines(b, "        ", setting.EnvironmentVariable, v)
}

// writeVariableLines は、変数の種類 key を宣言するキーと、変数ごとの name と value の行を、各行の先頭に prefix を付けて書く。
func writeVariableLines(b *strings.Builder, prefix string, key setting.Key, v observation.Variables) {
	b.WriteString(mappingLine(prefix, key.DeclaredKeyName()))
	for _, variable := range v.Existing {
		fmt.Fprintf(b, "%s  - name: %s\n%s    value: %s\n", prefix, quote(variable.Name), prefix, quote(variable.Value))
	}
}
