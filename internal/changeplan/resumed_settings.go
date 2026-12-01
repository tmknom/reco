package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// resumedSettings は、s が Actions を有効にする変更予定か、アーカイブを解除する変更予定のとき、再開する設定を返す。当たらなければ nil を返す。
// アーカイブの解除で再開する設定は、アーカイブのあいだ止まる設定である。計画時の観測 observed で非公開のために観測できないと分かった設定は、戻る値がないため除く (General の設計の適用可能性と副作用)。
func resumedSettings(s SettingPlan, observed github.ObservationResult, settings []SettingPlan) []setting.Key {
	var resumed []setting.Key
	switch {
	case s.Unit.Key == setting.ActionsEnabled && s.Result == Mismatch && s.Desired.Bool():
		resumed = []setting.Key{setting.AllowedActions, setting.SelectedActions, setting.SHAPinningRequired}
	case s.EnablesActionsByPolicy():
		resumed = []setting.Key{setting.SHAPinningRequired}
	case s.Unit.Key == setting.Archived && s.Result == Mismatch && !s.Desired.Bool():
		resumed = slices.DeleteFunc(setting.StoppedWhileArchived(), func(key setting.Key) bool {
			return key == setting.RepositoryPushProtection && pushProtectionUnavailableBecausePrivate(observed)
		})
	}
	resumed = slices.DeleteFunc(resumed, func(key setting.Key) bool {
		return slices.ContainsFunc(settings, func(other SettingPlan) bool { return other.Unit.Key == key })
	})
	if len(resumed) == 0 {
		return nil
	}
	return resumed
}

// pushProtectionUnavailableBecausePrivate は、observed が Secret scanning の領域を読み、push protection が非公開のリポジトリであることを理由とする観測不能と分かったかを返す。
// 解除する宣言だけでは Secret scanning の領域を読まないため (General の設計の観測)、読んでいなければ偽を返す。Dependabot の2設定は非公開でも観測できるため確かめない。
func pushProtectionUnavailableBecausePrivate(observed github.ObservationResult) bool {
	if observed.SecretScanning == nil {
		return false
	}
	_, ok := observed.SecretScanning.PushProtection.Value()
	return !ok && observed.SecretScanning.PushProtection.UnavailableReason() == github.UnavailablePrivateRepository
}
