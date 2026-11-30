package apply

const (
	// securityConfigPrefix は、owner/repo の security の設定を続けて書く設定ファイルの書き出し。
	securityConfigPrefix = "repositories:\n  - name: owner/repo\n    security:\n"
	// getPrivateVulnerabilityReporting は、Private vulnerability reporting の取得の要求。
	getPrivateVulnerabilityReporting = "GET /repos/owner/repo/private-vulnerability-reporting"
)
