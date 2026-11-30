package assetversion

import "slices"

type RepoCheckComparison struct {
	Base     Identity    `json:"base"`
	New      []RepoIssue `json:"new"`
	Existing []RepoIssue `json:"existing"`
	Resolved []RepoIssue `json:"resolved"`
}

type repoIssueKey struct {
	rule, path, guid, severity, pkg, detail string
}

func (issue RepoIssue) comparisonKey() repoIssueKey {
	key := repoIssueKey{
		rule: issue.Rule, path: issue.Path, guid: issue.guid, severity: issue.Severity,
		pkg: issue.Package, detail: issue.detail,
	}
	if issue.guid != "" {
		key.path = ""
	}
	return key
}

// CompareBaseline retains the full report and records findings by change.
// Match occurrences one-to-one so a repeated finding cannot hide an increase.
func (r *RepoCheckResult) CompareBaseline(base RepoCheckResult) {
	comparison := &RepoCheckComparison{
		Base: base.Version, New: []RepoIssue{}, Existing: []RepoIssue{}, Resolved: []RepoIssue{},
	}
	available := make(map[repoIssueKey][]int, len(base.Issues))
	for i, issue := range base.Issues {
		key := issue.comparisonKey()
		available[key] = append(available[key], i)
	}
	matched := make([]bool, len(base.Issues))
	for _, issue := range r.Issues {
		key := issue.comparisonKey()
		indices := available[key]
		if len(indices) == 0 {
			comparison.New = append(comparison.New, issue)
			continue
		}
		i := indices[len(indices)-1]
		matched[i] = true
		available[key] = indices[:len(indices)-1]
		// A duplicate GUID or missing dependency group can improve without
		// disappearing. Only additions to that group should block CI.
		if slices.ContainsFunc(issue.members, func(name string) bool {
			_, found := slices.BinarySearch(base.Issues[i].members, name)
			return !found
		}) {
			comparison.New = append(comparison.New, issue)
		} else {
			comparison.Existing = append(comparison.Existing, issue)
		}
	}
	for i, issue := range base.Issues {
		if !matched[i] {
			comparison.Resolved = append(comparison.Resolved, issue)
		}
	}
	r.Comparison = comparison
}
