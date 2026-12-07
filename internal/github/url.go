package github

import (
	"net/url"
	"strconv"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
)

// repositoryURL は送信先のオリジンに /repos/{owner}/{repo} を置く。
// url.URL.JoinPath は path が空のオリジンに相対パスを返すため使わない。
func (c *Client) repositoryURL(reference repository.Reference) *url.URL {
	u := *c.baseURL
	u.Path = "/repos/" + reference.Owner() + "/" + reference.Repo()
	return &u
}

func (c *Client) workflowPermissionsURL(reference repository.Reference) *url.URL {
	u := c.repositoryURL(reference)
	u.Path += "/actions/permissions/workflow"
	return u
}

func (c *Client) actionsPermissionsURL(reference repository.Reference) *url.URL {
	u := c.repositoryURL(reference)
	u.Path += "/actions/permissions"
	return u
}

func (c *Client) selectedActionsURL(reference repository.Reference) *url.URL {
	u := c.actionsPermissionsURL(reference)
	u.Path += "/selected-actions"
	return u
}

func (c *Client) repositoryVariablesURL(reference repository.Reference) *url.URL {
	u := c.repositoryURL(reference)
	u.Path += "/actions/variables"
	return u
}

// repositoryVariableURL は、name の Repository Variable の URL を返す。
// name は environmentURL と同じく1つのパス要素として送る。呼び出し元は検証済みの変数の名前だけを渡し、
// 変数の名前は `.` と `..` になり得ないため、environmentURL のような dot-segment の確認を置かない。
func (c *Client) repositoryVariableURL(reference repository.Reference, name string) *url.URL {
	u := c.repositoryVariablesURL(reference)
	u.RawPath = u.Path + "/" + url.PathEscape(name)
	u.Path += "/" + name
	return u
}

// branchURL は、name を1つのパス要素としたブランチの URL を返す。`/` と `#` を含む名前も1つのブランチを指すよう、全体をエスケープする。
// `.` と `..` は environmentURL と同じ理由で偽を返す。名前は検証済みの型を持たない string で渡るため、入力の検証が拒否していても確かめる。
func (c *Client) branchURL(reference repository.Reference, name string) (*url.URL, bool) {
	if name == "." || name == ".." {
		return nil, false
	}
	u := c.repositoryURL(reference)
	u.RawPath = u.Path + "/branches/" + url.PathEscape(name)
	u.Path += "/branches/" + name
	return u, true
}

func (c *Client) environmentsURL(reference repository.Reference) *url.URL {
	u := c.repositoryURL(reference)
	u.Path += "/environments"
	return u
}

// environmentURL は、GitHub が返した名前 name の Environment の URL を返す。
// `.` と `..` は、url.PathEscape がそのまま残し、パスの要素としては URL の解決で dot-segment として取り除かれ得る (RFC 3986 5.2.4) ため、偽を返す。
func (c *Client) environmentURL(reference repository.Reference, name string) (*url.URL, bool) {
	if name == "." || name == ".." {
		return nil, false
	}
	return c.environmentPathURL(reference, name), true
}

// destinationURL は、更新要求の宛先 d の Environment の URL を返す。宛先は `.` と `..` にならないため、environmentURL の確認を置かない。
func (c *Client) destinationURL(reference repository.Reference, d EnvironmentDestination) *url.URL {
	return c.environmentPathURL(reference, d.name)
}

// environmentPathURL は、name を1つのパス要素とした Environment の URL を返す。
// Path と RawPath の両方を設定し、`/` を `%2F` のまま送る。Path だけでは `/` が区切りとして送られる。
func (c *Client) environmentPathURL(reference repository.Reference, name string) *url.URL {
	u := c.environmentsURL(reference)
	u.RawPath = u.Path + "/" + url.PathEscape(name)
	u.Path += "/" + name
	return u
}

// deploymentBranchPoliciesURL は、Environment の URL environment から、その個別パターンの一覧の URL を返す。
func deploymentBranchPoliciesURL(environment *url.URL) *url.URL {
	return appendPathElement(environment, "deployment-branch-policies")
}

// deploymentBranchPolicyURL は、Environment の URL environment から、その ID が id の個別パターンの URL を返す。
func deploymentBranchPolicyURL(environment *url.URL, id observation.DeploymentPatternID) *url.URL {
	return appendPathElement(deploymentBranchPoliciesURL(environment), strconv.FormatInt(int64(id), 10))
}

// environmentVariablesURL は、Environment の URL environment から、その Environment Variables の一覧の URL を返す。
func environmentVariablesURL(environment *url.URL) *url.URL {
	return appendPathElement(environment, "variables")
}

// environmentVariableURL は、Environment の URL environment から、その name の Environment Variable の URL を返す。
// name は repositoryVariableURL と同じく1つのパス要素として送る。
func environmentVariableURL(environment *url.URL, name string) *url.URL {
	return appendPathElement(environmentVariablesURL(environment), name)
}

// environmentSecretsURL は、Environment の URL environment から、その Environment Secret の一覧の URL を返す。
func environmentSecretsURL(environment *url.URL) *url.URL {
	return appendPathElement(environment, "secrets")
}

// appendPathElement は、RawPath を持つ u の末尾に、element を1つのパス要素として足した複製を返す。u は変えない。
func appendPathElement(u *url.URL, element string) *url.URL {
	appended := *u
	appended.RawPath += "/" + url.PathEscape(element)
	appended.Path += "/" + element
	return &appended
}

func (c *Client) actionsAccessURL(reference repository.Reference) *url.URL {
	u := c.actionsPermissionsURL(reference)
	u.Path += "/access"
	return u
}

func (c *Client) forkPullRequestApprovalURL(reference repository.Reference) *url.URL {
	u := c.actionsPermissionsURL(reference)
	u.Path += "/fork-pr-contributor-approval"
	return u
}

func (c *Client) privateForkPullRequestWorkflowsURL(reference repository.Reference) *url.URL {
	u := c.actionsPermissionsURL(reference)
	u.Path += "/fork-pr-workflows-private-repos"
	return u
}

func (c *Client) retentionURL(reference repository.Reference) *url.URL {
	u := c.actionsPermissionsURL(reference)
	u.Path += "/artifact-and-log-retention"
	return u
}

func (c *Client) oidcSubjectURL(reference repository.Reference) *url.URL {
	u := c.repositoryURL(reference)
	u.Path += "/actions/oidc/customization/sub"
	return u
}

func (c *Client) vulnerabilityAlertsURL(reference repository.Reference) *url.URL {
	u := c.repositoryURL(reference)
	u.Path += "/vulnerability-alerts"
	return u
}

func (c *Client) automatedSecurityFixesURL(reference repository.Reference) *url.URL {
	u := c.repositoryURL(reference)
	u.Path += "/automated-security-fixes"
	return u
}

func (c *Client) topicsURL(reference repository.Reference) *url.URL {
	u := c.repositoryURL(reference)
	u.Path += "/topics"
	return u
}

func (c *Client) privateVulnerabilityReportingURL(reference repository.Reference) *url.URL {
	u := c.repositoryURL(reference)
	u.Path += "/private-vulnerability-reporting"
	return u
}

func (c *Client) codeScanningDefaultSetupURL(reference repository.Reference) *url.URL {
	u := c.repositoryURL(reference)
	u.Path += "/code-scanning/default-setup"
	return u
}

// rulesetsURL は、Ruleset の一覧の URL を検索条件なしで返す。
func (c *Client) rulesetsURL(reference repository.Reference) *url.URL {
	u := c.repositoryURL(reference)
	u.Path += "/rulesets"
	return u
}

// rulesetsExcludingParentsURL は、Ruleset の一覧を読む URL を返す。Organization 所有のリポジトリで、上位で構成された Ruleset を一覧に加えないよう includes_parents=false を付ける。
func (c *Client) rulesetsExcludingParentsURL(reference repository.Reference) *url.URL {
	u := c.rulesetsURL(reference)
	u.RawQuery = "includes_parents=false"
	return u
}

// rulesetURL は、ID が id の Ruleset の URL を返す。
func (c *Client) rulesetURL(reference repository.Reference, id observation.RulesetID) *url.URL {
	u := c.repositoryURL(reference)
	u.Path += "/rulesets/" + strconv.FormatInt(int64(id), 10)
	return u
}
