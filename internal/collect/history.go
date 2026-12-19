package collect

import (
	"context"
	"fmt"
	"strings"

	"github.com/livetheoogway/aisha/internal/history"
	"github.com/livetheoogway/aisha/internal/redact"
)

// History is tier 1: recent commands of this session, redacted.
type History struct {
	Store *history.Store
	N     int
}

// Name implements Collector.
func (*History) Name() string { return "recent commands ([exit] cmd, oldest first)" }

// Collect implements Collector.
func (h *History) Collect(ctx context.Context, in Input) (string, error) {
	es, err := h.Store.Recent(ctx, in.Session, h.N)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, e := range es {
		fmt.Fprintf(&b, "[%d] %s\n", e.Exit, redact.String(e.Cmd))
	}
	return b.String(), nil
}
