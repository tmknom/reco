package github

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
)

// observeEnvironmentSecrets は、name の Environment の Environment Secret の一覧の全ページを読む。
// 一覧にあった Environment の 404 は、二つの要求のあいだになくなった可能性があるため、Secret がないことにせず error として返す。
// パスに組み込めない名前の Environment は、要求を送らずに失敗する。
// 失敗の文言に Environment の名前を入れるのは、どの Environment で失敗したかを示す対象の識別子で、秘密情報ではないため。%q で制御文字をエスケープする。
func (c *Client) observeEnvironmentSecrets(ctx context.Context, reference repository.Reference, name string) (observation.EnvironmentSecrets, error) {
	environment, ok := c.environmentURL(reference, name)
	if !ok {
		return observation.EnvironmentSecrets{}, fmt.Errorf("secrets of environment %q: %w: the name cannot be sent as a path element", name, observation.ErrUnexpectedResponse)
	}
	items, err := c.listAll(ctx, environmentSecretsURL(environment), listPaging{itemsField: "secrets", perPage: listPerPage, maxPageBytes: maxResponseBytes, maxPages: maxListPages})
	if err != nil {
		return observation.EnvironmentSecrets{}, fmt.Errorf("secrets of environment %q: %w", name, err)
	}
	existing := make([]observation.EnvironmentSecret, len(items))
	seen := make(map[string]struct{}, len(items))
	for i, item := range items {
		existing[i], err = decodeEnvironmentSecret(item)
		if err != nil {
			return observation.EnvironmentSecrets{}, fmt.Errorf("secrets of environment %q: %w", name, err)
		}
		// GitHub は Secret の名前を大文字にして保存し、大文字小文字を区別せずに比べるため、二つ並ぶと計画時と承認後の一覧を突き合わせられない
		key := simpleFoldKey(existing[i].Name)
		if _, duplicate := seen[key]; duplicate {
			return observation.EnvironmentSecrets{}, fmt.Errorf("secrets of environment %q: %w: duplicate secret name %q", name, observation.ErrUnexpectedResponse, existing[i].Name)
		}
		seen[key] = struct{}{}
	}
	return observation.EnvironmentSecrets{Existing: existing}, nil
}

// environmentSecretPayload は欠落と null を検出するため、各フィールドをポインタで受ける。
type environmentSecretPayload struct {
	Name      *string `json:"name"`
	UpdatedAt *string `json:"updated_at"`
}

// decodeEnvironmentSecret は Environment Secret の一覧の要素を観測値に変換する。値のフィールドは GitHub が返さないため求めない。
// updated_at の欠落と空文字列を受け付けない。承認のあとに登録し直されたことを、変わらない値と比べて見落とすため。
func decodeEnvironmentSecret(data json.RawMessage) (observation.EnvironmentSecret, error) {
	p, fields, err := decodePayload[environmentSecretPayload](data)
	if err != nil {
		return observation.EnvironmentSecret{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "", required("name", p.Name), required("updated_at", p.UpdatedAt)); err != nil {
		return observation.EnvironmentSecret{}, err
	}
	if *p.Name == "" {
		return observation.EnvironmentSecret{}, fmt.Errorf("%w: unsupported value: name", observation.ErrUnexpectedResponse)
	}
	if *p.UpdatedAt == "" {
		return observation.EnvironmentSecret{}, fmt.Errorf("%w: unsupported value: updated_at", observation.ErrUnexpectedResponse)
	}
	return observation.EnvironmentSecret{Name: *p.Name, UpdatedAt: *p.UpdatedAt}, nil
}
