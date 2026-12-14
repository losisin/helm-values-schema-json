package pkg

import (
	"bytes"
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLint(t *testing.T) {
	validValues := []string{"../testdata/lint/values.yaml"}

	tests := []struct {
		name      string
		config    *Config
		opts      LintOptions
		wantErr   string
		wantErrIs error
		wantLogs  string
	}{
		{
			name:     "no issues",
			config:   &Config{Values: validValues, Draft: 2020, Indent: 4},
			wantLogs: " ✓ No issues found\n",
		},
		{
			name:   "unknown fields warn",
			config: &Config{Values: validValues, Draft: 2020, Indent: 4},
			opts:   LintOptions{ConfigPath: "../testdata/lint/unknown.yaml"},
			wantLogs: "" +
				" ⚠ line 4: field fooBar is not a known config field\n" +
				" ⚠ line 6: field unknownNested is not a known config field\n" +
				" ⚠ Found 2 warning(s)\n",
		},
		{
			name:      "unknown fields strict",
			config:    &Config{Values: validValues, Draft: 2020, Indent: 4},
			opts:      LintOptions{Strict: true, ConfigPath: "../testdata/lint/unknown.yaml"},
			wantErrIs: ErrExit,
			wantLogs: "" +
				" ⚠ line 4: field fooBar is not a known config field\n" +
				" ⚠ line 6: field unknownNested is not a known config field\n" +
				" ✗ Found 2 warning(s)  true\n",
		},
		{
			name:    "input parse error",
			config:  &Config{Values: []string{"../testdata/lint/values-bad.yaml"}, Draft: 2020, Indent: 4},
			wantErr: `invalid type, must be one of:`,
		},
		{
			name:    "malformed config",
			config:  &Config{Values: validValues, Draft: 2020, Indent: 4},
			opts:    LintOptions{ConfigPath: "../testdata/lint/malformed.yaml"},
			wantErr: "parse config file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, logs := contextWithLogBuffer(t)
			err := Lint(ctx, tt.config, tt.opts)
			switch {
			case tt.wantErr != "":
				assert.ErrorContains(t, err, tt.wantErr)
			case tt.wantErrIs != nil:
				assert.ErrorIs(t, err, tt.wantErrIs)
			default:
				require.NoError(t, err)
			}
			testutil.Equal(t, tt.wantLogs, logs.String())
		})
	}
}

func TestLintConfigUnknownFields(t *testing.T) {
	tests := []struct {
		name         string
		path         string
		wantWarnings int
		wantErr      string
	}{
		{name: "empty path", path: ""},
		{name: "missing file", path: "../testdata/lint/does-not-exist.yaml"},
		{name: "empty file", path: "../testdata/lint/empty.yaml"},
		{name: "all known", path: "../testdata/lint/valid-config.yaml"},
		{name: "unknown fields", path: "../testdata/lint/unknown.yaml", wantWarnings: 2},
		{name: "malformed", path: "../testdata/lint/malformed.yaml", wantErr: "parse config file"},
		{name: "type mismatch is a hard error", path: "../testdata/lint/type-mismatch.yaml", wantErr: "parse config file"},
		{name: "path is a directory", path: "../testdata/lint", wantErr: "read config file"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			warnings, err := lintConfigUnknownFields(tt.path)
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Len(t, warnings, tt.wantWarnings)
		})
	}
}

func TestUnknownFieldWarning(t *testing.T) {
	got, ok := unknownFieldWarning("line 4: field fooBar not found in type pkg.Config")
	assert.True(t, ok)
	assert.Equal(t, "line 4: field fooBar is not a known config field", got)

	got, ok = unknownFieldWarning("line 2: cannot unmarshal !!str into int")
	assert.False(t, ok)
	assert.Equal(t, "line 2: cannot unmarshal !!str into int", got)
}

func TestLintCmd(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantErr   string
		wantErrIs error
	}{
		{
			name: "valid config",
			args: []string{"lint", "--config", "../testdata/lint/valid-config.yaml"},
		},
		{
			name:      "unknown fields strict fails",
			args:      []string{"lint", "--config", "../testdata/lint/unknown.yaml", "--strict"},
			wantErrIs: ErrExit,
		},
		{
			name:    "input parse error",
			args:    []string{"lint", "--config", "../testdata/lint/bad-config.yaml"},
			wantErr: `invalid type, must be one of:`,
		},
		{
			name:    "config load error",
			args:    []string{"lint", "--config", "../testdata/lint/malformed.yaml"},
			wantErr: "load config file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := NewCmd()
			var buf bytes.Buffer
			cmd.SetOut(&buf)
			cmd.SetErr(&buf)
			cmd.SetArgs(tt.args)
			ctx := contextWithTestLogger(t)
			err := cmd.ExecuteContext(ctx)
			switch {
			case tt.wantErr != "":
				assert.ErrorContains(t, err, tt.wantErr)
			case tt.wantErrIs != nil:
				assert.ErrorIs(t, err, tt.wantErrIs)
			default:
				assert.NoError(t, err)
			}
		})
	}
}
