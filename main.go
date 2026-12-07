// GooseForum is a self-hosted forum platform built with Go, React, and Tailwind CSS.
package main

import (
	_ "github.com/leancodebox/GooseForum/app/bundles/logging"
	"github.com/leancodebox/GooseForum/app/console"
	"github.com/spf13/cobra"
)

// --go:generate go run generatetool/generatetool.go
//
// -- go:generate npm run --prefix actor build --emptyOutDir
//
//go:generate pnpm --dir resource build
func main() {
	// 注册静态资源
	cobra.CheckErr(console.Execute())
}
