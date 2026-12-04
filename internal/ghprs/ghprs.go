// Package ghprs fetches pull requests awaiting the user's review via the gh CLI.
package ghprs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os/exec"
	"strings"
)

type PR struct {
	URL    string
	Title  string
	Number int
	Repo   string
	Author string
	Draft  bool
}

type Query struct {
	IncludeTeams bool
	SkipDrafts   bool
	Orgs         []string
}

// SearchLimit is the maximum number of PRs fetched per check.
const SearchLimit = 100

// Runner executes gh with the given args and returns stdout.
type Runner func(ctx context.Context, args ...string) ([]byte, error)

// ExecGH runs the real gh binary.
func ExecGH(ctx context.Context, args ...string) ([]byte, error) {
	log.Printf("exec: gh %s", strings.Join(args, " "))
	cmd := exec.CommandContext(ctx, "gh", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("gh: %s", firstLine(msg))
		}
		return nil, fmt.Errorf("gh: %w", err)
	}
	return out, nil
}

func Args(q Query) []string {
	args := []string{"search", "prs"}
	if q.IncludeTeams {
		args = append(args, "--review-requested=@me")
	} else {
		// No dedicated flag exists for direct-only requests; pass the qualifier.
		args = append(args, "user-review-requested:@me")
	}
	args = append(args, "--state=open", "--archived=false", fmt.Sprintf("--limit=%d", SearchLimit))
	if q.SkipDrafts {
		args = append(args, "--draft=false")
	}
	for _, o := range q.Orgs {
		args = append(args, "--owner="+o)
	}
	return append(args, "--json=url,title,number,repository,author,isDraft")
}

type searchResult struct {
	URL        string `json:"url"`
	Title      string `json:"title"`
	Number     int    `json:"number"`
	IsDraft    bool   `json:"isDraft"`
	Repository struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"repository"`
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
}

func Fetch(ctx context.Context, run Runner, q Query) ([]PR, error) {
	out, err := run(ctx, Args(q)...)
	if err != nil {
		return nil, err
	}
	var results []searchResult
	if err := json.Unmarshal(out, &results); err != nil {
		return nil, fmt.Errorf("parsing gh output: %w", err)
	}
	prs := make([]PR, 0, len(results))
	for _, r := range results {
		prs = append(prs, PR{
			URL:    r.URL,
			Title:  r.Title,
			Number: r.Number,
			Repo:   r.Repository.NameWithOwner,
			Author: r.Author.Login,
			Draft:  r.IsDraft,
		})
	}
	return prs, nil
}

// Filter drops PRs by excluded authors (case-insensitive) and, if requested,
// drafts.
func Filter(prs []PR, excludeAuthors []string, skipDrafts bool) []PR {
	excluded := make(map[string]bool, len(excludeAuthors))
	for _, a := range excludeAuthors {
		excluded[strings.ToLower(strings.TrimSpace(a))] = true
	}
	kept := make([]PR, 0, len(prs))
	for _, pr := range prs {
		if excluded[strings.ToLower(pr.Author)] || (skipDrafts && pr.Draft) {
			continue
		}
		kept = append(kept, pr)
	}
	return kept
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// SearchQuery returns the GitHub search query equivalent to Fetch followed by
// Filter, for use on github.com.
func SearchQuery(q Query, excludeAuthors []string) string {
	terms := []string{"is:pr", "is:open", "archived:false"}
	if q.IncludeTeams {
		terms = append(terms, "review-requested:@me")
	} else {
		terms = append(terms, "user-review-requested:@me")
	}
	if q.SkipDrafts {
		terms = append(terms, "draft:false")
	}
	for _, o := range q.Orgs {
		terms = append(terms, "user:"+o)
	}
	for _, a := range excludeAuthors {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		// Bot accounts are matched as "app/<name>" in GitHub search.
		if name, ok := strings.CutSuffix(a, "[bot]"); ok {
			a = "app/" + name
		}
		terms = append(terms, "-author:"+a)
	}
	return strings.Join(terms, " ")
}

// SearchURL links to the pull request search page showing the same PRs the
// app considers pending.
func SearchURL(q Query, excludeAuthors []string) string {
	return "https://github.com/pulls?q=" + url.QueryEscape(SearchQuery(q, excludeAuthors))
}
