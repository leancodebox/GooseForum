package shadow

import (
	"slices"

	"github.com/spf13/cobra"
)

func (r *Registry) RegisterCommand(cmd *cobra.Command) {
	names := append([]string{cmd.Name()}, cmd.Aliases...)
	for i, name := range names {
		if name == "" || name == "help" {
			panic("shadow: invalid command name: " + name)
		}
		if slices.Contains(names[:i], name) || slices.ContainsFunc(r.commands, func(existing *cobra.Command) bool {
			return existing.Name() == name || existing.HasAlias(name)
		}) {
			panic("shadow: duplicate command name: " + name)
		}
	}
	r.commands = append(r.commands, cmd)
}

func (r *Registry) MountCommands(root *cobra.Command) {
	if len(r.commands) == 0 {
		return
	}
	group := &cobra.Command{Use: "shadow", Short: "Site-local commands"}
	group.AddCommand(r.commands...)
	root.AddCommand(group)
}
