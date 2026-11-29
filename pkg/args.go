package pkg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/spf13/pflag"
)

// registerParseArgsFlags registers the flags that control which chart directories to run in.
// These are intentionally not part of [Config], as they decide which config files to load.
func registerParseArgsFlags(fs *pflag.FlagSet, opts *ParseArgsOptions) {
	fs.BoolVarP(&opts.Recursive, "recursive", "r", false, "Look for chart directories recursively.\nArguments are then glob patterns to find directories that contain all of the '--recursive-markers' files.\nUsing '--recursive' with no arguments implies the glob pattern '**/'")
	fs.StringSliceVar(&opts.RecursiveMarkers, "recursive-markers", []string{"Chart.yaml"}, "Marker files a directory must contain to be treated as a chart when using '--recursive'.\nSet to empty (--recursive-markers=\"\") to use all directories that match the glob patterns.")
	fs.BoolVarP(&opts.Hidden, "hidden", "H", false, "Include hidden directories (dirs that start with a dot, e.g '.my-hidden-dir/') when using --recursive.")
	fs.BoolVar(&opts.NoGitIgnore, "no-gitignore", false, "Disable Git integration when using '--recursive', meaning '.gitignore' files will not be respected.")
}

// ParseArgsOptions controls how [ParseArgs] turns CLI arguments into chart directories.
//
// These are only settable via CLI flags, and not via the config file,
// as the config file is loaded per chart directory after the directories have been found.
type ParseArgsOptions struct {
	Recursive        bool
	RecursiveMarkers []string
	Hidden           bool
	NoGitIgnore      bool
}

// NewIgnorer returns the [Ignorer] to use when looking for chart directories
// inside a file system opened from the given directory.
func (opts ParseArgsOptions) NewIgnorer(fsys fs.FS, dir string) Ignorer {
	if opts.NoGitIgnore {
		return NopIgnorer{}
	}
	return NewGitIgnorer(fsys, dir)
}

// ParseArgs takes the input CLI arguments and returns a list of chart directories.
//
// When using [ParseArgsOptions.Recursive], the arguments are glob patterns
// (with double-star support) of directories to search for charts in.
func ParseArgs(ctx context.Context, args []string, opts ParseArgsOptions) ([]string, error) {
	if !opts.Recursive {
		if len(args) == 0 {
			return []string{"."}, nil
		}
		return args, nil
	}
	return NewWalker(opts).WalkArgs(ctx, args)
}

// Walker looks for chart directories recursively.
type Walker struct {
	Dirs []string
	Opts ParseArgsOptions

	// OpenFS opens a directory as a file system. Defaults to [os.DirFS].
	OpenFS func(dir string) fs.FS
	// NewIgnorer returns the [Ignorer] for a file system opened by [Walker.OpenFS].
	// Defaults to [ParseArgsOptions.NewIgnorer].
	NewIgnorer func(fsys fs.FS, dir string) Ignorer
	// SameFile reports whether two directories are the same, used to detect
	// symlink loops and directories found via multiple paths. Defaults to [os.SameFile].
	SameFile func(a, b fs.FileInfo) bool

	// found contains the info of each directory in [Walker.Dirs]
	found []fs.FileInfo
}

func NewWalker(opts ParseArgsOptions) *Walker {
	return &Walker{
		Opts: opts,
		// Intentionally not using [os.Root], as the arguments come from the user,
		// and are allowed to point anywhere, e.g "../charts" or "/abs/path".
		// Symlinks pointing outside the argument directory are allowed too.
		OpenFS:     os.DirFS,
		NewIgnorer: opts.NewIgnorer,
		SameFile:   os.SameFile,
	}
}

// WalkArgs walks all arguments, and returns the found chart directories.
// No arguments is the same as the current directory.
func (w *Walker) WalkArgs(ctx context.Context, args []string) ([]string, error) {
	if len(args) == 0 {
		args = []string{"."}
	}
	for _, arg := range args {
		if err := w.WalkArg(ctx, arg); err != nil {
			return nil, fmt.Errorf("walk directories using glob patterns: %w", err)
		}
	}
	if len(w.Dirs) == 0 {
		return nil, fmt.Errorf("no matching directories found")
	}
	return w.Dirs, nil
}

// WalkArg walks a single argument, and adds the found chart directories to [Walker.Dirs].
func (w *Walker) WalkArg(ctx context.Context, arg string) error {
	globOptions := []doublestar.GlobOption{
		doublestar.WithFailOnPatternNotExist(),
		doublestar.WithFailOnIOErrors(),
	}
	if !w.Opts.Hidden {
		globOptions = append(globOptions, doublestar.WithNoHidden())
	}

	// Not using a trailing slash ("**/") to only match directories,
	// as then doublestar doesn't support skipping directories via [doublestar.SkipDir].
	//
	// The base dir is split from the pattern, as [fs.FS] doesn't support
	// paths like "../charts" or "/abs/path". Same as [doublestar.FilepathGlob].
	base, pattern := doublestar.SplitPattern(path.Join(filepath.ToSlash(arg), "**"))
	fsys := w.OpenFS(filepath.FromSlash(base))
	ignorer := w.NewIgnorer(fsys, base)

	return doublestar.GlobWalk(fsys, pattern, func(p string, d fs.DirEntry) error {
		isSymlink := d.Type()&fs.ModeSymlink != 0
		if !d.IsDir() && !isSymlink {
			return nil
		}
		// Follows symlinks
		info, err := fs.Stat(fsys, p)
		if err != nil || !info.IsDir() {
			// Broken symlink, or symlink to a file
			return nil
		}

		dir := path.Join(base, p)
		switch {
		case isSymlink && w.isSymlinkLoop(fsys, p, info),
			ignorer.IsIgnored(ctx, p):
			return doublestar.SkipDir
		case !isValidDirectory(fsys, p, w.Opts.RecursiveMarkers):
			return nil
		case slices.Contains(w.Dirs, dir), w.isFound(info):
			// Already found via another argument, or via a symlink.
			// Everything inside of it has then also already been walked.
			return doublestar.SkipDir
		}
		w.Dirs = append(w.Dirs, dir)
		w.found = append(w.found, info)
		return nil
	}, globOptions...)
}

func (w *Walker) isFound(info fs.FileInfo) bool {
	return slices.ContainsFunc(w.found, func(found fs.FileInfo) bool {
		return w.SameFile(found, info)
	})
}

// isSymlinkLoop reports whether the symlinked directory points to itself
// or one of its parent directories, which would make the walk never end.
//
// Loops pointing to a parent outside of the file system are only detected
// on the second lap, when the symlink itself shows up as a parent.
// Any directories found on that extra lap are skipped by [Walker.isFound].
func (w *Walker) isSymlinkLoop(fsys fs.FS, symlink string, target fs.FileInfo) bool {
	for dir := path.Dir(symlink); ; dir = path.Dir(dir) {
		if info, err := fs.Stat(fsys, dir); err == nil && w.SameFile(target, info) {
			return true
		}
		if dir == "." {
			return false
		}
	}
}

func isValidDirectory(fsys fs.FS, dir string, markers []string) bool {
	if len(markers) == 0 {
		return true
	}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return false
	}
	for _, marker := range markers {
		if !entriesContains(entries, marker) {
			return false
		}
	}
	return true
}

func entriesContains(entries []fs.DirEntry, basename string) bool {
	for _, entry := range entries {
		if entry.Name() == basename {
			return true
		}
	}
	return false
}

// Ignorer decides which directories to skip when looking for chart directories.
type Ignorer interface {
	IsIgnored(ctx context.Context, path string) bool
}

// NopIgnorer is an [Ignorer] that doesn't ignore anything.
type NopIgnorer struct{}

var _ Ignorer = NopIgnorer{}

// IsIgnored implements [Ignorer].
func (NopIgnorer) IsIgnored(context.Context, string) bool {
	return false
}

// DummyIgnorer is a dummy implementation of [Ignorer] meant to be
// used in tests.
type DummyIgnorer struct {
	IsIgnoredFunc func(ctx context.Context, path string) bool
}

var _ Ignorer = DummyIgnorer{}

// IsIgnored implements [Ignorer].
func (d DummyIgnorer) IsIgnored(ctx context.Context, path string) bool {
	return d.IsIgnoredFunc(ctx, path)
}

// GitIgnorer is an [Ignorer] that respects ".gitignore" files by using
// "git check-ignore". Git is run inside each checked directory, so directories
// from different Git repositories (or outside of any repository) are handled
// separately. It does nothing if Git is not installed.
type GitIgnorer struct {
	fsys fs.FS
	// dir is the directory that fsys was opened from, used to run Git in
	dir string
	// ignoredByDir caches the ignored entries of each directory
	ignoredByDir map[string][]string
	// inRepo caches which directories are inside a Git repository
	inRepo   map[string]bool
	disabled bool

	// checkIgnore runs "git check-ignore". Can be replaced in tests to not depend on Git.
	checkIgnore func(ctx context.Context, dir string, stdin []byte) ([]byte, error)
}

var _ Ignorer = &GitIgnorer{}

// NewGitIgnorer returns a [GitIgnorer] for a file system opened from the given directory,
// e.g using [os.DirFS]. The directory may be relative to the current working directory.
func NewGitIgnorer(fsys fs.FS, dir string) *GitIgnorer {
	return &GitIgnorer{
		fsys:         fsys,
		dir:          filepath.ToSlash(dir),
		ignoredByDir: make(map[string][]string),
		inRepo:       make(map[string]bool),
		checkIgnore:  gitCheckIgnore,
	}
}

// IsIgnored implements [Ignorer].
//
// The path must use forward slashes, as it's a path inside the [fs.FS].
func (g *GitIgnorer) IsIgnored(ctx context.Context, p string) bool {
	if g.disabled {
		return false
	}
	p = path.Clean(p)
	if p == "." {
		return false
	}
	dir := path.Dir(p)
	if g.IsIgnored(ctx, dir) {
		// Everything inside an ignored directory is also ignored,
		// so no need to ask Git again
		return true
	}
	ignored, ok := g.ignoredByDir[dir]
	if !ok {
		// Check all entries of the directory at once, as the walker
		// will most likely ask about the siblings next
		ignored = g.checkDir(ctx, dir)
		g.ignoredByDir[dir] = ignored
	}
	return slices.Contains(ignored, p)
}

// checkDir returns the ignored entries of a directory.
//
// Must be called on the parent directory before its subdirectories,
// which [GitIgnorer.IsIgnored] takes care of.
func (g *GitIgnorer) checkDir(ctx context.Context, dir string) []string {
	entries, err := fs.ReadDir(g.fsys, dir)
	if err != nil {
		// Errors from reading directories are reported by the walker instead
		return nil
	}

	// Only Git can tell if the root directory is in a repository, as the
	// repository root may be in a parent directory outside of the [fs.FS].
	// Subdirectories are in a repository if their parent is, or if they
	// contain a ".git" entry (a nested repository or a submodule).
	// This avoids running Git in every directory when not using Git at all.
	if dir != "." && !g.inRepo[path.Dir(dir)] && !entriesContains(entries, ".git") {
		return nil
	}

	var stdin bytes.Buffer
	for _, entry := range entries {
		stdin.WriteString(entry.Name())
		stdin.WriteByte(0)
	}

	output, err := g.checkIgnore(ctx, path.Join(g.dir, dir), stdin.Bytes())
	if err != nil {
		var exitErr interface{ ExitCode() int }
		switch {
		case errors.As(err, &exitErr) && exitErr.ExitCode() == 1:
			// None of the entries are ignored
			g.inRepo[dir] = true
		case errors.Is(err, exec.ErrNotFound):
			// Git is not installed, so there are no .gitignore files to respect
			g.disabled = true
		}
		// Other errors, such as exit code 128 when not inside a Git repository,
		// only mean that nothing is ignored in this directory
		return nil
	}
	g.inRepo[dir] = true

	var ignored []string
	for name := range strings.SplitSeq(string(output), "\x00") {
		if name != "" {
			ignored = append(ignored, path.Join(dir, name))
		}
	}
	return ignored
}

// Ensures that [GitIgnorer.checkDir] can read the exit code of the default [gitCheckIgnore]
var _ interface{ ExitCode() int } = &exec.ExitError{}

// gitCheckIgnore runs "git check-ignore" inside the directory, with NUL-separated
// paths (relative to the directory) as stdin, and returns the NUL-separated
// ignored paths.
func gitCheckIgnore(ctx context.Context, dir string, stdin []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", "check-ignore", "-z", "--stdin")
	cmd.Dir = filepath.FromSlash(dir)
	cmd.Stdin = bytes.NewReader(stdin)
	return cmd.Output()
}
