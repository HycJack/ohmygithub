package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// load builds the resources each page shows. None of them loads before the
// page is opened, and every one loads again when the session's epoch
// changes, so refresh and switching accounts take effect everywhere.
//
// Each answer is kept on disk under a name that says what it is, so the next
// run opens on it: a page shows its list at once and asks GitHub again only
// for an answer older than the cache allows.

// dirKey names a folder's listing: a repository's path at a version.
type dirKey struct {
	Repo, Path, Ref string
}

// readmeKey names the README a repository shows, and the language tab that
// picked it.
type readmeKey struct {
	Repo, Preferred string
}

// logKey names a workflow job's log.
type logKey struct {
	Repo string
	Job  int64
}

// readmeDoc is a README as the code tab shows it: its text, and the name of
// the file it came from, empty when GitHub's own endpoint answered.
type readmeDoc struct {
	Name string
	Text string
}
func (s *session) load(cx *core.Scope) {
	epoch := s.epoch.Get
	sig := s.cl
	// The account is read once, here on the graph's goroutine: the names a
	// resource caches its answer under are made on the goroutine that asks
	// GitHub, where the settings may not be read.
	account := s.accountTag()

	s.me = lazy(cx, s, s.signedIn, epoch, func(time.Time) string { return "me:" + account },
		func(ctx context.Context) (user, error) {
			return sig.User(ctx)
		})

	s.notifs = lazyKeyed(cx, s, s.gateAny(pagePulse, pageInbox), epoch, s.inboxAll.Get,
		func(all bool, _ time.Time) string { return fmt.Sprintf("notifications:%s:all=%t", account, all) },
		func(ctx context.Context, all bool) ([]notification, error) {
			return sig.Notifications(ctx, all)
		})

	type pullKey struct{ State, Scope string }
	s.pulls = lazyKeyed(cx, s, s.gate(pagePulls), epoch, func() pullKey {
		return pullKey{State: s.pullState.Get(), Scope: s.pullScope.Get()}
	}, func(k pullKey, _ time.Time) string {
		return fmt.Sprintf("pulls:%s:state=%s:scope=%s", account, k.State, k.Scope)
	}, func(ctx context.Context, k pullKey) ([]searchItem, error) {
		items, _, err := sig.SearchIssues(ctx, "is:pr "+stateClause(k.State)+scopeClause(k.Scope))
		return items, err
	})

	s.pulseReviews = lazy(cx, s, s.gate(pagePulse), epoch,
		func(time.Time) string { return "pulse:reviews:" + account },
		func(ctx context.Context) ([]searchItem, error) {
			items, _, err := sig.SearchIssues(ctx, "is:pr is:open review-requested:@me")
			return items, err
		})
	s.pulseAssigned = lazy(cx, s, s.gate(pagePulse), epoch,
		func(time.Time) string { return "pulse:assigned:" + account },
		func(ctx context.Context) ([]searchItem, error) {
			items, _, err := sig.SearchIssues(ctx, "is:issue is:open assignee:@me")
			return items, err
		})

	type issueKey struct{ State, Scope string }
	s.issues = lazyKeyed(cx, s, s.gate(pageIssues), epoch, func() issueKey {
		return issueKey{State: s.issueState.Get(), Scope: s.issueScope.Get()}
	}, func(k issueKey, _ time.Time) string {
		return fmt.Sprintf("issues:%s:state=%s:scope=%s", account, k.State, k.Scope)
	}, func(ctx context.Context, k issueKey) ([]searchItem, error) {
		items, _, err := sig.SearchIssues(ctx, "is:issue "+stateClause(k.State)+scopeClause(k.Scope))
		return items, err
	})

	s.repos = lazyKeyed(cx, s, s.gateAny(pageRepos, pageActions), epoch, s.repoTab.Get,
		func(tab string, _ time.Time) string { return "repos:" + account + ":" + tab },
		func(ctx context.Context, tab string) ([]repo, error) {
			if tab == "starred" {
				return sig.Starred(ctx)
			}
			return sig.MyRepos(ctx)
		})

	s.found = lazyKeyed(cx, s, s.gate(pageRepos), epoch, s.repoSearch.Get,
		func(query string, _ time.Time) string { return "found:" + account + ":" + query },
		func(ctx context.Context, query string) ([]repo, error) {
			if strings.TrimSpace(query) == "" {
				return nil, nil
			}
			items, _, err := sig.SearchRepos(ctx, query)
			return items, err
		})

	s.starred = lazy(cx, s, s.gate(pageStars), epoch,
		func(time.Time) string { return "starred:" + account },
		func(ctx context.Context) ([]repo, error) {
			return sig.Starred(ctx)
		})

	s.runs = lazyKeyed(cx, s, s.gate(pageActions), epoch, s.actionsAt.Get,
		func(fullName string, _ time.Time) string { return "runs:" + fullName },
		func(ctx context.Context, fullName string) ([]workflowRun, error) {
			if fullName == "" {
				return nil, nil
			}
			return sig.WorkflowRuns(ctx, fullName)
		})

	selected := func(kind string) func() bool {
		return func() bool {
			t := s.sel.Get()
			return t.Kind == kind && t.Repo != ""
		}
	}
	subject := func() target { return s.sel.Get() }

	s.pullDetail = lazyKeyed(cx, s, selected(kindPull), epoch, subject,
		func(t target, _ time.Time) string { return fmt.Sprintf("pull:%s#%d", t.Repo, t.Number) },
		func(ctx context.Context, t target) (pullRequest, error) {
			return sig.PullRequest(ctx, t.Repo, t.Number)
		})
	s.pullDiff = lazyKeyed(cx, s, selected(kindPull), epoch, subject,
		func(t target, _ time.Time) string { return fmt.Sprintf("diff:%s#%d", t.Repo, t.Number) },
		func(ctx context.Context, t target) (string, error) {
			return sig.PullRequestDiff(ctx, t.Repo, t.Number)
		})
	s.pullFiles = lazyKeyed(cx, s, selected(kindPull), epoch, subject,
		func(t target, _ time.Time) string { return fmt.Sprintf("files:%s#%d", t.Repo, t.Number) },
		func(ctx context.Context, t target) ([]pullFile, error) {
			return sig.PullRequestFiles(ctx, t.Repo, t.Number)
		})
	s.issueOne = lazyKeyed(cx, s, selected(kindIssue), epoch, subject,
		func(t target, _ time.Time) string { return fmt.Sprintf("issue:%s#%d", t.Repo, t.Number) },
		func(ctx context.Context, t target) (issue, error) {
			return sig.Issue(ctx, t.Repo, t.Number)
		})
	s.noticeOne = lazyKeyed(cx, s, func() bool {
		t := s.sel.Get()
		return t.Kind == kindNotice && t.Repo != "" && t.Number > 0
	}, epoch, subject,
		func(t target, _ time.Time) string { return fmt.Sprintf("issue:%s#%d", t.Repo, t.Number) },
		func(ctx context.Context, t target) (issue, error) {
			return sig.Issue(ctx, t.Repo, t.Number)
		})
	s.repoOne = lazyKeyed(cx, s, selected(kindRepo), epoch, subject,
		func(t target, _ time.Time) string { return "repo:" + t.Repo },
		func(ctx context.Context, t target) (repo, error) {
			return sig.Repo(ctx, t.Repo)
		})

	// The code tab reads the folder it shows and the file it opens, each
	// at the version its breadcrumb names, and the root's listing is what
	// picks the README: a repository is opened on its code, so only the
	// code tab's resources wait for it.
	codeOn := func() bool {
		return selected(kindRepo)() && s.repoView.Get() == repoTabCode
	}
	rootOn := func() bool {
		return codeOn() && s.codeRef.Get() == refDefault
	}
	readmeOn := func() bool {
		return selected(kindRepo)() && s.repoView.Get() == repoTabReadme
	}

	s.rootFiles = lazyKeyed(cx, s, rootOn, epoch, subject,
		func(t target, _ time.Time) string { return "tree:" + t.Repo + ":@" + s.codeRef.Get() },
		func(ctx context.Context, t target) ([]fileEntry, error) {
			return sig.RootContents(ctx, t.Repo, "")
		})
	s.dirFiles = lazyKeyed(cx, s, func() bool {
		return codeOn() && s.codePath.Get() != ""
	}, epoch, func() dirKey {
		return dirKey{Repo: s.sel.Get().Repo, Path: s.codePath.Get(), Ref: s.codeRef.Get()}
	}, func(k dirKey, _ time.Time) string {
		return fmt.Sprintf("tree:%s:%s@%s", k.Repo, k.Path, k.Ref)
	}, func(ctx context.Context, k dirKey) ([]fileEntry, error) {
		return sig.Contents(ctx, k.Repo, k.Path, k.Ref)
	})
	s.fileOne = lazyKeyed(cx, s, func() bool {
		return codeOn() && s.openFile.Get() != ""
	}, epoch, func() fileKey {
		return fileKey{Repo: s.sel.Get().Repo, Path: s.openFile.Get(), Ref: s.codeRef.Get()}
	}, func(k fileKey, _ time.Time) string {
		return fmt.Sprintf("file:%s:%s@%s", k.Repo, k.Path, k.Ref)
	}, func(ctx context.Context, k fileKey) (fileContent, error) {
		return sig.File(ctx, k.Repo, k.Path, k.Ref)
	})

	s.readmeChoice = lazyKeyed(cx, s, readmeOn, epoch, func() readmeKey {
		return readmeKey{Repo: s.sel.Get().Repo, Preferred: s.readmePick.Get()}
	}, func(k readmeKey, _ time.Time) string {
		return "readme:" + k.Repo + ":" + k.Preferred
	}, func(ctx context.Context, k readmeKey) (readmeDoc, error) {
		// The API's README endpoint answers the one GitHub shows, which
		// need not be the Chinese one a repository keeps beside it: the
		// tree says which READMEs there are, and the chosen one is read
		// from it. Without a tree, or without a README in it, the
		// endpoint's answer, which is the default branch's README, is.
		list, err := sig.Contents(ctx, k.Repo, "", "")
		if err == nil {
			if f, ok := chooseReadme(list, k.Preferred); ok && readmeReadable(f) {
				file, err := sig.File(ctx, k.Repo, f.Path, "")
				if err != nil {
					return readmeDoc{}, err
				}
				if file.Text != "" {
					return readmeDoc{Name: f.Name, Text: file.Text}, nil
				}
			}
		}
		text, err := sig.Readme(ctx, k.Repo, "")
		if err != nil {
			return readmeDoc{}, err
		}
		return readmeDoc{Text: text}, nil
	})
	s.starredNow = lazyKeyed(cx, s, selected(kindRepo), epoch, subject,
		func(t target, _ time.Time) string { return "starred:" + t.Repo },
		func(ctx context.Context, t target) (bool, error) {
			return sig.StarredRepo(ctx, t.Repo)
		})
	s.jobs = lazyKeyed(cx, s, selected(kindRun), epoch, subject,
		func(t target, _ time.Time) string { return fmt.Sprintf("jobs:%s#%s", t.Repo, t.ID) },
		func(ctx context.Context, t target) ([]job, error) {
			id := parseID(t.ID)
			if id == 0 {
				return nil, nil
			}
			return sig.RunJobs(ctx, t.Repo, id)
		})
	s.logs = lazyKeyed(cx, s, func() bool {
		t := s.sel.Get()
		return t.Kind == kindRun && t.Repo != "" && s.logJob.Get() != 0
	}, epoch, func() logKey {
		return logKey{Repo: s.sel.Get().Repo, Job: s.logJob.Get()}
	}, func(k logKey, _ time.Time) string {
		return fmt.Sprintf("log:%s#%d", k.Repo, k.Job)
	}, func(ctx context.Context, k logKey) (string, error) {
		return sig.JobLogs(ctx, k.Repo, k.Job)
	})
}

// accountTag names the account the app asks as, so one account's cache is
// never shown while another's is in use. It reads the settings, so it belongs
// to the graph's goroutine: a resource names its cache with a tag read here,
// when the session is built, never from the goroutine that asks GitHub.
func (s *session) accountTag() string {
	if a := s.st.active(); a != nil {
		return a.Login
	}
	return "none"
}

// stateClause is what a state choice adds to a search.
func stateClause(state string) string {
	switch state {
	case "open":
		return "is:open "
	case "merged":
		return "is:merged "
	case "closed":
		return "is:closed "
	}
	return ""
}

// scopeClause is what a scope choice adds to a search.
func scopeClause(scope string) string {
	switch scope {
	case scopeReview:
		return "review-requested:@me "
	case scopeInvolved:
		return "involves:@me "
	case scopeMine:
		return "author:@me "
	case scopeAssigned:
		return "assignee:@me "
	case scopeMentions:
		return "mentions:@me "
	}
	return ""
}

// parseID reads the number an ID string holds, 0 when it holds none.
func parseID(text string) int64 {
	var v int64
	for _, r := range text {
		if r < '0' || r > '9' {
			return 0
		}
		v = v*10 + int64(r-'0')
	}
	return v
}
