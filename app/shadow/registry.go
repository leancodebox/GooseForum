// Package shadow assembles site-local extensions registered during Go initialization.
package shadow

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
)

var Local Registry

type Registry struct {
	routes   []func(*gin.RouterGroup)
	commands []*cobra.Command
	workers  []func(context.Context)
}
