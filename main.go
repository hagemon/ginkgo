package main

import (
	"os"

	"ginkgo/internal/cli"
	"ginkgo/internal/uiapp"
)

func main() {
	if handled, code := cli.MaybeRun(os.Args); handled {
		os.Exit(code)
	}

	uiapp.Run(
		embeddedAssets(),
		cli.ParseInitialTarget(os.Args),
		cli.HasStartupFlag(os.Args, "--post-update-refresh-cli"),
	)
}
