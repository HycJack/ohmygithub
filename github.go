package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Client is the app's GitHub REST client: a token, a base URL and one HTTP
// client, which a test replaces with its own transport. It reads the rate
// limit every answer reports, so the sidebar can say how much of it is
// left.
type Client struct {
	http  *http.Client
	base  string
	token func() string

	mu   sync.Mutex
	rate rateLimit
}

// rateLimit is what the last answer said of the API's rate limit.
type rateLimit struct {
	Limit, Remaining int
	Reset            time.Time
	Known            bool
}

// NewClient returns a client of api.github.com that sends the token
// token returns, read at each request so switching accounts takes effect
// at once. OHMYGITHUB_API names another base, as a GitHub Enterprise
// Server's /api/v3 is.
func NewClient(hc *http.Client, token func() string) *Client {
	if hc == nil {
		hc = http.DefaultClient
	}
	base := "https://api.github.com"
	if v := strings.TrimSpace(os.Getenv("OHMYGITHUB_API")); v != "" {
		base = strings.TrimSuffix(v, "/")
	}
	return &Client{http: hc, base: base, token: token}
}

// rateLimit reads the limit the answers last reported.
func (c *Client) limit() rateLimit {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rate
}

// apiError is an answer GitHub refused, with a sentence a user can act on.
type apiError struct {
	Status  int
	Message string
	Hint    string
}

func (e *apiError) Error() string {
	if e.Hint != "" {
		return e.Hint
	}
	return fmt.Sprintf("GitHub answered %d: %s", e.Status, e.Message)
}

// request makes a request of path, its query included, with accept as the
// media type wanted and body sent as JSON.
func (c *Client) request(ctx context.Context, method, path string, body []byte, accept string) (*http.Response, error) {
	if !strings.HasPrefix(path, "http") {
		path = c.base + path
	}
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(string(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "ohmygithub-desktop")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token := c.token(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &apiError{Status: 0, Hint: "GitHub could not be reached: " + err.Error()}
	}
	c.noteRate(resp)
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	message := ""
	var failure struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16)); err == nil {
		if json.Unmarshal(data, &failure) == nil {
			message = failure.Message
			for _, e := range failure.Errors {
				if e.Message != "" {
					message += "; " + e.Message
				}
			}
		}
	}
	return nil, c.refusal(resp, message)
}

// noteRate keeps what an answer said of the rate limit.
func (c *Client) noteRate(resp *http.Response) {
	limit, err := strconv.Atoi(resp.Header.Get("X-RateLimit-Limit"))
	if err != nil || limit == 0 {
		return
	}
	remaining, _ := strconv.Atoi(resp.Header.Get("X-RateLimit-Remaining"))
	reset, _ := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64)
	c.mu.Lock()
	c.rate = rateLimit{Limit: limit, Remaining: remaining, Reset: time.Unix(reset, 0), Known: true}
	c.mu.Unlock()
}

// refusal turns a refused answer into an error that says what to do.
func (c *Client) refusal(resp *http.Response, message string) error {
	e := &apiError{Status: resp.StatusCode, Message: message}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		e.Hint = "GitHub refused the token: add a new one in Settings."
	case resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") == "0":
		r := c.limit()
		at := r.Reset.Local().Format("15:04")
		e.Hint = fmt.Sprintf("GitHub's rate limit is spent: it resets at %s.", at)
	case resp.StatusCode == http.StatusForbidden:
		e.Hint = "The token may not do this: check the scopes it was made with."
	case resp.StatusCode == http.StatusNotFound:
		e.Hint = "Not found: the repository may be private, or the token may not reach it."
	case resp.StatusCode == http.StatusUnprocessableEntity:
		e.Hint = "GitHub rejected the request: " + message
	}
	return e
}

// get decodes path's answer into out.
func (c *Client) get(ctx context.Context, path string, out any) error {
	resp, err := c.request(ctx, http.MethodGet, path, nil, "application/vnd.github+json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// maxPages caps how far a list is followed: a page is 100 rows at most, so
// this reads a few thousand of them, and no page of a list is worth more
// requests than this to show.
const maxPages = 30

// getAll reads every page of a list: path's answer into out, then each page
// Link names as next, until GitHub names none or maxPages is reached. A
// user with more repositories than a page holds is the reason lists are
// not read from their first answer alone.
func (c *Client) getAll(ctx context.Context, path string, out any) error {
	return c.pages(ctx, path, func(page []byte) error {
		return json.Unmarshal(page, out)
	})
}

// pages asks path page after page, and hands each answer to take, which
// appends what it holds. It stops at the last page, and returns the ones it
// read as an error only when they failed; a list too long for maxPages shows
// the pages read rather than an error.
//
// The first page's Link header names the last as well as the next, so the
// pages in between are asked for at once: an account with a thousand
// repositories waits for two round trips rather than ten. A server that names
// only the next page is followed page by page instead.
func (c *Client) pages(ctx context.Context, path string, take func(page []byte) error) error {
	first, link, err := c.page(ctx, path)
	if err != nil {
		return err
	}
	if err := take(first); err != nil {
		return err
	}
	last := lastPage(link)
	if last < 2 {
		next := nextPage(link)
		for n := 2; next != "" && n <= maxPages; n++ {
			page, link, err := c.page(ctx, next)
			if err != nil {
				return err
			}
			if page == nil {
				return nil
			}
			if err := take(page); err != nil {
				return err
			}
			next = nextPage(link)
		}
		return nil
	}
	if last > maxPages {
		last = maxPages
	}
	// take runs on one goroutine while the pages are read on others, so the
	// answers are collected first and handed over in order: a list reads as
	// GitHub orders it, whatever order the answers came back in.
	pages := make([][]byte, last)
	errs := make([]error, last)
	var wg sync.WaitGroup
	for n := 2; n <= last; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			pages[n-1], _, errs[n-1] = c.page(ctx, pageOf(path, n))
		}(n)
	}
	wg.Wait()
	for n := 2; n <= last; n++ {
		if errs[n-1] != nil {
			return errs[n-1]
		}
		if pages[n-1] == nil {
			// A page past the last one GitHub has, which a list that
			// shrank between the two requests gives: the list ends there.
			break
		}
		if err := take(pages[n-1]); err != nil {
			return err
		}
	}
	return nil
}

// page reads one page of a list, with the Link header that says what follows.
func (c *Client) page(ctx context.Context, at string) ([]byte, string, error) {
	resp, err := c.request(ctx, http.MethodGet, at, nil, "application/vnd.github+json")
	if err != nil {
		return nil, "", err
	}
	data, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, "", nil
	}
	return data, resp.Header.Get("Link"), nil
}

// lastPage reads the page a Link header names as last, 0 when it names none.
func lastPage(link string) int {
	for _, part := range strings.Split(link, ",") {
		fields := strings.Split(part, ";")
		if len(fields) < 2 {
			continue
		}
		for _, attr := range fields[1:] {
			if strings.TrimSpace(attr) != `rel="last"` {
				continue
			}
			target := strings.TrimSpace(fields[0])
			target = strings.TrimSuffix(strings.TrimPrefix(target, "<"), ">")
			url, err := url.Parse(target)
			if err != nil {
				return 0
			}
			n, err := strconv.Atoi(url.Query().Get("page"))
			if err != nil || n < 1 {
				return 0
			}
			return n
		}
	}
	return 0
}

// pageOf names a page of a list: path with its page and its size set.
func pageOf(path string, n int) string {
	url, err := url.Parse(path)
	if err != nil {
		return path
	}
	query := url.Query()
	query.Set("page", strconv.Itoa(n))
	url.RawQuery = query.Encode()
	return url.String()
}

// nextPage reads the URL a Link header names as next: GitHub answers
// `<https://api.github.com/...&page=2>; rel="next"`, and names none on the
// last page.
func nextPage(link string) string {
	for _, part := range strings.Split(link, ",") {
		fields := strings.Split(part, ";")
		if len(fields) < 2 {
			continue
		}
		target := strings.TrimSpace(fields[0])
		target = strings.TrimSuffix(strings.TrimPrefix(target, "<"), ">")
		for _, attr := range fields[1:] {
			if strings.TrimSpace(attr) == `rel="next"` {
				return target
			}
		}
	}
	return ""
}

// send makes a request of path whose JSON answer, when there is one, is
// decoded into out.
func (c *Client) send(ctx context.Context, method, path string, body any, out any) error {
	var data []byte
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		data = encoded
	}
	resp, err := c.request(ctx, method, path, data, "application/vnd.github+json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		io.Copy(io.Discard, resp.Body)
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// text reads path's answer as text, such as a patch or a README.
func (c *Client) text(ctx context.Context, path, accept string) (string, error) {
	resp, err := c.request(ctx, http.MethodGet, path, nil, accept)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// The API's shapes the app reads. They are the parts of GitHub's answers
// the app shows, not whole objects.

type user struct {
	Login     string `json:"login"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
	Bio       string `json:"bio"`
	Company   string `json:"company"`
	Location  string `json:"location"`
	Repos     int    `json:"public_repos"`
	Followers int    `json:"followers"`
	Following int    `json:"following"`
	HTMLURL   string `json:"html_url"`
}

type label struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type repo struct {
	Name     string `json:"name"`
	FullName string `json:"full_name"`
	Owner    struct {
		Login     string `json:"login"`
		AvatarURL string `json:"avatar_url"`
	} `json:"owner"`
	Description string   `json:"description"`
	Language    string   `json:"language"`
	Stars       int      `json:"stargazers_count"`
	Forks       int      `json:"forks_count"`
	Watchers    int      `json:"watchers_count"`
	Issues      int      `json:"open_issues_count"`
	Private     bool     `json:"private"`
	Fork        bool     `json:"fork"`
	Archived    bool     `json:"archived"`
	HTMLURL     string   `json:"html_url"`
	DefaultBr   string   `json:"default_branch"`
	Topics      []string `json:"topics"`
	UpdatedAt   string   `json:"updated_at"`
	PushedAt    string   `json:"pushed_at"`
}

type notification struct {
	ID        string `json:"id"`
	Unread    bool   `json:"unread"`
	Reason    string `json:"reason"`
	UpdatedAt string `json:"updated_at"`
	Subject   struct {
		Title string `json:"title"`
		Type  string `json:"type"`
		URL   string `json:"url"`
	} `json:"subject"`
	Repository struct {
		FullName string `json:"full_name"`
		Private  bool   `json:"private"`
		HTMLURL  string `json:"html_url"`
	} `json:"repository"`
}

// searchItem is a pull request or an issue in a search answer: GitHub
// searches both with the issues API.
type searchItem struct {
	Number      int    `json:"number"`
	Title       string `json:"title"`
	State       string `json:"state"`
	StateReason string `json:"state_reason"`
	Draft       bool   `json:"draft"`
	Comments    int    `json:"comments"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	HTMLURL     string `json:"html_url"`
	Body        string `json:"body"`
	RepoURL     string `json:"repository_url"`
	User        struct {
		Login     string `json:"login"`
		AvatarURL string `json:"avatar_url"`
	} `json:"user"`
	Labels      []label `json:"labels"`
	PullRequest struct {
		MergedAt string `json:"merged_at"`
		HTMLURL  string `json:"html_url"`
	} `json:"pull_request"`
}

// repoName is the repository a search item lives in, "owner/name".
func (s searchItem) repoName() string {
	const prefix = "https://api.github.com/repos/"
	return strings.TrimPrefix(s.RepoURL, prefix)
}

// searchAnswer is a search answer, of issues or repositories.
type searchAnswer[T any] struct {
	Total int `json:"total_count"`
	Items []T `json:"items"`
}

type pullRequest struct {
	Number    int    `json:"number"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	State     string `json:"state"`
	Merged    bool   `json:"merged"`
	Draft     bool   `json:"draft"`
	HTMLURL   string `json:"html_url"`
	Created   string `json:"created_at"`
	Updated   string `json:"updated_at"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Changed   int    `json:"changed_files"`
	Comments  int    `json:"comments"`
	Commits   int    `json:"commits"`
	Mergeable *bool  `json:"mergeable"`
	Base      struct {
		Ref string `json:"ref"`
	} `json:"base"`
	Head struct {
		Ref string `json:"ref"`
	} `json:"head"`
	User struct {
		Login     string `json:"login"`
		AvatarURL string `json:"avatar_url"`
	} `json:"user"`
	Labels []label `json:"labels"`
}

type pullFile struct {
	Filename  string `json:"filename"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Changes   int    `json:"changes"`
}

type issue struct {
	Number   int     `json:"number"`
	Title    string  `json:"title"`
	Body     string  `json:"body"`
	State    string  `json:"state"`
	HTMLURL  string  `json:"html_url"`
	Created  string  `json:"created_at"`
	Updated  string  `json:"updated_at"`
	Comments int     `json:"comments"`
	Labels   []label `json:"labels"`
	User     struct {
		Login     string `json:"login"`
		AvatarURL string `json:"avatar_url"`
	} `json:"user"`
}

type workflowRun struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Number     int    `json:"run_number"`
	Attempt    int    `json:"run_attempt"`
	Event      string `json:"event"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	Branch     string `json:"head_branch"`
	HTMLURL    string `json:"html_url"`
	Created    string `json:"created_at"`
	Updated    string `json:"updated_at"`
	Actor      struct {
		Login     string `json:"login"`
		AvatarURL string `json:"avatar_url"`
	} `json:"actor"`
	Commit struct {
		Message string `json:"message"`
		ID      string `json:"id"`
	} `json:"head_commit"`
}

type job struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	Started    string `json:"started_at"`
	Completed  string `json:"completed_at"`
	Steps      []step `json:"steps"`
}

// fileEntry is one entry of a repository's contents: a file, a directory,
// or a submodule.
type fileEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	SHA  string `json:"sha"`
}

// fileContent is a file's answer: its text when it is one, and the reason
// there is none when it is not.
type fileContent struct {
	Path    string
	Size    int64
	HTMLURL string
	SHA     string
	Encoding string
	Text    string
	Binary  bool
}

// readmeFile reports whether a directory entry is a README GitHub shows as
// prose: readme, readme.md, readme.zh-CN.md, README.markdown and the like.
func readmeFile(f fileEntry) bool {
	if f.Type != "file" {
		return false
	}
	name := strings.ToLower(f.Name)
	return name == "readme" || strings.HasPrefix(name, "readme.")
}

// languageOf is the language a file name marks it with, for a README that
// is chosen by the language it carries.
func languageOf(name string) string {
	switch strings.ToLower(name) {
	case "readme.zh-cn.md", "readme.zh_cn.md", "readme.zh-hans.md", "readme.zh_hans.md", "readme_zh-cn.md", "readme.zh.md":
		return "zh"
	case "readme.en.md", "readme.en-us.md", "readme_en.md":
		return "en"
	case "readme.md", "readme.markdown", "readme":
		return "plain"
	}
	return ""
}

// decodeText tells a file's bytes from a text's: a byte of zero, or bytes
// that are not UTF-8, mark a binary file.
func decodeText(data []byte) (text string, binary bool) {
	if i := bytes.IndexByte(data, 0); i >= 0 {
		return "", true
	}
	if !utf8.Valid(data) {
		return "", true
	}
	return string(data), false
}

type step struct {
	Number     int    `json:"number"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	Started    string `json:"started_at"`
	Completed  string `json:"completed_at"`
}

// User reads the token's owner.
func (c *Client) User(ctx context.Context) (user, error) {
	var u user
	err := c.get(ctx, "/user", &u)
	return u, err
}

// Notifications reads the account's notifications, the unread ones or all,
// a page of 50 at a time to the last.
func (c *Client) Notifications(ctx context.Context, all bool) ([]notification, error) {
	var list []notification
	err := c.pages(ctx, fmt.Sprintf("/notifications?all=%t&per_page=50", all), func(page []byte) error {
		var more []notification
		if err := json.Unmarshal(page, &more); err != nil {
			return err
		}
		list = append(list, more...)
		return nil
	})
	return list, err
}

// MarkNotificationsRead marks every notification read.
func (c *Client) MarkNotificationsRead(ctx context.Context) error {
	return c.send(ctx, http.MethodPut, "/notifications", map[string]string{"last_read_at": nowRFC3339()}, nil)
}

// MarkThreadRead marks one notification's thread read.
func (c *Client) MarkThreadRead(ctx context.Context, id string) error {
	return c.send(ctx, http.MethodPatch, "/notifications/threads/"+id, nil, nil)
}

// SearchIssues searches pull requests and issues with GitHub's search
// syntax, newest updated first.
func (c *Client) SearchIssues(ctx context.Context, query string) ([]searchItem, int, error) {
	path := "/search/issues?per_page=50&sort=updated&order=desc&q=" + url.QueryEscape(query)
	var answer searchAnswer[searchItem]
	err := c.get(ctx, path, &answer)
	return answer.Items, answer.Total, err
}

// MyRepos reads the repositories the account owns or works in, most
// recently pushed first.
func (c *Client) MyRepos(ctx context.Context) ([]repo, error) {
	return repoPages(ctx, c, "/user/repos?per_page=100&sort=pushed&affiliation=owner,collaborator,organization_member")
}

// repoPages reads every page of a list of repositories.
func repoPages(ctx context.Context, c *Client, path string) ([]repo, error) {
	var list []repo
	err := c.pages(ctx, path, func(page []byte) error {
		var more []repo
		if err := json.Unmarshal(page, &more); err != nil {
			return err
		}
		list = append(list, more...)
		return nil
	})
	return list, err
}

// Starred reads the repositories the account starred, most recently
// starred first.
func (c *Client) Starred(ctx context.Context) ([]repo, error) {
	return repoPages(ctx, c, "/user/starred?per_page=100&sort=updated")
}

// SearchRepos searches repositories with GitHub's search syntax.
func (c *Client) SearchRepos(ctx context.Context, query string) ([]repo, int, error) {
	path := "/search/repositories?per_page=50&q=" + url.QueryEscape(query)
	var answer searchAnswer[repo]
	err := c.get(ctx, path, &answer)
	return answer.Items, answer.Total, err
}

// Repo reads one repository.
func (c *Client) Repo(ctx context.Context, fullName string) (repo, error) {
	var r repo
	err := c.get(ctx, "/repos/"+fullName, &r)
	return r, err
}

// Star stars a repository, or takes the star back.
func (c *Client) Star(ctx context.Context, fullName string, on bool) error {
	method := http.MethodPut
	if !on {
		method = http.MethodDelete
	}
	return c.send(ctx, method, "/user/starred/"+fullName, nil, nil)
}

// Starred reports whether the account starred a repository.
func (c *Client) StarredRepo(ctx context.Context, fullName string) (bool, error) {
	resp, err := c.request(ctx, http.MethodGet, "/user/starred/"+fullName, nil, "application/vnd.github+json")
	if err != nil {
		if e, ok := err.(*apiError); ok && e.Status == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	resp.Body.Close()
	return true, nil
}

// Readme reads a repository's README as Markdown. ref names the version to
// read, "" for the default branch.
func (c *Client) Readme(ctx context.Context, fullName, ref string) (string, error) {
	path := "/repos/" + fullName + "/readme"
	if ref != "" {
		path += "?ref=" + url.QueryEscape(ref)
	}
	text, err := c.text(ctx, path, "application/vnd.github.raw")
	if err != nil {
		if e, ok := err.(*apiError); ok && e.Status == http.StatusNotFound {
			return "", nil
		}
		return "", err
	}
	return text, nil
}

// file reads one entry of a repository's tree.
func (c *Client) file(ctx context.Context, path string, out any) error {
	return c.get(ctx, path, out)
}

// Contents lists a directory of a repository, the files and folders of ref
// or of the default branch in ref's place. It is nil, and no error, when
// the path is empty: a repository can be.
func (c *Client) Contents(ctx context.Context, fullName, path, ref string) ([]fileEntry, error) {
	at := "/repos/" + fullName + "/contents"
	if path != "" {
		at += "/" + strings.TrimPrefix(path, "/")
	}
	if ref != "" {
		at += "?ref=" + url.QueryEscape(ref)
	}
	var list []fileEntry
	if err := c.file(ctx, at, &list); err != nil {
		if e, ok := err.(*apiError); ok && e.Status == http.StatusNotFound {
			return nil, nil
		}
		return nil, err
	}
	return list, nil
}

// RootContents lists the repository's root, keeping the README out of it:
// a README shows as prose, wherever its name would put it in the order.
// readmeFile says whether a directory entry is one GitHub shows as a
// README.
func (c *Client) RootContents(ctx context.Context, fullName, ref string) ([]fileEntry, error) {
	list, err := c.Contents(ctx, fullName, "", ref)
	if err != nil {
		return nil, err
	}
	out := make([]fileEntry, 0, len(list))
	for _, f := range list {
		if readmeFile(f) {
			continue
		}
		out = append(out, f)
	}
	return out, nil
}

// File reads one file of a repository: the text of a text file, and
// whether it is text at all. GitHub answers a file over 1 MB as metadata
// alone, and a binary one with base64, so a file is read only when it is
// small enough for its content to come with it.
func (c *Client) File(ctx context.Context, fullName, path, ref string) (fileContent, error) {
	at := "/repos/" + fullName + "/contents/" + strings.TrimPrefix(path, "/")
	if ref != "" {
		at += "?ref=" + url.QueryEscape(ref)
	}
	var raw struct {
		Name        string `json:"name"`
		Path        string `json:"path"`
		Size        int64  `json:"size"`
		Encoding    string `json:"encoding"`
		Content     string `json:"content"`
		SHA         string `json:"sha"`
		DownloadURL string `json:"download_url"`
		HTMLURL     string `json:"html_url"`
	}
	if err := c.file(ctx, at, &raw); err != nil {
		return fileContent{}, err
	}
	out := fileContent{Path: raw.Path, Size: raw.Size, HTMLURL: raw.HTMLURL, SHA: raw.SHA}
	if raw.Encoding != "base64" {
		// Metadata alone: a directory, a file over the API's size, or a
		// submodule.
		out.Encoding = raw.Encoding
		return out, nil
	}
	data, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\n", "", "\r", "", " ", "").Replace(raw.Content))
	if err != nil {
		return out, err
	}
	out.Encoding = "base64"
	out.Text, out.Binary = decodeText(data)
	return out, nil
}

// PullRequest reads one pull request.
func (c *Client) PullRequest(ctx context.Context, fullName string, number int) (pullRequest, error) {
	var pr pullRequest
	err := c.get(ctx, fmt.Sprintf("/repos/%s/pulls/%d", fullName, number), &pr)
	return pr, err
}

// PullRequestDiff reads a pull request's patch, the diff GitHub makes of
// it.
func (c *Client) PullRequestDiff(ctx context.Context, fullName string, number int) (string, error) {
	return c.text(ctx, fmt.Sprintf("/repos/%s/pulls/%d", fullName, number), "application/vnd.github.v3.diff")
}

// PullRequestFiles reads the files a pull request changes.
func (c *Client) PullRequestFiles(ctx context.Context, fullName string, number int) ([]pullFile, error) {
	var files []pullFile
	err := c.get(ctx, fmt.Sprintf("/repos/%s/pulls/%d/files?per_page=100", fullName, number), &files)
	return files, err
}

// Issue reads one issue.
func (c *Client) Issue(ctx context.Context, fullName string, number int) (issue, error) {
	var is issue
	err := c.get(ctx, fmt.Sprintf("/repos/%s/issues/%d", fullName, number), &is)
	return is, err
}

// WorkflowRuns reads a repository's workflow runs, the newest first.
func (c *Client) WorkflowRuns(ctx context.Context, fullName string) ([]workflowRun, error) {
	var answer struct {
		Total int           `json:"total_count"`
		Runs  []workflowRun `json:"workflow_runs"`
	}
	err := c.get(ctx, "/repos/"+fullName+"/actions/runs?per_page=40", &answer)
	return answer.Runs, err
}

// RunJobs reads the jobs of a workflow run.
func (c *Client) RunJobs(ctx context.Context, fullName string, run int64) ([]job, error) {
	var answer struct {
		Total int   `json:"total_count"`
		Jobs  []job `json:"jobs"`
	}
	err := c.get(ctx, fmt.Sprintf("/repos/%s/actions/runs/%d/jobs?per_page=50", fullName, run), &answer)
	return answer.Jobs, err
}

// JobLogs reads a job's log as text.
func (c *Client) JobLogs(ctx context.Context, fullName string, job int64) (string, error) {
	return c.text(ctx, fmt.Sprintf("/repos/%s/actions/jobs/%d/logs", fullName, job), "application/vnd.github+json")
}

// nowRFC3339 is the moment GitHub's API writes timestamps in.
func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
