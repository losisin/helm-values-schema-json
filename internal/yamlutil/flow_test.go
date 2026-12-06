package yamlutil

import (
	"errors"
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestMarshalFlow(t *testing.T) {
	t.Parallel()

	t.Run("bad marshaler", func(t *testing.T) {
		badMarshal := DummyMarshaler{Err: errors.New("bad marshaler")}
		_, err := MarshalFlow(badMarshal)
		require.ErrorContains(t, err, "bad marshaler")
	})

	t.Run("bad value", func(t *testing.T) {
		_, err := MarshalFlow(func() {})
		require.ErrorContains(t, err, "marshal yaml: cannot marshal type: func()")
	})

	tests := []struct {
		name  string
		value any
		want  string
	}{
		{"resources", map[string]any{
			"limits":   map[string]any{},
			"requests": map[string]any{"memory": "1Gi"},
		}, `{limits: {}, requests: {memory: 1Gi}}`},
		{"empty map", map[string]any{}, "{}"},
		{"nil map", map[string]any(nil), "{}"},
		{"string", "hello", "hello"},
		{"quoted string", "{repo}", "'{repo}'"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := MarshalFlow(tc.value)
			require.NoError(t, err)
			testutil.Equal(t, tc.want, string(got))
		})
	}
}
