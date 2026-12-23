package ahead

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestAReadAheadLogsNothingButTheErrorsOfAWholeAnswer(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	plain := slog.New(Quiet(slog.NewTextHandler(&out, nil)))
	for name, log := range map[string]*slog.Logger{"plain": plain, "with a value": plain.With("a", 1), "in a group": plain.WithGroup("g")} {
		ctx, end := Bind(t.Context())
		defer end()
		out.Reset()
		log.WarnContext(ctx, "under", "b", 2)
		log.ErrorContext(ctx, "broken", "b", 2)
		Miss(ctx)
		log.WarnContext(ctx, "under", "b", 2)
		log.ErrorContext(ctx, "under", "b", 2)
		log.WarnContext(t.Context(), "elsewhere", "b", 2)
		log.Warn("alone", "b", 2)
		got := out.String()
		if strings.Count(got, "\n") != 3 || !strings.Contains(got, "msg=broken") || strings.Contains(got, "msg=under") {
			t.Errorf("%s: logged %q, want the error of a whole answer and what was logged elsewhere", name, got)
		}
	}
}
