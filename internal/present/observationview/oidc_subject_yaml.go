package observationview

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// writeOIDCSubject は actions.oidc_subject を設定宣言と同じ構造で書く。
// key は quote で一行にし、改行を含む key が YAML の構造を変えないようにする。
// 値が返らなかったときは、設定のない空のマッピングを残さないよう、設定グループを一行のコメントにする。
func writeOIDCSubject(b *strings.Builder, observed observation.Result) {
	customization := observation.Convert(repositorySetting(observed, setting.OIDCSubject), setting.Value.OIDCSubjectCustomization)
	c, ok := customization.Value()
	if !ok {
		requireNotReturned(setting.OIDCSubject, customization.UnavailableReason())
		b.WriteString(commentedKeyLine("      ", setting.OIDCSubject, notReturnedText))
		return
	}
	b.WriteString(mappingLine("      ", setting.OIDCSubject.DeclaredKeyName()))
	fmt.Fprintf(b, "        use_default: %t\n", c.UseDefault)
	if !c.UseDefault {
		writeIncludeClaimKeys(b, c.IncludeClaimKeys)
	}
	fmt.Fprintf(b, "        %s: %t\n", string(setting.OIDCSubjectUseImmutableSubject), *c.UseImmutableSubject)
}

// writeIncludeClaimKeys は include_claim_keys を、空なら [] で、そうでなければ観測した順に一行に一つずつ書く。
func writeIncludeClaimKeys(b *strings.Builder, keys []string) {
	if len(keys) == 0 {
		b.WriteString("        include_claim_keys: []\n")
		return
	}
	b.WriteString("        include_claim_keys:\n")
	for _, key := range keys {
		fmt.Fprintf(b, "          - %s\n", quote(key))
	}
}
