package ghprs

import (
	"context"
	"errors"
	"slices"
	"testing"
)

const sample = `[
 {"author":{"login":"cosarara","type":"User"},"isDraft":false,"number":232,
  "repository":{"name":"a","nameWithOwner":"primait/a"},"title":"Feature","url":"https://github.com/primait/a/pull/232"},
 {"author":{"login":"dependabot[bot]","type":"Bot"},"isDraft":false,"number":175,
  "repository":{"name":"b","nameWithOwner":"primait/b"},"title":"bump","url":"https://github.com/primait/b/pull/175"},
 {"author":{"login":"someone","type":"User"},"isDraft":true,"number":3,
  "repository":{"name":"c","nameWithOwner":"other/c"},"title":"WIP","url":"https://github.com/other/c/pull/3"}
]`

func TestFetchAndFilter(t *testing.T) {
	var gotArgs []string
	run := func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte(sample), nil
	}
	prs, err := Fetch(context.Background(), run, Query{SkipDrafts: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(prs) != 3 || prs[0].Repo != "primait/a" || prs[0].Author != "cosarara" {
		t.Fatalf("unexpected parse: %+v", prs)
	}
	if !slices.Contains(gotArgs, "user-review-requested:@me") || !slices.Contains(gotArgs, "--draft=false") {
		t.Fatalf("unexpected args: %v", gotArgs)
	}

	kept := Filter(prs, []string{"Dependabot[bot]"}, true)
	if len(kept) != 1 || kept[0].Number != 232 {
		t.Fatalf("filter kept %+v", kept)
	}
	if kept := Filter(prs, nil, false); len(kept) != 3 {
		t.Fatalf("empty filter dropped PRs: %+v", kept)
	}
}

func TestArgsTeamsAndOrgs(t *testing.T) {
	args := Args(Query{IncludeTeams: true, Orgs: []string{"primait", "opsidao"}})
	for _, want := range []string{"--review-requested=@me", "--owner=primait", "--owner=opsidao"} {
		if !slices.Contains(args, want) {
			t.Errorf("missing %q in %v", want, args)
		}
	}
	if slices.Contains(args, "user-review-requested:@me") || slices.Contains(args, "--draft=false") {
		t.Errorf("unexpected args %v", args)
	}
}

func TestSearchURL(t *testing.T) {
	got := SearchQuery(Query{SkipDrafts: true, Orgs: []string{"primait"}}, []string{"dependabot[bot]", " ", "someone"})
	want := "is:pr is:open archived:false user-review-requested:@me draft:false user:primait -author:app/dependabot -author:someone"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if got := SearchQuery(Query{IncludeTeams: true}, nil); got != "is:pr is:open archived:false review-requested:@me" {
		t.Fatalf("teams query: %q", got)
	}
	u := SearchURL(Query{}, []string{"dependabot[bot]"})
	if u != "https://github.com/pulls?q=is%3Apr+is%3Aopen+archived%3Afalse+user-review-requested%3A%40me+-author%3Aapp%2Fdependabot" {
		t.Fatalf("url: %s", u)
	}
}

func TestFetchError(t *testing.T) {
	run := func(context.Context, ...string) ([]byte, error) { return nil, errors.New("boom") }
	if _, err := Fetch(context.Background(), run, Query{}); err == nil {
		t.Fatal("expected error")
	}
}
