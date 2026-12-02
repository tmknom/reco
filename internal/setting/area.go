package setting

// Area は設定の領域の識別。
type Area int

// ゼロ値を定義済みの領域と取り違えないよう 1 から始める。
// 定数の並びは YAML 設定仕様の章の並びで、同じ章の領域は章の中の並びとする。
// 変更計画の表示順は、changeplan がこの並びをもとに決める。
const (
	AreaGeneral Area = iota + 1
	AreaActionsPermissions
	AreaWorkflowPermissions
	AreaActionsAccess
	AreaForkPullRequestApproval
	AreaPrivateForkPullRequestWorkflows
	AreaRetention
	AreaOIDCSubject
	AreaRepositoryVariables
	AreaEnvironments
	AreaEnvironmentVariables
	AreaDependabot
	AreaSecretScanning
	AreaPrivateVulnerabilityReporting
	AreaCodeScanningDefaultSetup
	AreaRulesets
)

// Areas は、すべての設定の領域を定数の並びで返す。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func Areas() []Area {
	return []Area{
		AreaGeneral, AreaActionsPermissions, AreaWorkflowPermissions, AreaActionsAccess, AreaForkPullRequestApproval,
		AreaPrivateForkPullRequestWorkflows, AreaRetention, AreaOIDCSubject, AreaRepositoryVariables, AreaEnvironments,
		AreaEnvironmentVariables, AreaDependabot, AreaSecretScanning, AreaPrivateVulnerabilityReporting,
		AreaCodeScanningDefaultSetup, AreaRulesets,
	}
}
