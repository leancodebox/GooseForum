package console

import (
	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/console/cmd"
	"github.com/leancodebox/GooseForum/app/service/eventhandlers"
	"github.com/leancodebox/GooseForum/app/shadow"
	_ "github.com/leancodebox/GooseForum/shadow" // Load site-local registrations.
	"github.com/spf13/cobra"
)

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:           "gooseforum",
	SilenceErrors: true,
	Short:         "GooseForum command line tools",
	Long:          `GooseForum`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if err := sharedcache.ConfigureFromPreferences(); err != nil {
			return err
		}
		if err := clientbroadcast.Start(); err != nil {
			return err
		}
		// Initialize the event bus for commands that publish domain events.
		handlers := append(eventhandlers.Handlers(), shadow.Local.EventHandlers()...)
		return eventbus.Start(handlers...)
	},
	// Run: runWeb,
}

func init() {
	rootCmd.AddCommand(CmdServe)
	rootCmd.AddCommand(cmd.GetCommands()...)
	shadow.Local.MountCommands(rootCmd)
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() error {
	defer closer.CloseAll() // 执行所有注册的关闭逻辑
	return rootCmd.Execute()
}
