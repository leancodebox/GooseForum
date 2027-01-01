// Package shadow assembles site-local extensions registered during Go initialization.
package shadow

import (
	"context"

	"github.com/leancodebox/GooseForum/app/http/routegroup"
	"github.com/spf13/cobra"
)

var Local Registry

type Registry struct {
	routes   []func(*routegroup.Group)
	commands []*cobra.Command
	workers  []func(context.Context)
}
