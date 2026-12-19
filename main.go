package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime/debug"
	"strings"

	"github.com/losisin/helm-values-schema-json/v3/internal/clilog"
	"github.com/losisin/helm-values-schema-json/v3/pkg"
	"github.com/mattn/go-colorable"
)

// This is set by goreleaser using ldflags
var Version string

// Using variable to allow mocking this during tests
var osExit = os.Exit

func main() {
	cmd := pkg.NewCmd()
	cmd.Version = getVersion()
	pkg.HTTPLoaderDefaultUserAgent = fmt.Sprintf("helm-values-schema-json/%s", cmd.Version)
	pkg.HTTPLoaderDefaultVersion = cmd.Version

	cmd.SetOut(os.Stdout)
	cmd.SetErr(os.Stderr)

	stderr := colorable.NewColorableStderr()
	color := clilog.ShouldColor(os.Getenv, os.Stderr.Fd())
	logger := slog.New(clilog.NewHandler(stderr, &clilog.HandlerOptions{
		Level:      slog.LevelInfo,
		Color:      color, // can be overridden by --color flag
		Hyperlinks: color && clilog.ShouldHyperlink(os.Getenv, stderr),
		Width:      clilog.TerminalWidth(os.Stderr.Fd()),
		ReplaceAttr: func(a slog.Attr) slog.Attr {
			switch a.Key {
			case "took", "size", "diff", "url", "path", "ptr", "source", "cache", "refs", "err", "error":
				a.Key = ""
			}
			return a
		},
	}))
	slog.SetDefault(logger)
	ctx := clilog.WithContext(context.Background(), logger)

	if err := cmd.ExecuteContext(ctx); err != nil {
		if !errors.Is(err, pkg.ErrExit) {
			logger.Error("Error", "error", err)
		}
		osExit(1)
	}
}

func getVersion() string {
	if Version != "" {
		return "v" + strings.TrimPrefix(Version, "v")
	}
	return getVersionFromBuildInfo(debug.ReadBuildInfo())
}

func getVersionFromBuildInfo(info *debug.BuildInfo, ok bool) string {
	if !ok {
		return "(devel)" // same string used by Go when running `go run .`
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	var revision string
	var dirty bool
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			dirty = setting.Value == "true"
		}
	}
	if revision != "" {
		if dirty {
			return revision + "-dirty"
		}
		return revision
	}
	return "(devel)"
}
