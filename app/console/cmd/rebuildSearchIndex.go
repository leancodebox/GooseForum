package cmd

import (
	"fmt"

	"github.com/leancodebox/GooseForum/app/bundles/connect/meiliconnect"
	"github.com/leancodebox/GooseForum/app/service/usersearchservice"

	"github.com/leancodebox/GooseForum/app/service/searchservice"
	"github.com/spf13/cobra"
)

func init() {
	cmd := &cobra.Command{
		Use:       "rebuild-search-index [topics|users|all]",
		Args:      cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs),
		ValidArgs: []string{"topics", "users", "all"},
		Short:     "Rebuild Meilisearch indexes (default: topics)",
		RunE:      runRebuildSearchIndex,
	}
	appendCommand(cmd)
}

func runRebuildSearchIndex(cmd *cobra.Command, args []string) error {
	if !meiliconnect.IsConfigured() {
		fmt.Fprintln(cmd.OutOrStdout(), "Meilisearch is disabled; skipping rebuild.")
		return nil
	}
	target := "topics"
	if len(args) > 0 {
		target = args[0]
	}
	if target == "users" || target == "all" {
		count, err := usersearchservice.Rebuild(cmd.Context())
		if err != nil {
			return fmt.Errorf("rebuild Meilisearch user index: %w", err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Meilisearch user index rebuilt: %d users.\n", count)
		if target == "users" {
			return nil
		}
	}

	fmt.Println("Rebuilding Meilisearch topic index...")
	result, err := searchservice.BuildMeilisearchIndex()
	if err != nil {
		return fmt.Errorf("rebuild Meilisearch topic index: %w", err)
	}
	fmt.Printf("Meilisearch topic index rebuilt: processed %d topics.\n", result.ProcessedCount)
	return nil
}
