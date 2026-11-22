package servererrors

import (
	"context"
	"log/slog"
)

// LogHandler wraps a log handler so every line at ERROR or above is also
// reported. With a nil reporter it returns next unchanged: nothing at all is
// added when reporting is off.
//
// next must not be slog.Default().Handler() while this is made the default:
// the standard library's default handler writes through the log package,
// which slog.SetDefault points back at the new default, and the first line
// deadlocks. Give it a handler of its own (slog.NewTextHandler(os.Stderr, …)).
func LogHandler(next slog.Handler, r *Reporter) slog.Handler {
	if r == nil {
		return next
	}
	return &logHandler{next: next, r: r}
}

type logHandler struct {
	next   slog.Handler
	r      *Reporter
	attrs  []slog.Attr
	prefix string // the open groups, "a.b."
}

func (h *logHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *logHandler) Handle(ctx context.Context, record slog.Record) error {
	err := h.next.Handle(ctx, record)
	if record.Level >= slog.LevelError {
		if h.prefix != "" {
			// Attributes inside groups keep their dotted names in the report.
			grouped := slog.NewRecord(record.Time, record.Level, record.Message, record.PC)
			record.Attrs(func(attr slog.Attr) bool {
				attr.Key = h.prefix + attr.Key
				grouped.AddAttrs(attr)
				return true
			})
			record = grouped
		}
		h.r.capture(record, h.attrs)
	}
	return err
}

func (h *logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := *h
	out.next = h.next.WithAttrs(attrs)
	out.attrs = append([]slog.Attr{}, h.attrs...)
	for _, attr := range attrs {
		attr.Key = h.prefix + attr.Key
		out.attrs = append(out.attrs, attr)
	}
	return &out
}

func (h *logHandler) WithGroup(name string) slog.Handler {
	out := *h
	out.next = h.next.WithGroup(name)
	if name != "" {
		out.prefix = h.prefix + name + "."
	}
	return &out
}
