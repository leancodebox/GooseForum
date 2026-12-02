package cmd

import (
	"fmt"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/service/emailactivationservice"
	"github.com/leancodebox/GooseForum/app/service/topicunseenservice"
	"github.com/spf13/cobra"
)

func init() {
	var apply bool
	command := &cobra.Command{
		Use:   "import-badger-state [badger-dir ...]",
		Short: "Preview or import existing topic and activation state into Redis",
		Long:  "Stop Badger writers before importing. With no paths, use badger.path. Pass --apply to write to an unused Redis state namespace.",
		RunE: func(command *cobra.Command, paths []string) error {
			rules := []sharedcache.StateImportRule{
				{Prefix: topicunseenservice.TrackingStatePrefix, Merge: topicunseenservice.MergeTrackingState},
				{Prefix: topicunseenservice.VisitStatePrefix, Merge: topicunseenservice.MergeVisitState},
				{Prefix: emailactivationservice.ResendStatePrefix, Merge: emailactivationservice.MergeResendState},
			}
			result, err := sharedcache.ImportBadgerState(command.Context(), paths, rules, apply)
			if err != nil {
				return err
			}
			for _, rule := range rules {
				fmt.Fprintf(command.OutOrStdout(), "%s %d eligible source records\n", rule.Prefix, result.Eligible[rule.Prefix])
			}
			if apply {
				fmt.Fprintf(command.OutOrStdout(), "Imported %d Redis state records.\n", result.Imported)
			} else {
				fmt.Fprintln(command.OutOrStdout(), "Preview only. Use --apply to import.")
			}
			return nil
		},
	}
	command.Flags().BoolVar(&apply, "apply", false, "Write the migrated state to Redis")
	appendCommand(command)
}
