package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/alecthomas/kong"

	"nvt/internal/nvt"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "1.0.0"

type cli struct {
	Install   installCmd   `cmd:"" name:"install" aliases:"i" help:"help.install"`
	Uninstall uninstallCmd `cmd:"" name:"uninstall" aliases:"ui,remove,rm" help:"help.uninstall"`
	Use       useCmd       `cmd:"" name:"use" aliases:"u" help:"help.use"`
	List      listCmd      `cmd:"" name:"list" aliases:"ls" help:"help.list"`

	Version kong.VersionFlag `name:"version" short:"v" help:"help.version"`

	Proxy string `name:"proxy" help:"help.proxy"`
}

type installCmd struct {
	Versions []string `arg:"" name:"version" help:"help.install.version"`
}

func (c *installCmd) Run() error {
	if len(c.Versions) == 0 {
		return errors.New(nvt.T("nvtm.install.usage"))
	}
	ctx := context.Background()
	for _, v := range c.Versions {
		if err := nvt.Install(ctx, v, os.Stdout); err != nil {
			return err
		}
	}
	return nil
}

type uninstallCmd struct {
	Versions []string `arg:"" name:"version" help:"help.uninstall.version"`
}

func (c *uninstallCmd) Run() error {
	if len(c.Versions) == 0 {
		return errors.New(nvt.T("nvtm.uninstall.usage"))
	}
	for _, v := range c.Versions {
		if err := nvt.Uninstall(v, os.Stdout); err != nil {
			return err
		}
	}
	return nil
}

type useCmd struct {
	Version string `arg:"" name:"version" help:"help.use.version"`
}

func (c *useCmd) Run() error {
	return nvt.Use(c.Version, os.Stdout)
}

type listCmd struct{}

func (c *listCmd) Run() error {
	return nvt.List(os.Stdout)
}

// localizedHelpPrinter resolves catalog IDs used as help text in the model.
func localizedHelpPrinter(options kong.HelpOptions, ctx *kong.Context) error {
	_ = kong.Visit(ctx.Model, func(v kong.Visitable, next kong.Next) error {
		switch node := v.(type) {
		case *kong.Node:
			node.Help = localizeHelp(node.Help)
		case *kong.Value:
			node.Help = localizeHelp(node.Help)
		}
		return next(nil)
	})
	return kong.DefaultHelpPrinter(options, ctx)
}

func localizeHelp(text string) string {
	if text == "" {
		return text
	}
	// Kong's built-in help flag is not part of our grammar.
	if text == "Show context-sensitive help." {
		return nvt.T("help.help")
	}
	return nvt.T(text)
}

func main() {
	// `nvt node/npm/npx ...` behaves exactly like the shim binaries.
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "node", "npm", "npx":
			os.Exit(nvt.RunShimAs(os.Args[1], os.Args[2:]))
		}
	}

	var command cli
	parser, err := kong.New(&command,
		kong.Name("nvt"),
		kong.Description(nvt.T("app.description")),
		kong.UsageOnError(),
		kong.Help(localizedHelpPrinter),
		kong.Vars{"version": fmt.Sprintf("nvt %s", version)},
		// Kong uses 80 for usage errors; use the more common 2 instead.
		kong.Exit(func(code int) {
			if code == 80 {
				code = 2
			}
			os.Exit(code)
		}),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "nvt:", err)
		os.Exit(1)
	}

	// Without arguments, print help.
	if len(os.Args) == 1 {
		os.Args = append(os.Args, "--help")
	}

	ctx, err := parser.Parse(os.Args[1:])
	parser.FatalIfErrorf(err)

	parser.FatalIfErrorf(nvt.ConfigureProxy(command.Proxy))
	parser.FatalIfErrorf(ctx.Run())
}
