package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"roderik/duckduck"
)

var (
	numResults                int
	newDuckSearchClientForCmd = func() client.SearchClient { return client.NewDuckDuckGoSearchClient() }
	// DuckCmd queries DuckDuckGo for keyword search and prints formatted results.
	DuckCmd = &cobra.Command{
		Use:   "duck [flags] <search terms>",
		Short: "Search DuckDuckGo for keyword results",
		Long: `Duck runs a keyword search on DuckDuckGo.com and prints
the top N results in a simple markdown-style snippet:

  ## RESULT 1
  url:     https://duckduckgo.com/
  title:   DuckDuckGo — Privacy, simplified.
  snippet: The search engine that doesn’t track you.

You can override how many results to return with --num (default 20).`,
		Example: `  # Search for “golang cobra”
  roderik duck cobra golang

  # Limit to 5 results
  roderik duck -m 5 privacy`,
		Args: cobra.MinimumNArgs(1),
		RunE: runDuck,
	}
)

func init() {
	RootCmd.AddCommand(DuckCmd)
	flags := DuckCmd.Flags()
	flags.IntVarP(&numResults, "num", "m", 20, "number of results to return")
}
func runDuck(cmd *cobra.Command, args []string) error {
	query := strings.Join(args, " ")
	result, err := searchDuck(query, numResults)
	if err != nil {
		if client.IsChallengeError(err) {
			return err
		}
		return fmt.Errorf("duck search failed: %w", err)
	}
	cmd.Println(result)
	return nil
}
func searchDuck(query string, num int) (string, error) {
	ddg := newDuckSearchClientForCmd()
	res, err := ddg.SearchLimited(query, num)
	if err != nil {
		return "", err
	}
	validResults := make([]client.Result, 0, len(res))
	for _, result := range res {
		if strings.TrimSpace(result.FormattedUrl) == "" &&
			strings.TrimSpace(result.Title) == "" &&
			strings.TrimSpace(result.Snippet) == "" {
			continue
		}
		validResults = append(validResults, result)
	}
	if len(validResults) == 0 {
		return fmt.Sprintf("duck search found no results for %q.", strings.TrimSpace(query)), nil
	}
	var sb strings.Builder
	for i, r := range validResults {
		sb.WriteString(fmt.Sprintf("## RESULT %d\n", i+1))
		sb.WriteString(fmt.Sprintf("url:     %s\n", r.FormattedUrl))
		sb.WriteString(fmt.Sprintf("title:   %s\n", r.Title))
		sb.WriteString(fmt.Sprintf("snippet: %s\n", r.Snippet))
	}
	return sb.String(), nil
}
