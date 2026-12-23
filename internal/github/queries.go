package github

const actorFields = `login avatarUrl(size:48)`

const basicFields = `
  number title url state isDraft baseRefName headRefName headRefOid createdAt updatedAt mergedAt
  author { ` + actorFields + ` }
  repository { name owner { login } }
  labels(first: 30) { nodes { name color } }
  comments { totalCount }
`

const summaryFields = `
fragment Summary on PullRequest {` + basicFields + `  additions deletions changedFiles reviewDecision
  commits(last: 1) { nodes { commit { statusCheckRollup { state } } } }
  viewerLatestReview { state commit { oid } }
}`

const pullQuery = `query Pull($owner: String!, $repo: String!, $number: Int!) {
  viewer { login }
  repository(owner: $owner, name: $repo) {
    mergeCommitAllowed squashMergeAllowed rebaseMergeAllowed
    pullRequest(number: $number) {
      ...Summary
      id body bodyHTML baseRefOid mergeable mergeStateStatus viewerDidAuthor viewerCanUpdate
      reviewRequests(first: 30) { nodes { asCodeOwner requestedReviewer {
        __typename ... on User { ` + actorFields + ` } ... on Team { name avatarUrl }
      } } }
      latestReviews(first: 50) { nodes { state submittedAt commit { oid } author { ` + actorFields + ` } } }
      history: commits(last: 100) { nodes { commit {
        oid messageHeadline messageBody committedDate
        author { name avatarUrl(size: 48) user { login } }
        parents(first: 1) { nodes { oid } }
        statusCheckRollup { state }
      } } }
      checks: commits(last: 1) { nodes { commit { statusCheckRollup { contexts(first: 100) { nodes {
        __typename
        ... on CheckRun { name status conclusion detailsUrl title }
        ... on StatusContext { context state targetUrl description }
      } } } } } }
    }
  }
}` + summaryFields

const commentFields = `id body bodyHTML createdAt url viewerDidAuthor author { ` + actorFields + ` }`

const conversationQuery = `query Conversation($owner: String!, $repo: String!, $number: Int!, $threads: String, $comments: String, $reviews: String, $withThreads: Boolean!, $withComments: Boolean!, $withReviews: Boolean!) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $number) {
      reviewThreads(first: 60, after: $threads) @include(if: $withThreads) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id path line startLine originalLine diffSide startDiffSide subjectType isResolved isOutdated viewerCanResolve
          comments(first: 60) { nodes { ` + commentFields + ` databaseId state diffHunk pullRequestReview { id } } }
        }
      }
      comments(first: 100, after: $comments) @include(if: $withComments) {
        pageInfo { hasNextPage endCursor }
        nodes { ` + commentFields + ` databaseId }
      }
      reviews(first: 100, after: $reviews) @include(if: $withReviews) {
        pageInfo { hasNextPage endCursor }
        nodes { ` + commentFields + ` databaseId state commit { oid } }
      }
    }
  }
}`

const viewedQuery = `query Viewed($owner: String!, $repo: String!, $number: Int!, $after: String) {
  repository(owner: $owner, name: $repo) { pullRequest(number: $number) {
    files(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { path viewerViewedState } }
  } }
}`

const pendingReviewQuery = `query PendingReview($owner: String!, $repo: String!, $number: Int!) {
  repository(owner: $owner, name: $repo) { pullRequest(number: $number) {
    id reviews(first: 1, states: PENDING) { nodes { id } }
  } }
}`

const addReviewMutation = `mutation AddReview($input: AddPullRequestReviewInput!) {
  addPullRequestReview(input: $input) { pullRequestReview { id } }
}`

const addThreadMutation = `mutation AddThread($input: AddPullRequestReviewThreadInput!) {
  addPullRequestReviewThread(input: $input) { thread { id } }
}`

const submitReviewMutation = `mutation SubmitReview($input: SubmitPullRequestReviewInput!) {
  submitPullRequestReview(input: $input) { pullRequestReview { id } }
}`

const deleteReviewMutation = `mutation DeleteReview($id: ID!) {
  deletePullRequestReview(input: { pullRequestReviewId: $id }) { pullRequestReview { id } }
}`

const resolveMutation = `mutation Resolve($id: ID!) {
  resolveReviewThread(input: { threadId: $id }) { thread { id } }
}`

const unresolveMutation = `mutation Unresolve($id: ID!) {
  unresolveReviewThread(input: { threadId: $id }) { thread { id } }
}`

const markViewedMutation = `mutation MarkViewed($id: ID!, $path: String!) {
  markFileAsViewed(input: { pullRequestId: $id, path: $path }) { pullRequest { id } }
}`

const unmarkViewedMutation = `mutation UnmarkViewed($id: ID!, $path: String!) {
  unmarkFileAsViewed(input: { pullRequestId: $id, path: $path }) { pullRequest { id } }
}`

const readyMutation = `mutation Ready($id: ID!) {
  markPullRequestReadyForReview(input: { pullRequestId: $id }) { pullRequest { id } }
}`

const draftMutation = `mutation ToDraft($id: ID!) {
  convertPullRequestToDraft(input: { pullRequestId: $id }) { pullRequest { id } }
}`
