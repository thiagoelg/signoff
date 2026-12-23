package github

import (
	"context"
	"slices"
	"strings"

	"github.com/thiagoelg/signoff/internal/core"
)

const rulesQuery = `query MergeRules($owner: String!, $repo: String!, $number: Int!) {
  repository(owner: $owner, name: $repo) { pullRequest(number: $number) {
    viewerCanMergeAsAdmin
    latestOpinionatedReviews(first: 50, writersOnly: true) { nodes { state } }
    baseRef {
      refUpdateRule {
        requiredApprovingReviewCount requiredStatusCheckContexts requiresCodeOwnerReviews
        requiresConversationResolution requiresLinearHistory requiresSignatures
      }
      rules(first: 100) { nodes {
        type repositoryRuleset { enforcement }
        parameters {
          ... on PullRequestParameters {
            requiredApprovingReviewCount requireCodeOwnerReview requireLastPushApproval requiredReviewThreadResolution allowedMergeMethods
          }
          ... on RequiredStatusChecksParameters { strictRequiredStatusChecksPolicy requiredStatusChecks { context } }
        }
      } }
    }
  } }
}`

const signedCommits = "Signed commits"

// otherRules names the rules that can stop a merge although GitHub does not
// tell whether a pull request meets them.
var otherRules = map[string]string{
	"REQUIRED_SIGNATURES":         signedCommits,
	"REQUIRED_DEPLOYMENTS":        "Successful deployments",
	"WORKFLOWS":                   "Required workflows",
	"MERGE_QUEUE":                 "Merge queue",
	"CODE_SCANNING":               "Code scanning",
	"CODE_QUALITY":                "Code quality",
	"CODE_COVERAGE":               "Code coverage",
	"UPDATE":                      "Restricted updates",
	"LOCK_BRANCH":                 "Locked branch",
	"COMMIT_MESSAGE_PATTERN":      "Format of commit messages",
	"COMMIT_AUTHOR_EMAIL_PATTERN": "Email addresses of authors",
	"COMMITTER_EMAIL_PATTERN":     "Email addresses of committers",
	"FILE_PATH_RESTRICTION":       "Restricted files",
	"FILE_EXTENSION_RESTRICTION":  "Restricted file types",
	"MAX_FILE_SIZE":               "Maximum file size",
	"MAX_FILE_PATH_LENGTH":        "Maximum path length",
}

type gqlRule struct {
	Type    string `json:"type"`
	Ruleset *struct {
		Enforcement string `json:"enforcement"`
	} `json:"repositoryRuleset"`
	Parameters struct {
		Approvals        int      `json:"requiredApprovingReviewCount"`
		CodeOwners       bool     `json:"requireCodeOwnerReview"`
		LastPushApproval bool     `json:"requireLastPushApproval"`
		Conversations    bool     `json:"requiredReviewThreadResolution"`
		Methods          []string `json:"allowedMergeMethods"`
		UpToDate         bool     `json:"strictRequiredStatusChecksPolicy"`
		Checks           []struct {
			Context string `json:"context"`
		} `json:"requiredStatusChecks"`
	} `json:"parameters"`
}

// mergeRules returns what the base branch requires, and which of the merge methods it allows.
func (c *Client) mergeRules(ctx context.Context, ref core.PRRef) (*core.MergeRules, func(method string) bool, error) {
	var res struct {
		Repository *struct {
			PullRequest *struct {
				CanBypass bool `json:"viewerCanMergeAsAdmin"`
				Reviews   struct {
					Nodes []struct {
						State string `json:"state"`
					} `json:"nodes"`
				} `json:"latestOpinionatedReviews"`
				BaseRef *struct {
					// Protection holds the older branch protection. Rulesets are in Rules.
					Protection *struct {
						Approvals     int      `json:"requiredApprovingReviewCount"`
						Checks        []string `json:"requiredStatusCheckContexts"`
						CodeOwners    bool     `json:"requiresCodeOwnerReviews"`
						Conversations bool     `json:"requiresConversationResolution"`
						LinearHistory bool     `json:"requiresLinearHistory"`
						Signatures    bool     `json:"requiresSignatures"`
					} `json:"refUpdateRule"`
					Rules struct {
						Nodes []gqlRule `json:"nodes"`
					} `json:"rules"`
				} `json:"baseRef"`
			} `json:"pullRequest"`
		} `json:"repository"`
	}
	if err := c.Query(ctx, rulesQuery, refVars(ref), &res); err != nil {
		return nil, nil, err
	}
	if res.Repository == nil || res.Repository.PullRequest == nil || res.Repository.PullRequest.BaseRef == nil {
		return nil, nil, notFound(ref)
	}
	p := res.Repository.PullRequest
	rules := &core.MergeRules{CanBypass: p.CanBypass, Checks: []string{}, Others: []string{}}
	for _, r := range p.Reviews.Nodes {
		if r.State == "APPROVED" {
			rules.Approved++
		}
	}
	add := func(list *[]string, value string) {
		if !slices.Contains(*list, value) {
			*list = append(*list, value)
		}
	}
	linear := false
	var methods [][]string
	if b := p.BaseRef.Protection; b != nil {
		rules.Approvals, rules.CodeOwners, rules.Conversations, linear = b.Approvals, b.CodeOwners, b.Conversations, b.LinearHistory
		for _, name := range b.Checks {
			add(&rules.Checks, name)
		}
		if b.Signatures {
			add(&rules.Others, signedCommits)
		}
	}
	for _, r := range p.BaseRef.Rules.Nodes {
		if r.Ruleset != nil && r.Ruleset.Enforcement != "ACTIVE" {
			continue
		}
		switch v := r.Parameters; r.Type {
		case "PULL_REQUEST":
			rules.Approvals = max(rules.Approvals, v.Approvals)
			rules.CodeOwners = rules.CodeOwners || v.CodeOwners
			rules.LastPushApproval = rules.LastPushApproval || v.LastPushApproval
			rules.Conversations = rules.Conversations || v.Conversations
			if len(v.Methods) > 0 {
				methods = append(methods, v.Methods)
			}
		case "REQUIRED_STATUS_CHECKS":
			rules.UpToDate = rules.UpToDate || v.UpToDate
			for _, check := range v.Checks {
				add(&rules.Checks, check.Context)
			}
		case "REQUIRED_REVIEW_THREAD_RESOLUTION":
			rules.Conversations = true
		case "REQUIRED_LINEAR_HISTORY":
			linear = true
		default:
			if name, ok := otherRules[r.Type]; ok {
				add(&rules.Others, name)
			}
		}
	}
	allowed := func(method string) bool {
		if linear && method == "merge" {
			return false
		}
		return !slices.ContainsFunc(methods, func(list []string) bool { return !slices.Contains(list, strings.ToUpper(method)) })
	}
	return rules, allowed, nil
}
