package pkg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/losisin/helm-values-schema-json/v2/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newChartsFS returns a fake file system with a mix of chart directories
// and non-chart directories, used in the tests below.
func newChartsFS() fstest.MapFS {
	return fstest.MapFS{
		"Chart.yaml":                     {},
		"charts/a/Chart.yaml":            {},
		"charts/a/values.yaml":           {},
		"charts/a/templates/deploy.yaml": {},
		"charts/b/Chart.yaml":            {},
		"charts/b/charts/sub/Chart.yaml": {},
		"charts/not-a-chart/values.yaml": {},
		"charts/.hidden/Chart.yaml":      {},
		"charts/ignored/Chart.yaml":      {},
		"charts/ignored/sub/Chart.yaml":  {},
		"docs/README.md":                 {},
	}
}

// dirWithID returns a directory entry for a [fstest.MapFS] with an ID,
// used by [sameFileByID] to fake [os.SameFile].
func dirWithID(id string) *fstest.MapFile {
	return &fstest.MapFile{Mode: fs.ModeDir | 0o755, Sys: id}
}

// sameFileByID fakes [os.SameFile] for [fstest.MapFS], where directories
// are the same if they have the same ID from [dirWithID].
func sameFileByID(a, b fs.FileInfo) bool {
	return a.Sys() != nil && a.Sys() == b.Sys()
}

// newTestWalker returns a [Walker] that walks the fake file system,
// and ignores the given paths.
//
// Fails the test if the ignorer is asked about anything inside an ignored dir,
// as that means the walker didn't skip it.
func newTestWalker(t *testing.T, fsys fs.FS, opts ParseArgsOptions, ignored ...string) *Walker {
	w := NewWalker(opts)
	w.OpenFS = func(dir string) fs.FS {
		if dir == "." {
			// Not using [fs.Sub] here, as it would bypass wrappers such as [failReadDirFS]
			return fsys
		}
		sub, err := fs.Sub(fsys, filepath.ToSlash(dir))
		require.NoError(t, err)
		return sub
	}
	w.NewIgnorer = func(_ fs.FS, base string) Ignorer {
		return DummyIgnorer{
			IsIgnoredFunc: func(_ context.Context, p string) bool {
				p = path.Join(base, p)
				for _, dir := range ignored {
					if strings.HasPrefix(p, dir+"/") {
						t.Errorf("walker did not skip ignored directory %q: was asked about %q", dir, p)
					}
				}
				return slices.Contains(ignored, p)
			},
		}
	}
	w.SameFile = sameFileByID
	return w
}

func TestParseArgs_NotRecursive(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "no args",
			args: nil,
			want: []string{"."},
		},
		{
			name: "args are used as-is",
			args: []string{"charts/a", "does-not-exist", "charts/*"},
			want: []string{"charts/a", "does-not-exist", "charts/*"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseArgs(t.Context(), tt.args, ParseArgsOptions{})
			require.NoError(t, err)
			testutil.Equal(t, tt.want, got)
		})
	}
}

func TestParseArgs_Recursive(t *testing.T) {
	dir := testutil.CreateTempDir(t, "schema-charts-*")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "charts", "a"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "workdir"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "charts", "a", "Chart.yaml"), nil, 0o644))
	t.Chdir(filepath.Join(dir, "workdir"))

	opts := ParseArgsOptions{
		Recursive:        true,
		RecursiveMarkers: []string{"Chart.yaml"},
		NoGitIgnore:      true, // don't shell out to git in tests
	}

	got, err := ParseArgs(t.Context(), []string{"../charts"}, opts)
	require.NoError(t, err)
	testutil.Equal(t, []string{"../charts/a"}, got, "relative path outside current dir")

	absCharts := filepath.ToSlash(filepath.Join(dir, "charts"))
	got, err = ParseArgs(t.Context(), []string{absCharts}, opts)
	require.NoError(t, err)
	testutil.Equal(t, []string{absCharts + "/a"}, got, "absolute path")
}

func TestWalker(t *testing.T) {
	tests := []struct {
		name    string
		fsys    fstest.MapFS
		args    []string
		opts    ParseArgsOptions
		ignored []string
		want    []string
	}{
		{
			name: "no args searches current dir",
			args: nil,
			want: []string{".", "charts/a", "charts/b", "charts/b/charts/sub", "charts/ignored", "charts/ignored/sub"},
		},
		{
			name: "dir arg",
			args: []string{"charts"},
			want: []string{"charts/a", "charts/b", "charts/b/charts/sub", "charts/ignored", "charts/ignored/sub"},
		},
		{
			name:    "skips ignored dirs and everything inside",
			args:    []string{"charts"},
			ignored: []string{"charts/ignored"},
			want:    []string{"charts/a", "charts/b", "charts/b/charts/sub"},
		},
		{
			name: "glob arg",
			args: []string{"charts/[ab]"},
			want: []string{"charts/a", "charts/b", "charts/b/charts/sub"},
		},
		{
			name: "doublestar glob arg",
			args: []string{"**/charts/*"},
			want: []string{"charts/a", "charts/b", "charts/b/charts/sub", "charts/ignored", "charts/ignored/sub"},
		},
		{
			name: "multiple args are deduplicated",
			args: []string{"charts/b", "charts"},
			want: []string{"charts/b", "charts/b/charts/sub", "charts/a", "charts/ignored", "charts/ignored/sub"},
		},
		{
			name: "include hidden dirs",
			args: []string{"charts"},
			opts: ParseArgsOptions{Hidden: true},
			want: []string{"charts/.hidden", "charts/a", "charts/b", "charts/b/charts/sub", "charts/ignored", "charts/ignored/sub"},
		},
		{
			name:    "empty markers matches all dirs",
			args:    []string{"charts"},
			opts:    ParseArgsOptions{RecursiveMarkers: []string{}},
			ignored: []string{"charts/ignored"},
			want:    []string{"charts", "charts/a", "charts/a/templates", "charts/b", "charts/b/charts", "charts/b/charts/sub", "charts/not-a-chart"},
		},
		{
			name: "must contain all markers",
			args: []string{"charts"},
			opts: ParseArgsOptions{RecursiveMarkers: []string{"Chart.yaml", "values.yaml"}},
			want: []string{"charts/a"},
		},
		{
			name: "custom marker",
			opts: ParseArgsOptions{RecursiveMarkers: []string{"README.md"}},
			want: []string{"docs"},
		},
		{
			name: "symlinked chart dir",
			fsys: fstest.MapFS{
				"shared/common/Chart.yaml": {},
				"charts/a/Chart.yaml":      {},
				"charts/common":            {Mode: fs.ModeSymlink, Data: []byte("../shared/common")},
				"charts/file-link":         {Mode: fs.ModeSymlink, Data: []byte("a/Chart.yaml")},
				"charts/broken-link":       {Mode: fs.ModeSymlink, Data: []byte("does-not-exist")},
			},
			args: []string{"charts"},
			want: []string{"charts/a", "charts/common"},
		},
		{
			name: "symlinked chart dir is only found once",
			fsys: fstest.MapFS{
				"charts/a":            dirWithID("a"),
				"charts/a/Chart.yaml": {},
				"charts/link-to-a":    {Mode: fs.ModeSymlink, Data: []byte("a")},
			},
			args: []string{"charts"},
			want: []string{"charts/a"},
		},
		{
			name: "symlink loop to parent",
			fsys: fstest.MapFS{
				"charts":              dirWithID("charts"),
				"charts/a/Chart.yaml": {},
				"charts/a/loop":       {Mode: fs.ModeSymlink, Data: []byte("../..")},
			},
			args: []string{"charts"},
			want: []string{"charts/a"},
		},
		{
			name: "symlink loop to itself",
			fsys: fstest.MapFS{
				"charts/a":            dirWithID("a"),
				"charts/a/Chart.yaml": {},
				"charts/a/loop":       {Mode: fs.ModeSymlink, Data: []byte(".")},
			},
			args: []string{"charts"},
			want: []string{"charts/a"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := tt.opts
			opts.Recursive = true
			if opts.RecursiveMarkers == nil {
				opts.RecursiveMarkers = []string{"Chart.yaml"}
			}
			fsys := tt.fsys
			if fsys == nil {
				fsys = newChartsFS()
			}
			got, err := newTestWalker(t, fsys, opts, tt.ignored...).WalkArgs(t.Context(), tt.args)
			require.NoError(t, err)
			testutil.Equal(t, tt.want, got)
		})
	}
}

func TestWalker_RealSymlinkLoop(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping because creating symlinks on Windows requires extra privileges")
	}
	dir := testutil.CreateTempDir(t, "schema-charts-*")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "charts", "a"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "charts", "a", "Chart.yaml"), nil, 0o644))
	require.NoError(t, os.Symlink("..", filepath.Join(dir, "charts", "a", "loop-to-parent")))
	require.NoError(t, os.Symlink(dir, filepath.Join(dir, "charts", "a", "loop-to-outside")))
	t.Chdir(dir)

	got, err := ParseArgs(t.Context(), []string{"charts"}, ParseArgsOptions{
		Recursive:        true,
		RecursiveMarkers: []string{"Chart.yaml"},
		NoGitIgnore:      true, // don't shell out to git in tests
	})
	require.NoError(t, err)
	testutil.Equal(t, []string{"charts/a"}, got)
}

// failReadDirFS fails when reading a specific directory.
type failReadDirFS struct {
	fstest.MapFS
	failDir string
}

func (f failReadDirFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == f.failDir {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("dummy error")}
	}
	return f.MapFS.ReadDir(name)
}

func TestWalker_Errors(t *testing.T) {
	tests := []struct {
		name      string
		fsys      fs.FS
		args      []string
		wantErr   string
		wantErrIs error
	}{
		{
			name:      "dir not found",
			fsys:      newChartsFS(),
			args:      []string{"does-not-exist"},
			wantErrIs: doublestar.ErrPatternNotExist,
		},
		{
			name:      "invalid glob",
			fsys:      newChartsFS(),
			args:      []string{"charts/["},
			wantErrIs: doublestar.ErrBadPattern,
		},
		{
			name:    "no charts found",
			fsys:    newChartsFS(),
			args:    []string{"docs"},
			wantErr: "no matching directories found",
		},
		{
			name:    "fail reading dir",
			fsys:    failReadDirFS{MapFS: newChartsFS(), failDir: "charts/b"},
			args:    []string{"char*"},
			wantErr: "walk directories using glob patterns: readdir charts/b: dummy error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := ParseArgsOptions{Recursive: true, RecursiveMarkers: []string{"Chart.yaml"}}
			_, err := newTestWalker(t, tt.fsys, opts).WalkArgs(t.Context(), tt.args)
			if tt.wantErrIs != nil {
				require.ErrorIs(t, err, tt.wantErrIs)
			} else {
				require.ErrorContains(t, err, tt.wantErr)
			}
		})
	}
}

func TestIsValidDirectory_ReadDirError(t *testing.T) {
	fsys := failReadDirFS{MapFS: newChartsFS(), failDir: "charts/a"}
	assert.False(t, isValidDirectory(fsys, "charts/a", []string{"Chart.yaml"}))
}

func TestParseArgsOptions_NewIgnorer(t *testing.T) {
	fsys := newChartsFS()

	ignorer := ParseArgsOptions{NoGitIgnore: true}.NewIgnorer(fsys, ".")
	testutil.Equal(t, Ignorer(NopIgnorer{}), ignorer)
	assert.False(t, ignorer.IsIgnored(t.Context(), "charts"))

	ignorer = ParseArgsOptions{}.NewIgnorer(fsys, ".")
	require.IsType(t, &GitIgnorer{}, ignorer)
}

type fakeExitError struct{ code int }

func (e fakeExitError) Error() string { return fmt.Sprintf("exit status %d", e.code) }
func (e fakeExitError) ExitCode() int { return e.code }

// fakeGit simulates "git check-ignore" for the given repositories,
// where each repository maps a directory to its ignored entries.
// Directories outside of the repositories fail like Git does with exit code 128.
type fakeGit struct {
	repos map[string][]string
	calls []string
}

func (f *fakeGit) checkIgnore(_ context.Context, dir string, stdin []byte) ([]byte, error) {
	f.calls = append(f.calls, dir+": "+strings.ReplaceAll(string(stdin), "\x00", " "))
	ignored, ok := f.repos[dir]
	switch {
	case !ok:
		return nil, fakeExitError{code: 128}
	case len(ignored) == 0:
		return nil, fakeExitError{code: 1}
	default:
		return []byte(strings.Join(ignored, "\x00") + "\x00"), nil
	}
}

func TestGitIgnorer(t *testing.T) {
	tests := []struct {
		name      string
		fsys      fstest.MapFS
		repos     map[string][]string
		want      map[string]bool
		wantCalls []string
	}{
		{
			name: "current dir is repo",
			fsys: newChartsFS(),
			repos: map[string][]string{
				".":      {"docs"},
				"charts": {"ignored"},
			},
			want: map[string]bool{
				".":                  false,
				"charts":             false,
				"docs":               true,
				"charts/ignored/":    true,
				"charts/ignored/sub": true,
				"charts/a":           false,
				"charts/b":           false,
			},
			wantCalls: []string{
				".: Chart.yaml charts docs ",
				"charts: .hidden a b ignored not-a-chart ",
			},
		},
		{
			name: "current dir is not a repo, but subdir is",
			fsys: fstest.MapFS{
				"foo/chart/Chart.yaml":       {},
				"foo/sub/deep/Chart.yaml":    {},
				"bar/.git/HEAD":              {},
				"bar/chart/Chart.yaml":       {},
				"bar/ignored/Chart.yaml":     {},
				"bar/sub/deep/Chart.yaml":    {},
				"bar/sub/ignored/Chart.yaml": {},
			},
			repos: map[string][]string{
				"bar":     {"ignored"},
				"bar/sub": {"ignored"},
			},
			want: map[string]bool{
				"foo/chart":       false,
				"foo/sub/deep":    false,
				"bar/chart":       false,
				"bar/ignored":     true,
				"bar/ignored/sub": true,
				"bar/sub/deep":    false,
				"bar/sub/ignored": true,
			},
			wantCalls: []string{
				// No Git calls for "foo/" and its subdirs, as they're not inside a repo
				".: bar foo ",
				"bar: .git chart ignored sub ",
				"bar/sub: deep ignored ",
			},
		},
		{
			name: "nested repo inside repo",
			fsys: fstest.MapFS{
				"chart/Chart.yaml":             {},
				"submodule/.git":               {}, // submodules use a .git file instead of dir
				"submodule/chart/Chart.yaml":   {},
				"submodule/ignored/Chart.yaml": {},
			},
			repos: map[string][]string{
				".":         {},
				"submodule": {"ignored"},
			},
			want: map[string]bool{
				"chart":             false,
				"submodule/chart":   false,
				"submodule/ignored": true,
			},
			wantCalls: []string{
				".: chart submodule ",
				"submodule: .git chart ignored ",
			},
		},
		{
			name:      "missing dir",
			fsys:      newChartsFS(),
			repos:     map[string][]string{".": {}},
			want:      map[string]bool{"does-not-exist/foo": false},
			wantCalls: []string{".: Chart.yaml charts docs "},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			git := &fakeGit{repos: tt.repos}
			ignorer := NewGitIgnorer(tt.fsys, ".")
			ignorer.checkIgnore = git.checkIgnore

			var logs bytes.Buffer
			ctx := ContextWithLogger(t.Context(), NewLogger(&logs))

			// Map iteration order is random, so sort to get predictable Git calls
			for _, p := range slices.Sorted(maps.Keys(tt.want)) {
				testutil.Equal(t, tt.want[p], ignorer.IsIgnored(ctx, p), p)
			}
			testutil.Equal(t, tt.wantCalls, git.calls, "git calls")
			testutil.Equal(t, false, ignorer.disabled, "disabled")
			testutil.Equal(t, "", logs.String(), "logs")
		})
	}
}

func TestGitIgnorer_GitNotInstalled(t *testing.T) {
	var calls int
	ignorer := NewGitIgnorer(newChartsFS(), ".")
	ignorer.checkIgnore = func(context.Context, string, []byte) ([]byte, error) {
		calls++
		return nil, &exec.Error{Name: "git", Err: exec.ErrNotFound}
	}
	var logs bytes.Buffer
	ctx := ContextWithLogger(t.Context(), NewLogger(&logs))

	assert.False(t, ignorer.IsIgnored(ctx, "charts"))
	assert.True(t, ignorer.disabled, "disabled")

	// Git must not be called again
	assert.False(t, ignorer.IsIgnored(ctx, "charts/a"))
	testutil.Equal(t, 1, calls, "calls")
	testutil.Equal(t, "", logs.String(), "logs")
}

func TestGitCheckIgnore_NotFound(t *testing.T) {
	// Makes sure the real Git can't be found, so we don't shell out to it
	t.Setenv("PATH", "")

	_, err := gitCheckIgnore(t.Context(), ".", nil)
	require.ErrorIs(t, err, exec.ErrNotFound)
}

func TestGitCheckIgnore_FakeGit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping because the fake git executable is a shell script")
	}

	tests := []struct {
		name         string
		script       string
		stdin        string
		want         string
		wantExitCode int
	}{
		{
			name: "runs in dir with stdin",
			// Prints the working directory, followed by the stdin
			script: "#!/bin/sh\npwd -P\ncat\n",
			stdin:  "foo\x00bar\x00",
			want:   "{dir}\nfoo\x00bar\x00",
		},
		{
			name:         "exit code",
			script:       "#!/bin/sh\necho 'fatal: not a git repository' >&2\nexit 128\n",
			wantExitCode: 128,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Fake "git" executable, so we don't shell out to the real Git
			binDir := testutil.CreateTempDir(t, "schema-fake-git-*")
			require.NoError(t, os.WriteFile(filepath.Join(binDir, "git"), []byte(tt.script), 0o700))
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

			dir, err := filepath.EvalSymlinks(testutil.CreateTempDir(t, "schema-git-dir-*"))
			require.NoError(t, err)

			got, err := gitCheckIgnore(t.Context(), dir, []byte(tt.stdin))
			if tt.wantExitCode != 0 {
				var exitErr interface{ ExitCode() int }
				require.ErrorAs(t, err, &exitErr)
				testutil.Equal(t, tt.wantExitCode, exitErr.ExitCode(), "exit code")
				return
			}
			require.NoError(t, err)
			testutil.Equal(t, strings.ReplaceAll(tt.want, "{dir}", dir), string(got))
		})
	}
}
