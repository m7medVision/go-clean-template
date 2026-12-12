package query_test

import (
	"context"
	"testing"

	flagentity "github.com/m7medvision/go-clean-template/internal/entity/flag"
	"github.com/m7medvision/go-clean-template/internal/usecase/flags/query"
	"github.com/m7medvision/go-clean-template/pkg/flags/flagstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetFlags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		values map[string]bool
		want   flagentity.FlagValues
	}{
		{"defaults", nil, flagentity.FlagValues{TaskAttributes: flagentity.FlagTaskAttributes().Default}},
		{"off", map[string]bool{flagentity.FlagTaskAttributes().Key: false}, flagentity.FlagValues{}},
		{"on", map[string]bool{flagentity.FlagTaskAttributes().Key: true}, flagentity.FlagValues{TaskAttributes: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := query.GetFlagsHandler{Flags: flagstest.New(t, tt.values)}.
				Handle(context.Background(), query.GetFlags{UserID: "u1"})

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
