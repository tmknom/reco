package setting

// RejectedWhileArchived は、GitHub がアーカイブ済みのリポジトリで k の設定の更新を拒否するかを返す。
// 拒否するのは、リポジトリの PATCH で送る General の設定 (Topics は別のエンドポイントで送る) と Ruleset である。アーカイブ状態そのものは解除の更新を受け付ける (General の設計の適用可能性と副作用)。
func (k Key) RejectedWhileArchived() bool {
	if k == RulesetResource {
		return true
	}
	return k.Area() == AreaGeneral && k != Topics && k != Archived
}

// UnobservableWhileArchived は、GitHub がアーカイブのあいだ止めるか取得を拒否し、reco がアーカイブを理由とする観測不能にする設定を、YAML 設定仕様の表の並びで返す。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func UnobservableWhileArchived() []Key {
	return []Key{DependabotAlerts, DependabotSecurityUpdates, RepositoryPushProtection, PrivateVulnerabilityReportingEnabled, DefaultSetupState, DefaultSetupLanguages, DefaultSetupQuerySuite, DefaultSetupThreatModel}
}

// StoppedWhileArchived は、アーカイブのあいだ止まる設定 (有効でも、GitHub がアーカイブのあいだ止めて無効と返し、解除で元の値に戻す設定) を、YAML 設定仕様の表の並びで返す。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func StoppedWhileArchived() []Key {
	return []Key{DependabotAlerts, DependabotSecurityUpdates, RepositoryPushProtection}
}
