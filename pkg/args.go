package pkg

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/pflag"
)

// registerParseArgsFlags registers the flags that control which chart directories to run in.
// These are intentionally not part of [Config], as they decide which config files to load.
func registerParseArgsFlags(fs *pflag.FlagSet, opts *ParseArgsOptions) {
	fs.BoolVarP(&opts.Recursive, "recursive", "r", false, "Look for chart directories recursively inside the current or provided directories,\ni.e directories that contain all of the '--recursive-markers' files.")
	fs.StringSliceVar(&opts.RecursiveMarkers, "recursive-markers", []string{"Chart.yaml"}, "Files that '--recursive' searches for when picking directories.\nSet to empty (--recursive-markers=\"\") to use all nested directories.")
	fs.BoolVarP(&opts.Hidden, "hidden", "H", false, "Include hidden directories (dirs that start with a dot, e.g '.my-hidden-dir/') when using '--recursive'.\nVersion control directories like '.git' are always skipped.")
	fs.StringSliceVar(&opts.Exclude, "exclude", nil, "Directory names to skip when using '--recursive', e.g '--exclude=node_modules,vendor'.\nSupports wildcards like 'tmp-*', which are matched against the directory name only.")
}

// ParseArgsOptions controls how [ParseArgs] turns CLI arguments into chart directories.
//
// These are only settable via CLI flags, and not via the config file,
// as the config file is loaded per chart directory after the directories have been found.
type ParseArgsOptions struct {
	Recursive        bool
	RecursiveMarkers []string
	Hidden           bool
	Exclude          []string
}

// ParseArgs takes the input CLI arguments and returns a list of chart directories.
// No arguments is the same as the current directory.
//
// When using [ParseArgsOptions.Recursive], the arguments are directories
// to look for chart directories in.
func ParseArgs(args []string, opts ParseArgsOptions) ([]string, error) {
	if len(args) == 0 {
		args = []string{"."}
	}
	for _, dir := range args {
		if err := assertIsDir(dir); err != nil {
			return nil, err
		}
	}
	if !opts.Recursive {
		return args, nil
	}
	// Intentionally not using [os.Root], as the arguments come from the user,
	// and are allowed to point anywhere, e.g "../charts" or "/abs/path".
	return findCharts(os.DirFS, args, opts)
}

func assertIsDir(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		// Unwrap the [fs.PathError], as it repeats the path in the message
		if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
			err = pathErr.Err
		}
		return fmt.Errorf("directory %q: %w", dir, err)
	}
	if info.IsDir() {
		return nil
	}
	switch strings.ToLower(filepath.Ext(dir)) {
	case ".yaml", ".yml":
		return fmt.Errorf("%q is not a directory (did you mean \"--values %s\"?)", dir, dir)
	default:
		return fmt.Errorf("%q is not a directory", dir)
	}
}

// findCharts looks for chart directories recursively inside the given directories.
//
// Symlinked chart directories are found, but symlinks are not walked into,
// meaning symlink loops are not a concern.
func findCharts(openFS func(dir string) fs.FS, dirs []string, opts ParseArgsOptions) ([]string, error) {
	for _, pattern := range opts.Exclude {
		if _, err := path.Match(pattern, ""); err != nil {
			return nil, fmt.Errorf("invalid --exclude=%q: %w", pattern, err)
		}
	}

	var charts []string
	for _, dir := range dirs {
		fsys := openFS(dir)
		err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case !isDir(fsys, p, d):
				return nil
			case p != "." && opts.isExcluded(d.Name()):
				if d.IsDir() {
					return fs.SkipDir
				}
				// Not returning [fs.SkipDir] for symlinks, as that would skip the rest of the parent dir
				return nil
			case !dirContainsAllMarkers(fsys, p, opts.RecursiveMarkers):
				return nil
			}
			chart := path.Join(filepath.ToSlash(dir), p)
			if !slices.Contains(charts, chart) {
				charts = append(charts, chart)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("find charts in %q: %w", dir, err)
		}
	}

	if len(charts) == 0 {
		return nil, fmt.Errorf("no chart directories found")
	}
	return charts, nil
}

// isDir reports whether the entry is a directory, or a symlink to a directory.
func isDir(fsys fs.FS, p string, d fs.DirEntry) bool {
	if d.Type()&fs.ModeSymlink != 0 {
		info, err := fs.Stat(fsys, p)
		return err == nil && info.IsDir()
	}
	return d.IsDir()
}

// vcsDirs are directories of version control systems, which are always
// skipped when looking for charts, even when including hidden directories,
// as they can be large and won't contain the user's charts.
var vcsDirs = []string{".bzr", ".git", ".hg", ".jj", ".svn", "_darcs"}

// isExcluded reports whether a directory should be skipped, based on its name.
func (opts ParseArgsOptions) isExcluded(name string) bool {
	if slices.Contains(vcsDirs, name) {
		return true
	}
	if !opts.Hidden && strings.HasPrefix(name, ".") {
		return true
	}
	return slices.ContainsFunc(opts.Exclude, func(pattern string) bool {
		// Error is ignored, as the patterns are validated in [findCharts]
		matched, _ := path.Match(pattern, name)
		return matched
	})
}

func dirContainsAllMarkers(fsys fs.FS, dir string, markers []string) bool {
	if len(markers) == 0 {
		return true
	}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return false
	}
	for _, marker := range markers {
		if !slices.ContainsFunc(entries, func(entry fs.DirEntry) bool { return entry.Name() == marker }) {
			return false
		}
	}
	return true
}
