package github

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// unreadElements は、要素の集合を値とする設定（担当者の集合、個別パターン）で、読めなかった要素の理由を集め、設定の観測不能の理由を一つに決める。
// 知らない値の要素があれば値が知らない値であること、なければ値が返らなかったことにする。
// 知らない値は確かな事実で、要素の並びで理由を変えないため（ドメインモデルの現在状態・観測結果・観測失敗）。
type unreadElements struct {
	unknownValue bool
	notReturned  bool
}

// deploymentPatternWithID は、読めた一つの個別パターンと、GitHub がそれに付けた ID の組。
type deploymentPatternWithID struct {
	pattern setting.DeploymentPattern
	id      observation.DeploymentPatternID
}

// environmentPayload は欠落と null を検出するため、取得契約が必須とする項目をポインタで受ける。
// 公式の仕様が省略を許す項目は、欠落と null を区別するため json.RawMessage で受ける。deployment_branch_policy は null が all を表す。
type environmentPayload struct {
	ID                     *int64          `json:"id"`
	Name                   *string         `json:"name"`
	CanAdminsBypass        *bool           `json:"can_admins_bypass"`
	ProtectionRules        json.RawMessage `json:"protection_rules"`
	DeploymentBranchPolicy json.RawMessage `json:"deployment_branch_policy"`
}

// decodeEnvironment は Environment の一覧の要素を観測結果に変換する。個別パターンは別の要求で読むため、持たない状態で返す。
// 必須の項目が一つでも欠ければ、既定値で補わず契約外の応答とする。
// deployment_branch_policy と protection_rules の欠落は、そのフィールドから読む設定だけを、値が返らなかったことを理由とする観測不能にする。
func decodeEnvironment(data json.RawMessage) (observation.Environment, error) {
	p, fields, err := decodePayload[environmentPayload](data)
	if err != nil {
		return observation.Environment{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "", required("id", p.ID), required("name", p.Name), required("can_admins_bypass", p.CanAdminsBypass)); err != nil {
		return observation.Environment{}, err
	}
	if *p.Name == "" {
		return observation.Environment{}, fmt.Errorf("%w: unsupported value: name", observation.ErrUnexpectedResponse)
	}
	mode, err := decodeDeploymentBranchPolicyMode(p.DeploymentBranchPolicy)
	if err != nil {
		return observation.Environment{}, err
	}
	protection, uninterpreted, err := decodeEnvironmentProtection(p.ProtectionRules, *p.CanAdminsBypass)
	if err != nil {
		return observation.Environment{}, err
	}
	return observation.Environment{
		ID:                           observation.EnvironmentID(*p.ID),
		Name:                         *p.Name,
		DeploymentBranchPolicyMode:   mode,
		Protection:                   protection,
		UninterpretedProtectionRules: uninterpreted,
	}, nil
}

// deploymentBranchPolicyPayload は欠落と null を検出するため、各フィールドをポインタで受ける。
type deploymentBranchPolicyPayload struct {
	ProtectedBranches    *bool `json:"protected_branches"`
	CustomBranchPolicies *bool `json:"custom_branch_policies"`
}

// decodeDeploymentBranchPolicyMode は deployment_branch_policy の値から、デプロイ元制限の方式の観測結果を決める。
// 欠落は値が返らなかったことを理由とする観測不能にし、null は all と読む。
// 両方が同じ値の組は GitHub が更新で受け付けないため、契約外の応答とする。
func decodeDeploymentBranchPolicyMode(raw json.RawMessage) (observation.SettingObservation[setting.DeploymentBranchPolicyMode], error) {
	if raw == nil {
		return observation.Unavailable[setting.DeploymentBranchPolicyMode](observation.UnverifiableNotReturned), nil
	}
	mode, err := decodeReturnedDeploymentBranchPolicyMode(raw)
	if err != nil {
		return observation.SettingObservation[setting.DeploymentBranchPolicyMode]{}, err
	}
	return observation.Observed(mode), nil
}

// decodeReturnedDeploymentBranchPolicyMode は、返った deployment_branch_policy の値から方式を決める。
func decodeReturnedDeploymentBranchPolicyMode(raw json.RawMessage) (setting.DeploymentBranchPolicyMode, error) {
	if string(raw) == "null" {
		return setting.DeploymentBranchPolicyAll, nil
	}
	p, fields, err := decodePayload[deploymentBranchPolicyPayload](raw)
	if err != nil {
		return "", fmt.Errorf("%w: deployment_branch_policy: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "deployment_branch_policy.",
		required("protected_branches", p.ProtectedBranches), required("custom_branch_policies", p.CustomBranchPolicies),
	); err != nil {
		return "", err
	}
	switch {
	case *p.ProtectedBranches && !*p.CustomBranchPolicies:
		return setting.DeploymentBranchPolicyProtectedBranches, nil
	case !*p.ProtectedBranches && *p.CustomBranchPolicies:
		return setting.DeploymentBranchPolicySelected, nil
	}
	return "", fmt.Errorf("%w: unsupported value: deployment_branch_policy", observation.ErrUnexpectedResponse)
}

// protectionRulePayload は欠落と null を検出するため、type をポインタで受け、公式の仕様が省略を許す値を json.RawMessage で受ける。
// 保護ルールの種類ごとに持つフィールドが違うため、すべてを一つの型で受ける。
type protectionRulePayload struct {
	Type              *string         `json:"type"`
	WaitTimer         json.RawMessage `json:"wait_timer"`
	PreventSelfReview json.RawMessage `json:"prevent_self_review"`
	Reviewers         json.RawMessage `json:"reviewers"`
}

// reviewerPayload は、担当者の要素の項目を、欠落と null を区別するため json.RawMessage で受ける。
// reviewer の形は担当者の種類で決まるため、type を読むまで reviewer を解釈しない。
type reviewerPayload struct {
	Type     json.RawMessage `json:"type"`
	Reviewer json.RawMessage `json:"reviewer"`
}

// reviewerAccountPayload は、種類が利用者かチームの担当者の reviewer。id は公式のスキーマが必須とするため、欠落と null を区別するよう json.RawMessage で受ける。
type reviewerAccountPayload struct {
	ID    json.RawMessage `json:"id"`
	Login *string         `json:"login"`
}

// decodeEnvironmentProtection は保護ルールの一覧 raw を、保護設定と、解釈しなかった保護ルールに変換する。
// 一覧が返らなければ、一覧から読む担当者の集合、自己承認の禁止、待機時間を、値が返らなかったことを理由とする観測不能にする。
// wait_timer と required_reviewers は、値が欠けていても、同じ種類が二つあれば契約外の応答とする。
// branch_policy はデプロイ元制限として deployment_branch_policy から読むため、読み飛ばす。
// それ以外の種類も保護設定には読まず、type だけを解釈しなかったものとして応答の順に、同じ type は一つだけ返す。
// GitHub が保護ルールの種類を足しても観測を失敗させず、削除がその保護ルールも消すことを示せないと判定できるようにするため。
// wait_timer の保護ルールがなければ待機時間を 0 とする。GitHub は 0 を保存せず、保護ルールをなくして表すため。
// wait_timer の保護ルールに wait_timer がなければ、待機時間だけを値が返らなかったことを理由とする観測不能にする。
// required_reviewers の保護ルールがなければ、担当者の集合を空集合の観測値、自己承認の禁止を偽とする。
// GitHub は担当者をすべて外すと保護ルールごと値をなくし、担当者だけを設定し直すと自己承認の禁止を偽で作るため。
// 担当者のいない保護ルールは、自己承認の禁止を偽とみなさず保護ルールが持つ値にする。GitHub はこの保護ルールに真を残し、担当者を戻すと真のまま戻すため。
func decodeEnvironmentProtection(raw json.RawMessage, canAdminsBypass bool) (observation.EnvironmentProtection, []observation.UninterpretedPart, error) {
	rules, returned, err := optionalValue[[]json.RawMessage]("protection_rules", raw)
	if err != nil {
		return observation.EnvironmentProtection{}, nil, err
	}
	if !returned {
		return observation.EnvironmentProtection{
			WaitTimer:         observation.Unavailable[int](observation.UnverifiableNotReturned),
			ReviewerSet:       observation.Unavailable[setting.ReviewerSet](observation.UnverifiableNotReturned),
			PreventSelfReview: observation.Unavailable[bool](observation.UnverifiableNotReturned),
			AdminBypass:       canAdminsBypass,
		}, nil, nil
	}
	protection := observation.EnvironmentProtection{
		WaitTimer:         observation.Observed(0),
		ReviewerSet:       observation.Observed(setting.ReviewerSetOfRule(nil)),
		PreventSelfReview: observation.Observed(false),
		AdminBypass:       canAdminsBypass,
	}
	var uninterpreted []observation.UninterpretedPart
	var hasWaitTimer, hasRequiredReviewers bool
	for _, raw := range rules {
		rule, fields, err := decodePayload[protectionRulePayload](raw)
		if err != nil {
			return observation.EnvironmentProtection{}, nil, fmt.Errorf("%w: protection_rules: %w", observation.ErrUnexpectedResponse, err)
		}
		if err := requireFields(fields, "protection_rules.", required("type", rule.Type)); err != nil {
			return observation.EnvironmentProtection{}, nil, err
		}
		switch *rule.Type {
		case "wait_timer":
			minutes, returned, err := optionalValue[int]("protection_rules.wait_timer", rule.WaitTimer)
			if err != nil {
				return observation.EnvironmentProtection{}, nil, err
			}
			if hasWaitTimer {
				return observation.EnvironmentProtection{}, nil, fmt.Errorf("%w: duplicate protection rule: wait_timer", observation.ErrUnexpectedResponse)
			}
			hasWaitTimer = true
			protection.WaitTimer = observation.Unavailable[int](observation.UnverifiableNotReturned)
			if returned {
				protection.WaitTimer = observation.Observed(minutes)
			}
		case "required_reviewers":
			reviewerSet, preventSelfReview, err := decodeRequiredReviewers(rule)
			if err != nil {
				return observation.EnvironmentProtection{}, nil, err
			}
			if hasRequiredReviewers {
				return observation.EnvironmentProtection{}, nil, fmt.Errorf("%w: duplicate protection rule: required_reviewers", observation.ErrUnexpectedResponse)
			}
			hasRequiredReviewers = true
			protection.ReviewerSet = reviewerSet
			protection.PreventSelfReview = preventSelfReview
		case "branch_policy":
		default:
			part := observation.UninterpretedPart{Kind: observation.UninterpretedProtectionRuleType, Name: *rule.Type}
			if !slices.Contains(uninterpreted, part) {
				uninterpreted = append(uninterpreted, part)
			}
		}
	}
	return protection, uninterpreted, nil
}

// decodeRequiredReviewers は required_reviewers の保護ルールを、担当者の集合と自己承認の禁止の観測結果に変換する。
// reviewers と prevent_self_review は別々の管理の単位のため、欠けたほうだけを値が返らなかったことを理由とする観測不能にする。
// 担当者の type は GitHub が値を足し得る列挙として読み、すべての担当者を取得契約と照らしたうえで、
// 知らない種類の担当者と、type がないか type が既知で reviewer がない担当者を、読めなかった要素として unreadElements で理由を一つに決める。
// reviewer の形は担当者の種類ごとに違い得るため、知らない種類と type のない担当者の取得契約は type だけとする。
// 一部の担当者を除いた残りを観測値にすると、照合と変更前提がその担当者を見落とすため。
func decodeRequiredReviewers(rule protectionRulePayload) (observation.SettingObservation[setting.ReviewerSet], observation.SettingObservation[bool], error) {
	elements, reviewersReturned, err := optionalValue[[]*reviewerPayload]("protection_rules.reviewers", rule.Reviewers)
	if err != nil {
		return observation.SettingObservation[setting.ReviewerSet]{}, observation.SettingObservation[bool]{}, err
	}
	preventSelfReview, err := optionalBoolObservation("protection_rules.prevent_self_review", rule.PreventSelfReview)
	if err != nil {
		return observation.SettingObservation[setting.ReviewerSet]{}, observation.SettingObservation[bool]{}, err
	}
	if !reviewersReturned {
		return observation.Unavailable[setting.ReviewerSet](observation.UnverifiableNotReturned), preventSelfReview, nil
	}
	reviewers := make([]setting.Reviewer, len(elements))
	var logins map[setting.Reviewer]string
	var unread unreadElements
	for i, r := range elements {
		if r == nil {
			return observation.SettingObservation[setting.ReviewerSet]{}, observation.SettingObservation[bool]{}, fmt.Errorf("%w: unsupported value: protection_rules.reviewers", observation.ErrUnexpectedResponse)
		}
		typeName, typeReturned, err := optionalValue[string]("protection_rules.reviewers.type", r.Type)
		if err != nil {
			return observation.SettingObservation[setting.ReviewerSet]{}, observation.SettingObservation[bool]{}, err
		}
		if !typeReturned {
			unread.markNotReturned()
			continue
		}
		reviewerType, known := setting.ParseReviewerType(typeName)
		if !known {
			unread.markUnknownValue()
			continue
		}
		account, accountReturned, err := optionalValue[reviewerAccountPayload]("protection_rules.reviewers.reviewer", r.Reviewer)
		if err != nil {
			return observation.SettingObservation[setting.ReviewerSet]{}, observation.SettingObservation[bool]{}, err
		}
		if !accountReturned {
			unread.markNotReturned()
			continue
		}
		id, err := decodeRequired[int64](account.ID, "protection_rules.reviewers.reviewer.id")
		if err != nil {
			return observation.SettingObservation[setting.ReviewerSet]{}, observation.SettingObservation[bool]{}, err
		}
		reviewers[i] = setting.Reviewer{Type: reviewerType, ID: id}
		// login は表示にだけ使うため、欠落や形の不一致は失敗にせず持たない
		if reviewerType == setting.ReviewerUser && account.Login != nil && isLogin(*account.Login) {
			if logins == nil {
				logins = map[setting.Reviewer]string{}
			}
			logins[reviewers[i]] = *account.Login
		}
	}
	if reason, ok := unread.reason(); ok {
		return observation.Unavailable[setting.ReviewerSet](reason), preventSelfReview, nil
	}
	return observation.Observed(setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: reviewers, Logins: logins})), preventSelfReview, nil
}

// isLogin は s が、表示の行にそのまま書ける login の形かを返す。
// API が返した文字列を表示に書くため、改行などで行を偽装できる文字を含むものは受け付けない。
func isLogin(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		isAlphanumeric := r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !isAlphanumeric && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// decodeDeploymentPatterns は個別パターンの一覧の全要素を、一覧の並びのまま個別パターンの観測結果に変換する。
// 同じ種類と名前の個別パターンが二つ以上あれば失敗する。ID の対応が黙って上書きされ、取り除く要求の宛先を誤らせるため。
// すべての要素を取得契約と照らしたうえで、読めない個別パターンが一つでもあれば観測不能にし、理由を unreadElements で一つに決める。
// 読めない個別パターンを除いた残りを観測値にすると、照合と変更前提がその個別パターンを見落とすため。
func decodeDeploymentPatterns(items []json.RawMessage) (observation.SettingObservation[observation.DeploymentPatterns], error) {
	patterns := make([]setting.DeploymentPattern, 0, len(items))
	ids := make(map[setting.DeploymentPattern]observation.DeploymentPatternID, len(items))
	var unread unreadElements
	for _, item := range items {
		observed, err := decodeDeploymentPattern(item)
		if err != nil {
			return observation.SettingObservation[observation.DeploymentPatterns]{}, err
		}
		read, ok := observed.Value()
		if !ok {
			if observed.HasUnknownValue() {
				unread.markUnknownValue()
			} else {
				unread.markNotReturned()
			}
			continue
		}
		if _, duplicate := ids[read.pattern]; duplicate {
			return observation.SettingObservation[observation.DeploymentPatterns]{}, fmt.Errorf("%w: duplicate deployment pattern", observation.ErrUnexpectedResponse)
		}
		patterns = append(patterns, read.pattern)
		ids[read.pattern] = read.id
	}
	if reason, ok := unread.reason(); ok {
		return observation.Unavailable[observation.DeploymentPatterns](reason), nil
	}
	return observation.Observed(observation.DeploymentPatterns{Existing: patterns, IDs: ids}), nil
}

// deploymentPatternPayload は、公式の仕様が省略を許す各フィールドを、欠落と null を区別するため json.RawMessage で受ける。
type deploymentPatternPayload struct {
	ID   json.RawMessage `json:"id"`
	Name json.RawMessage `json:"name"`
	Type json.RawMessage `json:"type"`
}

// decodeDeploymentPattern は個別パターンの一覧の要素を、値と GitHub の ID の組の観測結果に変換する。
// name は空文字列でもそのまま値にする。type は GitHub が値を足し得る列挙として読み、知らない値なら失敗にせず、値が知らない値であることを理由とする観測不能にする。
// そうでなく、id、name、type のどれかが欠ければ、値が返らなかったことを理由とする観測不能にする。id は値に含めないが、取り除く要求の宛先に要るため。
// null と型の違う値は省略ではないため、type が知らない値でも契約外の応答とする。
func decodeDeploymentPattern(data json.RawMessage) (observation.SettingObservation[deploymentPatternWithID], error) {
	var p *deploymentPatternPayload
	if err := json.Unmarshal(data, &p); err != nil {
		return observation.SettingObservation[deploymentPatternWithID]{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if p == nil {
		return observation.SettingObservation[deploymentPatternWithID]{}, fmt.Errorf("%w: unsupported value: branch_policies", observation.ErrUnexpectedResponse)
	}
	id, idReturned, err := optionalValue[int64]("id", p.ID)
	if err != nil {
		return observation.SettingObservation[deploymentPatternWithID]{}, err
	}
	name, nameReturned, err := optionalValue[string]("name", p.Name)
	if err != nil {
		return observation.SettingObservation[deploymentPatternWithID]{}, err
	}
	typeName, typeReturned, err := optionalValue[string]("type", p.Type)
	if err != nil {
		return observation.SettingObservation[deploymentPatternWithID]{}, err
	}
	patternType, known := setting.ParseDeploymentPatternType(typeName)
	switch {
	case typeReturned && !known:
		return observation.Unavailable[deploymentPatternWithID](observation.UnverifiableUnknownValue), nil
	case !idReturned || !nameReturned || !typeReturned:
		return observation.Unavailable[deploymentPatternWithID](observation.UnverifiableNotReturned), nil
	}
	return observation.Observed(deploymentPatternWithID{pattern: setting.DeploymentPattern{Type: patternType, Name: name}, id: observation.DeploymentPatternID(id)}), nil
}

// markUnknownValue は、知らない値のために読めなかった要素があったことを記録する。
func (u *unreadElements) markUnknownValue() {
	u.unknownValue = true
}

// markNotReturned は、省略を許された項目が返らずに読めなかった要素があったことを記録する。
func (u *unreadElements) markNotReturned() {
	u.notReturned = true
}

// reason は、読めなかった要素があればその設定の観測不能の理由と真を返し、なければ偽を返す。
func (u unreadElements) reason() (observation.UnavailableReason, bool) {
	switch {
	case u.unknownValue:
		return observation.UnverifiableUnknownValue, true
	case u.notReturned:
		return observation.UnverifiableNotReturned, true
	}
	return nil, false
}
