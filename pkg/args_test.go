package pkg

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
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
		"charts/tmp-1/Chart.yaml":        {},
		"charts/tmp-1/sub/Chart.yaml":    {},
		"docs/README.md":                 {},
	}
}

// openFakeFS returns a replacement for [os.DirFS] that opens
// directories inside the fake file system.
func openFakeFS(t *testing.T, fsys fs.FS) func(dir string) fs.FS {
	return func(dir string) fs.FS {
		if dir == "." {
			// Not using [fs.Sub] here, as it would bypass wrappers such as [failReadDirFS]
			return fsys
		}
		sub, err := fs.Sub(fsys, dir)
		require.NoError(t, err)
		return sub
	}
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
			args: []string{"../testdata/helm-docs", "./"},
			want: []string{"../testdata/helm-docs", "./"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseArgs(tt.args, ParseArgsOptions{})
			require.NoError(t, err)
			testutil.Equal(t, tt.want, got)
		})
	}
}

func TestAssertIsDir(t *testing.T) {
	dir := testutil.CreateTempDir(t, "schema-check-dir-*")
	for _, name := range []string{"values.yaml", "values.YML", "Chart.lock"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0o644))
	}

	t.Run("dir", func(t *testing.T) {
		require.NoError(t, assertIsDir(dir))
	})

	t.Run("does not exist", func(t *testing.T) {
		p := filepath.Join(dir, "does-not-exist")
		err := assertIsDir(p)
		require.ErrorIs(t, err, fs.ErrNotExist)
		require.ErrorContains(t, err, fmt.Sprintf("directory %q: ", p))
		require.NotContains(t, err.Error(), "stat ", "path should not be repeated")
	})

	tests := []struct {
		name     string
		file     string
		wantHint bool
	}{
		{name: "yaml file", file: "values.yaml", wantHint: true},
		{name: "yml file with uppercase", file: "values.YML", wantHint: true},
		{name: "other file", file: "Chart.lock", wantHint: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := filepath.Join(dir, tt.file)
			want := fmt.Sprintf("%q is not a directory", p)
			if tt.wantHint {
				want += fmt.Sprintf(" (did you mean \"--values %s\"?)", p)
			}
			require.EqualError(t, assertIsDir(p), want)
		})
	}
}

func TestParseArgs_Recursive(t *testing.T) {
	dir := testutil.CreateTempDir(t, "schema-charts-*")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "charts", "a"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "workdir"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "charts", "a", "Chart.yaml"), nil, 0o644))
	t.Chdir(filepath.Join(dir, "workdir"))

	opts := ParseArgsOptions{Recursive: true, RecursiveMarkers: []string{"Chart.yaml"}}

	got, err := ParseArgs([]string{"../charts"}, opts)
	require.NoError(t, err)
	testutil.Equal(t, []string{"../charts/a"}, got, "relative path outside current dir")

	absCharts := filepath.ToSlash(filepath.Join(dir, "charts"))
	got, err = ParseArgs([]string{absCharts}, opts)
	require.NoError(t, err)
	testutil.Equal(t, []string{absCharts + "/a"}, got, "absolute path")

	t.Chdir(filepath.Join(dir, "charts"))
	got, err = ParseArgs(nil, opts)
	require.NoError(t, err)
	testutil.Equal(t, []string{"a"}, got, "no args searches current dir")
}

func TestFindCharts(t *testing.T) {
	tests := []struct {
		name string
		fsys fstest.MapFS
		args []string
		opts ParseArgsOptions
		want []string
	}{
		{
			name: "current dir",
			args: []string{"."},
			want: []string{".", "charts/a", "charts/b", "charts/b/charts/sub", "charts/tmp-1", "charts/tmp-1/sub"},
		},
		{
			name: "dir arg",
			args: []string{"charts"},
			want: []string{"charts/a", "charts/b", "charts/b/charts/sub", "charts/tmp-1", "charts/tmp-1/sub"},
		},
		{
			name: "multiple args are deduplicated",
			args: []string{"charts/b", "charts"},
			want: []string{"charts/b", "charts/b/charts/sub", "charts/a", "charts/tmp-1", "charts/tmp-1/sub"},
		},
		{
			name: "include hidden dirs",
			args: []string{"charts"},
			opts: ParseArgsOptions{Hidden: true},
			want: []string{"charts/.hidden", "charts/a", "charts/b", "charts/b/charts/sub", "charts/tmp-1", "charts/tmp-1/sub"},
		},
		{
			name: "hidden dir as arg",
			args: []string{"charts/.hidden"},
			want: []string{"charts/.hidden"},
		},
		{
			name: "version control dirs are skipped, even with hidden dirs",
			fsys: fstest.MapFS{
				"a/Chart.yaml":          {},
				".git/Chart.yaml":       {},
				".git/sub/Chart.yaml":   {},
				".jj/Chart.yaml":        {},
				".my-hidden/Chart.yaml": {},
			},
			args: []string{"."},
			opts: ParseArgsOptions{Hidden: true},
			want: []string{".my-hidden", "a"},
		},
		{
			// highly unlikely, but a user could still use ".git" if they
			// mention it explicitly: "helm schema -r .git"
			// which this test case checks for
			name: "version control dir as arg",
			fsys: fstest.MapFS{
				".git/Chart.yaml":     {},
				".git/sub/Chart.yaml": {},
			},
			args: []string{".git"},
			want: []string{".git", ".git/sub"},
		},
		{
			name: "exclude by name skips everything inside",
			args: []string{"charts"},
			opts: ParseArgsOptions{Exclude: []string{"tmp-1"}},
			want: []string{"charts/a", "charts/b", "charts/b/charts/sub"},
		},
		{
			name: "exclude with wildcard",
			args: []string{"charts"},
			opts: ParseArgsOptions{Exclude: []string{"tmp-*", "su?"}},
			want: []string{"charts/a", "charts/b"},
		},
		{
			name: "exclude only matches names, not paths",
			args: []string{"charts"},
			opts: ParseArgsOptions{Exclude: []string{"charts/tmp-1"}},
			want: []string{"charts/a", "charts/b", "charts/b/charts/sub", "charts/tmp-1", "charts/tmp-1/sub"},
		},
		{
			name: "exclude does not apply to arg",
			args: []string{"charts/tmp-1"},
			opts: ParseArgsOptions{Exclude: []string{"tmp-*"}},
			want: []string{"charts/tmp-1", "charts/tmp-1/sub"},
		},
		{
			name: "empty markers matches all dirs",
			args: []string{"charts"},
			opts: ParseArgsOptions{RecursiveMarkers: []string{}},
			want: []string{"charts", "charts/a", "charts/a/templates", "charts/b", "charts/b/charts", "charts/b/charts/sub", "charts/not-a-chart", "charts/tmp-1", "charts/tmp-1/sub"},
		},
		{
			name: "must contain all markers",
			args: []string{"charts"},
			opts: ParseArgsOptions{RecursiveMarkers: []string{"Chart.yaml", "values.yaml"}},
			want: []string{"charts/a"},
		},
		{
			name: "custom marker",
			args: []string{"."},
			opts: ParseArgsOptions{RecursiveMarkers: []string{"README.md"}},
			want: []string{"docs"},
		},
		{
			name: "symlinked chart dir is found, but not walked into",
			fsys: fstest.MapFS{
				"shared/common/Chart.yaml":     {},
				"shared/nested/sub/Chart.yaml": {},
				"charts/a/Chart.yaml":          {},
				"charts/common":                {Mode: fs.ModeSymlink, Data: []byte("../shared/common")},
				"charts/nested":                {Mode: fs.ModeSymlink, Data: []byte("../shared/nested")},
				"charts/file-link":             {Mode: fs.ModeSymlink, Data: []byte("a/Chart.yaml")},
				"charts/broken-link":           {Mode: fs.ModeSymlink, Data: []byte("does-not-exist")},
			},
			args: []string{"charts"},
			want: []string{"charts/a", "charts/common"},
		},
		{
			name: "excluded symlink does not skip the rest of the dir",
			fsys: fstest.MapFS{
				"shared/common/Chart.yaml": {},
				"charts/a/Chart.yaml":      {},
				"charts/common":            {Mode: fs.ModeSymlink, Data: []byte("../shared/common")},
				"charts/z/Chart.yaml":      {},
			},
			args: []string{"charts"},
			opts: ParseArgsOptions{Exclude: []string{"common"}},
			want: []string{"charts/a", "charts/z"},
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
			got, err := findCharts(openFakeFS(t, fsys), tt.args, opts)
			require.NoError(t, err)
			testutil.Equal(t, tt.want, got)
		})
	}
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

func TestFindCharts_Errors(t *testing.T) {
	tests := []struct {
		name      string
		fsys      fs.FS
		args      []string
		exclude   []string
		wantErr   string
		wantErrIs error
	}{
		{
			name:      "dir not found",
			fsys:      newChartsFS(),
			args:      []string{"does-not-exist"},
			wantErr:   `find charts in "does-not-exist": `,
			wantErrIs: fs.ErrNotExist,
		},
		{
			name:    "no charts found",
			fsys:    newChartsFS(),
			args:    []string{"docs"},
			wantErr: "no chart directories found",
		},
		{
			name:      "invalid exclude pattern",
			fsys:      newChartsFS(),
			exclude:   []string{"foo["},
			wantErr:   `invalid --exclude="foo[": `,
			wantErrIs: path.ErrBadPattern,
		},
		{
			name:    "fail reading dir",
			fsys:    failReadDirFS{MapFS: newChartsFS(), failDir: "charts/b"},
			args:    []string{"."},
			wantErr: `find charts in ".": readdir charts/b: dummy error`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := ParseArgsOptions{Recursive: true, RecursiveMarkers: []string{"Chart.yaml"}, Exclude: tt.exclude}
			_, err := findCharts(openFakeFS(t, tt.fsys), tt.args, opts)
			require.ErrorContains(t, err, tt.wantErr)
			if tt.wantErrIs != nil {
				require.ErrorIs(t, err, tt.wantErrIs)
			}
		})
	}
}
