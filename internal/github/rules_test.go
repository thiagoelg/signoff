package github

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/thiagoelg/signoff/internal/core"
)

const pullAnswer = `{"data": {"viewer": {"login": "me"}, "repository": {"mergeCommitAllowed": true, "squashMergeAllowed": true, "rebaseMergeAllowed": true, "pullRequest": {"number": 1}}}}`

func pullWithRules(t *testing.T, status int, rules string) *core.PullRequest {
	c := boardClient(t, func(query string) (int, string) {
		if strings.Contains(query, "query MergeRules") {
			return status, rules
		}
		return http.StatusOK, pullAnswer
	})
	pr, err := c.PullRequest(t.Context(), core.PRRef{Number: 1})
	if err != nil {
		t.Fatal(err)
	}
	return pr
}

func TestMergeRulesCombineProtectionAndRulesets(t *testing.T) {
	pr := pullWithRules(t, http.StatusOK, `{"data": {"repository": {"pullRequest": {
		"viewerCanMergeAsAdmin": true,
		"latestOpinionatedReviews": {"nodes": [{"state": "APPROVED"}, {"state": "CHANGES_REQUESTED"}]},
		"baseRef": {
			"refUpdateRule": {"requiredApprovingReviewCount": 1, "requiredStatusCheckContexts": ["build"], "requiresConversationResolution": true, "requiresLinearHistory": true, "requiresSignatures": true},
			"rules": {"nodes": [
				{"type": "PULL_REQUEST", "repositoryRuleset": {"enforcement": "ACTIVE"}, "parameters": {"requiredApprovingReviewCount": 2, "requireCodeOwnerReview": true, "allowedMergeMethods": ["SQUASH", "MERGE"]}},
				{"type": "REQUIRED_STATUS_CHECKS", "repositoryRuleset": {"enforcement": "ACTIVE"}, "parameters": {"strictRequiredStatusChecksPolicy": true, "requiredStatusChecks": [{"context": "build"}, {"context": "test"}]}},
				{"type": "PULL_REQUEST", "repositoryRuleset": {"enforcement": "EVALUATE"}, "parameters": {"requiredApprovingReviewCount": 9}},
				{"type": "REQUIRED_SIGNATURES", "parameters": null},
				{"type": "DELETION", "parameters": null}
			]}
		}
	}}}}`)
	r := pr.Rules
	if r == nil || r.Approvals != 2 || r.Approved != 1 || !r.CodeOwners || !r.Conversations || !r.UpToDate || !r.CanBypass {
		t.Fatalf("rules: %+v", r)
	}
	if !slices.Equal(r.Checks, []string{"build", "test"}) || !slices.Equal(r.Others, []string{signedCommits}) {
		t.Errorf("checks %v, others %v", r.Checks, r.Others)
	}
	if !slices.Equal(pr.MergeMethods, []string{"squash"}) {
		t.Errorf("a linear history and the ruleset leave only squash: %v", pr.MergeMethods)
	}
}

func TestPullLoadsWithoutItsRules(t *testing.T) {
	pr := pullWithRules(t, http.StatusOK, `{"errors": [{"message": "Field 'rules' doesn't exist on type 'Ref'"}]}`)
	if pr.Rules != nil || len(pr.MergeMethods) != 3 {
		t.Errorf("rules %+v, methods %v", pr.Rules, pr.MergeMethods)
	}
}
