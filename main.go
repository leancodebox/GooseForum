// GooseForum is a self-hosted forum platform built with Go, React, and Tailwind CSS.
package main

import (
	_ "github.com/leancodebox/GooseForum/app/bundles/logging"
	"github.com/leancodebox/GooseForum/app/console"
	"github.com/spf13/cobra"
)

//go:generate pnpm --dir resource build
func main() {
	cobra.CheckErr(console.Execute())
}
