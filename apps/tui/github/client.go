package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Ref struct {
	Owner  string
	Repo   string
	Number int
}

func (r Ref) String() string {
	return fmt.Sprintf("%s/%s#%d", r.Owner, r.Repo, r.Number)
}
func (r Ref) API() string {
	return fmt.Sprintf("repos/%s/%s", r.Owner, r.Repo)
}

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
var numberPattern = regexp.MustCompile(`^[1-9][0-9]*$`)
var linkedPullPattern = regexp.MustCompile(`https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/pull/[1-9][0-9]*`)

func ParseRef(value string) (Ref, error) {
	text := strings.TrimSpace(value)
	if strings.HasPrefix(text, "https://") {
		u, err := url.Parse(text)
		if err != nil || !strings.EqualFold(u.Host, "github.com") || u.User != nil || u.Port() != "" {
			return Ref{}, errors.New("a GitHub pull request URL must use https://github.com")
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 4 || len(parts) > 5 || parts[2] != "pull" || (len(parts) == 5 && parts[4] != "files" && parts[4] != "commits" && parts[4] != "checks") {
			return Ref{}, errors.New("expected a GitHub URL ending in /owner/repo/pull/number")
		}
		text = parts[0] + "/" + parts[1] + "#" + parts[3]
	}
	parts := strings.Split(text, "#")
	if len(parts) != 2 || !numberPattern.MatchString(parts[1]) {
		return Ref{}, errors.New("enter owner/repository#number or a GitHub pull request URL")
	}
	names := strings.Split(parts[0], "/")
	if len(names) != 2 || !namePattern.MatchString(names[0]) || !namePattern.MatchString(names[1]) || names[0] == "." || names[1] == "." || names[0] == ".." || names[1] == ".." {
		return Ref{}, errors.New("invalid GitHub owner or repository")
	}
	number, err := strconv.Atoi(parts[1])
	if err != nil || number <= 0 {
		return Ref{}, errors.New("invalid pull request number")
	}
	return Ref{Owner: names[0], Repo: names[1], Number: number}, nil
}

func LinkedPulls(text string) []Ref {
	seen := map[Ref]bool{}
	result := []Ref{}
	for _, found := range linkedPullPattern.FindAllStringIndex(text, -1) {
		// Parse the whole token: a numeric prefix of an invalid URL
		// must never silently select a different pull request.
		end := found[1]
		for end < len(text) {
			switch text[end] {
			case ' ', '\n', '\t', '<', '>', '(', ')', '[', ']', '"', '\'':
				goto candidate
			}
			end++
		}
	candidate:
		candidate := strings.TrimRight(text[found[0]:end], ".,;!?:")
		ref, err := ParseRef(candidate)
		if err != nil || seen[ref] {
			continue
		}
		seen[ref] = true
		result = append(result, ref)
	}
	return result
}

type Runner interface {
	Run(ctx context.Context, input []byte, args ...string) ([]byte, error)
}

type commandRunner struct{}

type pinnedTokenKey struct{}

func (commandRunner) Run(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, "gh", args...)
	command.Stdin = bytes.NewReader(input)
	if token, ok := ctx.Value(pinnedTokenKey{}).(string); ok {
		// Use environment-only credentials to keep the token out of process
		// arguments and application-managed persistent state.
		command.Env = append(os.Environ(), "GH_TOKEN="+token)
	}
	output, err := command.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if len(detail) > 500 {
			detail = detail[:500] + "…"
		}
		if detail != "" {
			problem := fmt.Errorf("GitHub CLI: %s: %w", detail, err)
			if definiteHTTPRejection(detail) {
				return nil, &RejectedError{Err: problem}
			}
			return nil, problem
		}
		return nil, fmt.Errorf("GitHub CLI unavailable or unauthenticated: %w", err)
	}
	return output, nil
}

// Client authenticates through the user's existing gh session, never via
// YouTrack tokens or a second application-managed credential file.
type Client struct{ Runner Runner }

func New() *Client { return &Client{Runner: commandRunner{}} }

// pinnedRunner passes one captured GitHub identity to every gh invocation in
// a write. Switching the active gh account cannot change that write's actor.
type pinnedRunner struct {
	runner Runner
	token  string
}

func (p pinnedRunner) Run(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	return p.runner.Run(context.WithValue(ctx, pinnedTokenKey{}, p.token), input, args...)
}

// PinAuthentication captures the existing gh credential only in memory. The
// caller must check the pinned user's identity before sending any mutation.
func (c *Client) PinAuthentication(ctx context.Context) (*Client, error) {
	runner := c.Runner
	if runner == nil {
		runner = commandRunner{}
	}
	requestCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	output, err := runner.Run(requestCtx, nil, "auth", "token", "-h", "github.com")
	if err != nil {
		return nil, fmt.Errorf("GitHub authentication is unavailable for a write: %w", err)
	}
	token := strings.TrimSpace(string(output))
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return nil, errors.New("GitHub returned no usable credential for this write")
	}
	return &Client{Runner: pinnedRunner{runner: runner, token: token}}, nil
}

// RejectedError is a definite remote refusal, not a lost acknowledgement.
// Only explicit non-retryable 4xx responses count; a timeout or transport
// error may happen after GitHub accepted the write.
type RejectedError struct{ Err error }

func (e *RejectedError) Error() string { return e.Err.Error() }
func (e *RejectedError) Unwrap() error { return e.Err }

func DefinitelyRejected(err error) bool {
	var rejected *RejectedError
	return errors.As(err, &rejected)
}

var githubHTTPError = regexp.MustCompile(`\(HTTP ([4][0-9]{2})\)`)

func definiteHTTPRejection(output string) bool {
	match := githubHTTPError.FindStringSubmatch(output)
	if len(match) != 2 {
		return false
	}
	code, _ := strconv.Atoi(match[1])
	switch code {
	case 408, 409, 425, 429:
		return false
	}
	return code >= 400 && code < 500
}

func (c *Client) api(ctx context.Context, method, endpoint string, payload any) ([]byte, error) {
	runner := c.Runner
	if runner == nil {
		runner = commandRunner{}
	}
	args := []string{"api", "--method", method, endpoint}
	var input []byte
	if payload != nil {
		var err error
		input, err = json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		args = append(args, "--input", "-")
	}
	requestCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return runner.Run(requestCtx, input, args...)
}
func (c *Client) get(ctx context.Context, endpoint string, target any) error {
	payload, err := c.api(ctx, "GET", endpoint, nil)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(payload, target); err != nil {
		return fmt.Errorf("invalid GitHub response for %s: %w", endpoint, err)
	}
	return nil
}
func (c *Client) mutate(ctx context.Context, method, endpoint string, payload any, target any) error {
	raw, err := c.api(ctx, method, endpoint, payload)
	if err != nil {
		return err
	}
	if target != nil {
		if err := json.Unmarshal(raw, target); err != nil {
			return fmt.Errorf("unreadable GitHub mutation response: %w", err)
		}
	}
	return nil
}

type User struct {
	Login string `json:"login"`
}
type Head struct {
	SHA string `json:"sha"`
	Ref string `json:"ref"`
}
type Pull struct {
	Number             int    `json:"number"`
	NodeID             string `json:"node_id"`
	Title              string `json:"title"`
	Body               string `json:"body"`
	State              string `json:"state"`
	Draft              bool   `json:"draft"`
	Mergeable          *bool  `json:"mergeable"`
	MergeableState     string `json:"mergeable_state"`
	HTMLURL            string `json:"html_url"`
	User               User   `json:"user"`
	Head               Head   `json:"head"`
	Base               Head   `json:"base"`
	ChangedFiles       int    `json:"changed_files"`
	Commits            int    `json:"commits"`
	ReviewComments     int    `json:"review_comments"`
	Comments           int    `json:"comments"`
	Additions          int    `json:"additions"`
	Deletions          int    `json:"deletions"`
	RequestedReviewers []User `json:"requested_reviewers"`
}
type File struct {
	Filename  string `json:"filename"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Patch     string `json:"patch"`
	Changes   int    `json:"changes"`
}
type Commit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message string `json:"message"`
	} `json:"commit"`
	Author User `json:"author"`
}
type Comment struct {
	ID           int64  `json:"id"`
	NodeID       string `json:"node_id"`
	Body         string `json:"body"`
	Path         string `json:"path"`
	Line         *int   `json:"line"`
	OriginalLine *int   `json:"original_line"`
	Side         string `json:"side"`
	CommitID     string `json:"commit_id"`
	User         User   `json:"user"`
	CreatedAt    string `json:"created_at"`
	InReplyToID  int64  `json:"in_reply_to_id"`
}
type Conversation struct {
	Body      string `json:"body"`
	User      User   `json:"user"`
	CreatedAt string `json:"created_at"`
}
type Review struct {
	ID          int64  `json:"id"`
	State       string `json:"state"`
	Body        string `json:"body"`
	User        User   `json:"user"`
	SubmittedAt string `json:"submitted_at"`
}
type Check struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	HTMLURL    string `json:"html_url"`
}

type ThreadComment struct {
	ID     string `json:"id"`
	Body   string `json:"body"`
	Author User   `json:"author"`
	URL    string `json:"url"`
}
type ThreadComments struct {
	Nodes    []ThreadComment `json:"nodes"`
	PageInfo struct {
		HasNextPage bool   `json:"hasNextPage"`
		EndCursor   string `json:"endCursor"`
	} `json:"pageInfo"`
}
type Thread struct {
	ID                 string         `json:"id"`
	IsResolved         bool           `json:"isResolved"`
	IsOutdated         bool           `json:"isOutdated"`
	ViewerCanResolve   bool           `json:"viewerCanResolve"`
	ViewerCanUnresolve bool           `json:"viewerCanUnresolve"`
	Path               string         `json:"path"`
	DiffSide           string         `json:"diffSide"`
	Line               *int           `json:"line"`
	Comments           ThreadComments `json:"comments"`
}

func (c *Client) WhoAmI(ctx context.Context) (User, error) {
	var user User
	err := c.get(ctx, "user", &user)
	return user, err
}
func (c *Client) Pull(ctx context.Context, ref Ref) (Pull, error) {
	var pull Pull
	err := c.get(ctx, fmt.Sprintf("%s/pulls/%d", ref.API(), ref.Number), &pull)
	return pull, err
}
func (c *Client) page(ctx context.Context, endpoint string, target any) error {
	return c.get(ctx, endpoint, target)
}
func (c *Client) Files(ctx context.Context, ref Ref) ([]File, error) {
	return paginate[File](ctx, c, fmt.Sprintf("%s/pulls/%d/files", ref.API(), ref.Number))
}
func (c *Client) Commits(ctx context.Context, ref Ref) ([]Commit, error) {
	return paginate[Commit](ctx, c, fmt.Sprintf("%s/pulls/%d/commits", ref.API(), ref.Number))
}
func (c *Client) Reviews(ctx context.Context, ref Ref) ([]Review, error) {
	return paginate[Review](ctx, c, fmt.Sprintf("%s/pulls/%d/reviews", ref.API(), ref.Number))
}
func (c *Client) Conversations(ctx context.Context, ref Ref) ([]Conversation, error) {
	return paginate[Conversation](ctx, c, fmt.Sprintf("%s/issues/%d/comments", ref.API(), ref.Number))
}
func (c *Client) ReviewComments(ctx context.Context, ref Ref) ([]Comment, error) {
	return paginate[Comment](ctx, c, fmt.Sprintf("%s/pulls/%d/comments", ref.API(), ref.Number))
}
func (c *Client) Checks(ctx context.Context, ref Ref, sha string) ([]Check, error) {
	if sha == "" {
		return nil, errors.New("pull request head is unavailable")
	}
	endpoint := fmt.Sprintf("%s/commits/%s/check-runs", ref.API(), url.PathEscape(sha))
	var all []Check
	for page := 1; page <= 10; page++ {
		var response struct {
			CheckRuns  []Check `json:"check_runs"`
			TotalCount int     `json:"total_count"`
		}
		if err := c.get(ctx, endpoint+"?per_page=100&page="+strconv.Itoa(page), &response); err != nil {
			return nil, err
		}
		all = append(all, response.CheckRuns...)
		if response.TotalCount > 0 && len(all) >= response.TotalCount {
			return all, nil
		}
		if len(response.CheckRuns) < 100 {
			if response.TotalCount > len(all) {
				return nil, errors.New("GitHub returned an incomplete check-run page")
			}
			return all, nil
		}
	}
	return nil, errors.New("GitHub check run list exceeded pagination limit")
}
func paginate[T any](ctx context.Context, c *Client, endpoint string) ([]T, error) {
	var all []T
	for page := 1; page <= 10; page++ {
		var batch []T
		suffix := "?per_page=100&page=" + strconv.Itoa(page)
		if err := c.page(ctx, endpoint+suffix, &batch); err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < 100 {
			return all, nil
		}
	}
	return all, fmt.Errorf("GitHub response exceeded 1,000 records; refusing to present an incomplete list as complete")
}

const reviewThreadsQuery = `query($owner:String!,$repo:String!,$number:Int!,$cursor:String){repository(owner:$owner,name:$repo){pullRequest(number:$number){reviewThreads(first:100,after:$cursor){nodes{id isResolved isOutdated viewerCanResolve viewerCanUnresolve path line diffSide comments(first:100){nodes{id body author{login} url}pageInfo{hasNextPage endCursor}}}pageInfo{hasNextPage endCursor}}}}}`

func (c *Client) Threads(ctx context.Context, ref Ref) ([]Thread, error) {
	var threads []Thread
	var cursor any
	for page := 0; page < 10; page++ {
		var result struct {
			Data struct {
				Repository *struct {
					PullRequest *struct {
						ReviewThreads struct {
							Nodes    []Thread `json:"nodes"`
							PageInfo struct {
								HasNextPage bool   `json:"hasNextPage"`
								EndCursor   string `json:"endCursor"`
							} `json:"pageInfo"`
						} `json:"reviewThreads"`
					} `json:"pullRequest"`
				} `json:"repository"`
			} `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		req := map[string]any{"query": reviewThreadsQuery, "variables": map[string]any{"owner": ref.Owner, "repo": ref.Repo, "number": ref.Number, "cursor": cursor}}
		raw, err := c.api(ctx, "POST", "graphql", req)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			return nil, err
		}
		if len(result.Errors) > 0 {
			return nil, fmt.Errorf("GitHub review threads: %s", result.Errors[0].Message)
		}
		if result.Data.Repository == nil || result.Data.Repository.PullRequest == nil {
			return nil, errors.New("pull request not available")
		}
		batch := result.Data.Repository.PullRequest.ReviewThreads
		for _, thread := range batch.Nodes {
			if err := c.completeThreadComments(ctx, &thread); err != nil {
				return nil, err
			}
			threads = append(threads, thread)
		}
		if !batch.PageInfo.HasNextPage {
			return threads, nil
		}
		if batch.PageInfo.EndCursor == "" {
			return nil, errors.New("GitHub thread pagination returned no cursor")
		}
		cursor = batch.PageInfo.EndCursor
	}
	return nil, errors.New("GitHub review threads exceeded pagination limit")
}

const threadCommentsQuery = `query($id:ID!,$cursor:String){node(id:$id){... on PullRequestReviewThread {comments(first:100,after:$cursor){nodes{id body author{login} url}pageInfo{hasNextPage endCursor}}}}}`

func (c *Client) completeThreadComments(ctx context.Context, thread *Thread) error {
	if thread == nil {
		return errors.New("review thread is unavailable")
	}
	seen := map[string]bool{}
	for _, comment := range thread.Comments.Nodes {
		if comment.ID != "" {
			seen[comment.ID] = true
		}
	}
	for page := 0; thread.Comments.PageInfo.HasNextPage && page < 10; page++ {
		cursor := thread.Comments.PageInfo.EndCursor
		if cursor == "" {
			return errors.New("GitHub thread comments omitted their next-page cursor")
		}
		req := map[string]any{"query": threadCommentsQuery, "variables": map[string]any{"id": thread.ID, "cursor": cursor}}
		raw, err := c.api(ctx, "POST", "graphql", req)
		if err != nil {
			return err
		}
		var result struct {
			Data struct {
				Node *struct {
					Comments ThreadComments `json:"comments"`
				} `json:"node"`
			} `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			return err
		}
		if len(result.Errors) > 0 {
			return errors.New(result.Errors[0].Message)
		}
		if result.Data.Node == nil {
			return errors.New("GitHub thread comment page was unavailable")
		}
		batch := result.Data.Node.Comments
		if batch.PageInfo.HasNextPage && batch.PageInfo.EndCursor == cursor {
			return errors.New("GitHub thread comment pagination did not advance")
		}
		for _, comment := range batch.Nodes {
			if comment.ID == "" || seen[comment.ID] {
				return errors.New("GitHub repeated a review-thread comment")
			}
			seen[comment.ID] = true
			thread.Comments.Nodes = append(thread.Comments.Nodes, comment)
		}
		thread.Comments.PageInfo = batch.PageInfo
	}
	if thread.Comments.PageInfo.HasNextPage {
		return errors.New("GitHub review thread contains more than the supported comment limit")
	}
	return nil
}

type InlineComment struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Side string `json:"side"`
	Body string `json:"body"`
}

func (c *Client) confirmHead(ctx context.Context, ref Ref, expected string) (Pull, error) {
	current, err := c.Pull(ctx, ref)
	if err != nil {
		return Pull{}, &RejectedError{Err: err}
	}
	if expected == "" || current.Head.SHA != expected {
		return Pull{}, &RejectedError{Err: errors.New("pull request changed since it was opened; refresh before submitting")}
	}
	if current.State != "open" {
		return Pull{}, &RejectedError{Err: errors.New("pull request is no longer open")}
	}
	return current, nil
}
func (c *Client) SubmitReview(ctx context.Context, ref Ref, expectedSHA, event, body string, comments []InlineComment) error {
	if event != "APPROVE" && event != "REQUEST_CHANGES" && event != "COMMENT" {
		return errors.New("unknown review decision")
	}
	for _, item := range comments {
		if item.Line <= 0 || item.Path == "" || (item.Side != "RIGHT" && item.Side != "LEFT") || strings.TrimSpace(item.Body) == "" {
			return errors.New("invalid inline review location or empty comment")
		}
	}
	if (event == "REQUEST_CHANGES" || event == "COMMENT") && strings.TrimSpace(body) == "" {
		return errors.New("GitHub requires a review summary when commenting or requesting changes")
	}
	if _, err := c.confirmHead(ctx, ref, expectedSHA); err != nil {
		return err
	}
	request := map[string]any{"event": event, "body": body, "commit_id": expectedSHA}
	if len(comments) > 0 {
		request["comments"] = comments
	}
	var acknowledged struct {
		ID    int64  `json:"id"`
		State string `json:"state"`
	}
	if err := c.mutate(ctx, "POST", fmt.Sprintf("%s/pulls/%d/reviews", ref.API(), ref.Number), request, &acknowledged); err != nil {
		return err
	}
	wanted := map[string]string{"COMMENT": "COMMENTED", "APPROVE": "APPROVED", "REQUEST_CHANGES": "CHANGES_REQUESTED"}[event]
	if acknowledged.ID <= 0 || acknowledged.State != wanted {
		return errors.New("GitHub did not confirm the submitted review and decision; refresh before retrying")
	}
	return nil
}
func (c *Client) Reply(ctx context.Context, ref Ref, commentID int64, body string) error {
	if commentID <= 0 || strings.TrimSpace(body) == "" {
		return errors.New("reply needs a thread and comment")
	}
	var acknowledged struct {
		ID      int64 `json:"id"`
		ReplyTo int64 `json:"in_reply_to_id"`
	}
	if err := c.mutate(ctx, "POST", fmt.Sprintf("%s/pulls/%d/comments", ref.API(), ref.Number), map[string]any{"in_reply_to": commentID, "body": body}, &acknowledged); err != nil {
		return err
	}
	if acknowledged.ID <= 0 || (acknowledged.ReplyTo != 0 && acknowledged.ReplyTo != commentID) {
		return errors.New("GitHub did not confirm the review-thread reply; refresh before retrying")
	}
	return nil
}
func (c *Client) ResolveThread(ctx context.Context, id string, resolve bool) error {
	if id == "" {
		return errors.New("thread identity missing")
	}
	mutation := "resolveReviewThread"
	if !resolve {
		mutation = "unresolveReviewThread"
	}
	query := fmt.Sprintf("mutation($id:ID!){%s(input:{threadId:$id}){thread{id isResolved}}}", mutation)
	raw, err := c.api(ctx, "POST", "graphql", map[string]any{"query": query, "variables": map[string]any{"id": id}})
	if err != nil {
		return err
	}
	var response struct {
		Data struct {
			Resolve *struct {
				Thread struct {
					ID         string `json:"id"`
					IsResolved bool   `json:"isResolved"`
				} `json:"thread"`
			} `json:"resolveReviewThread"`
			Unresolve *struct {
				Thread struct {
					ID         string `json:"id"`
					IsResolved bool   `json:"isResolved"`
				} `json:"thread"`
			} `json:"unresolveReviewThread"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return err
	}
	if len(response.Errors) > 0 {
		return errors.New(response.Errors[0].Message)
	}
	var returnedID string
	var returnedState bool
	if resolve && response.Data.Resolve != nil {
		returnedID, returnedState = response.Data.Resolve.Thread.ID, response.Data.Resolve.Thread.IsResolved
	}
	if !resolve && response.Data.Unresolve != nil {
		returnedID, returnedState = response.Data.Unresolve.Thread.ID, response.Data.Unresolve.Thread.IsResolved
	}
	if returnedID != id || returnedState != resolve {
		return errors.New("GitHub did not confirm the review thread's new resolution state")
	}
	return nil
}
func (c *Client) SetDraft(ctx context.Context, ref Ref, expectedSHA string, draft bool) error {
	current, err := c.confirmHead(ctx, ref, expectedSHA)
	if err != nil {
		return err
	}
	if current.Draft == draft {
		return nil
	}
	mutation := "convertPullRequestToDraft"
	if !draft {
		mutation = "markPullRequestReadyForReview"
	}
	if current.NodeID == "" {
		return errors.New("GitHub did not provide a stable pull request identity")
	}
	query := fmt.Sprintf("mutation($id:ID!){%s(input:{pullRequestId:$id}){pullRequest{id isDraft}}}", mutation)
	raw, err := c.api(ctx, "POST", "graphql", map[string]any{"query": query, "variables": map[string]any{"id": current.NodeID}})
	if err != nil {
		return err
	}
	var response struct {
		Data struct {
			Convert *struct {
				PullRequest struct {
					ID      string `json:"id"`
					IsDraft bool   `json:"isDraft"`
				} `json:"pullRequest"`
			} `json:"convertPullRequestToDraft"`
			Ready *struct {
				PullRequest struct {
					ID      string `json:"id"`
					IsDraft bool   `json:"isDraft"`
				} `json:"pullRequest"`
			} `json:"markPullRequestReadyForReview"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return err
	}
	if len(response.Errors) > 0 {
		return errors.New(response.Errors[0].Message)
	}
	var returnedID string
	var returnedState bool
	if draft && response.Data.Convert != nil {
		returnedID, returnedState = response.Data.Convert.PullRequest.ID, response.Data.Convert.PullRequest.IsDraft
	}
	if !draft && response.Data.Ready != nil {
		returnedID, returnedState = response.Data.Ready.PullRequest.ID, response.Data.Ready.PullRequest.IsDraft
	}
	if returnedID != current.NodeID || returnedState != draft {
		return errors.New("GitHub did not confirm the new draft state")
	}
	return nil
}
func (c *Client) Merge(ctx context.Context, ref Ref, expectedSHA, method string) error {
	if method != "merge" && method != "squash" && method != "rebase" {
		return errors.New("unsupported merge method")
	}
	current, err := c.confirmHead(ctx, ref, expectedSHA)
	if err != nil {
		return err
	}
	if current.Draft {
		return errors.New("draft pull requests cannot be merged")
	}
	if current.Mergeable == nil || !*current.Mergeable {
		return errors.New("GitHub has not confirmed that the pull request can merge")
	}
	if current.MergeableState != "" && current.MergeableState != "clean" {
		return fmt.Errorf("GitHub merge eligibility is %q; refresh and satisfy review/check requirements", current.MergeableState)
	}
	var acknowledged struct {
		Merged bool `json:"merged"`
	}
	if err := c.mutate(ctx, "PUT", fmt.Sprintf("%s/pulls/%d/merge", ref.API(), ref.Number), map[string]any{"sha": expectedSHA, "merge_method": method}, &acknowledged); err != nil {
		return err
	}
	if !acknowledged.Merged {
		return errors.New("GitHub did not confirm the pull request merged; refresh before retrying")
	}
	return nil
}

// Statuses reads legacy commit statuses, which GitHub exposes separately from
// check runs. Keep the latest status for each context rather than showing every
// state transition as an independent check.
func (c *Client) Statuses(ctx context.Context, ref Ref, sha string) ([]Check, error) {
	if sha == "" {
		return nil, errors.New("pull request head is unavailable")
	}
	endpoint := fmt.Sprintf("%s/commits/%s/statuses", ref.API(), url.PathEscape(sha))
	seen := make(map[string]bool)
	var checks []Check
	for page := 1; page <= 10; page++ {
		var batch []struct {
			Context   string `json:"context"`
			State     string `json:"state"`
			TargetURL string `json:"target_url"`
		}
		if err := c.get(ctx, endpoint+"?per_page=100&page="+strconv.Itoa(page), &batch); err != nil {
			return nil, err
		}
		for _, item := range batch {
			if item.Context == "" || seen[item.Context] {
				continue
			}
			seen[item.Context] = true
			check := Check{Name: item.Context + " (commit status)", HTMLURL: item.TargetURL, Status: "completed", Conclusion: item.State}
			if item.State == "pending" {
				check.Status = "in_progress"
				check.Conclusion = ""
			}
			checks = append(checks, check)
		}
		if len(batch) < 100 {
			return checks, nil
		}
	}
	return nil, errors.New("GitHub commit statuses exceeded pagination limit")
}
