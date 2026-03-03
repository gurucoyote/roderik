package cmd

import (
	"errors"
	"strings"
	"testing"

	client "roderik/duckduck"
)

type stubDuckSearchClient struct {
	searchLimited func(query string, limit int) ([]client.Result, error)
}

func (s stubDuckSearchClient) Search(query string) ([]client.Result, error) {
	return s.SearchLimited(query, 0)
}

func (s stubDuckSearchClient) SearchLimited(query string, limit int) ([]client.Result, error) {
	if s.searchLimited == nil {
		return nil, nil
	}
	return s.searchLimited(query, limit)
}

func TestSearchDuckFiltersBlankResults(t *testing.T) {
	prev := newDuckSearchClientForCmd
	t.Cleanup(func() { newDuckSearchClientForCmd = prev })
	newDuckSearchClientForCmd = func() client.SearchClient {
		return stubDuckSearchClient{
			searchLimited: func(query string, limit int) ([]client.Result, error) {
				if query != "test query" {
					t.Fatalf("unexpected query %q", query)
				}
				if limit != 3 {
					t.Fatalf("unexpected limit %d", limit)
				}
				return []client.Result{
					{},
					{FormattedUrl: "https://example.com", Title: "Example", Snippet: "Snippet"},
				}, nil
			},
		}
	}

	out, err := searchDuck("test query", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(out, "url:     \ntitle:   \nsnippet:") {
		t.Fatalf("unexpected blank result block: %q", out)
	}
	if !strings.Contains(out, "https://example.com") {
		t.Fatalf("expected non-blank result block, got %q", out)
	}
}

func TestSearchDuckReturnsNoResultsMessage(t *testing.T) {
	prev := newDuckSearchClientForCmd
	t.Cleanup(func() { newDuckSearchClientForCmd = prev })
	newDuckSearchClientForCmd = func() client.SearchClient {
		return stubDuckSearchClient{
			searchLimited: func(query string, limit int) ([]client.Result, error) {
				return []client.Result{{}, {}}, nil
			},
		}
	}

	out, err := searchDuck("nothing", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, `duck search found no results for "nothing".`) {
		t.Fatalf("unexpected output %q", out)
	}
}

func TestSearchDuckPropagatesSearchErrors(t *testing.T) {
	prev := newDuckSearchClientForCmd
	t.Cleanup(func() { newDuckSearchClientForCmd = prev })
	newDuckSearchClientForCmd = func() client.SearchClient {
		return stubDuckSearchClient{
			searchLimited: func(query string, limit int) ([]client.Result, error) {
				return nil, errors.New("boom")
			},
		}
	}

	_, err := searchDuck("fails", 1)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected propagated error, got %v", err)
	}
}
