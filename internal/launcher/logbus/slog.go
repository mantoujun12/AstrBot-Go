package logbus

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
)

type slogHandler struct {
	base       slog.Handler
	attrs      []slog.Attr
	group      string
	forwarding *atomic.Bool
}

func NewSlogHandler(base slog.Handler) slog.Handler {
	return &slogHandler{base: base, forwarding: &atomic.Bool{}}
}

func (h *slogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.base.Enabled(ctx, level)
}

func (h *slogHandler) Handle(ctx context.Context, record slog.Record) error {
	if err := h.base.Handle(ctx, record); err != nil {
		return err
	}
	if !h.forwarding.CompareAndSwap(false, true) {
		return nil
	}
	defer h.forwarding.Store(false)

	var message strings.Builder
	message.WriteString(record.Message)
	writeAttr := func(attr slog.Attr) {
		attr.Value = attr.Value.Resolve()
		if attr.Equal(slog.Attr{}) {
			return
		}
		message.WriteByte(' ')
		if h.group != "" && attr.Key != "" {
			message.WriteString(h.group)
			message.WriteByte('.')
		}
		message.WriteString(attr.String())
	}
	for _, attr := range h.attrs {
		writeAttr(attr)
	}
	record.Attrs(func(attr slog.Attr) bool {
		writeAttr(attr)
		return true
	})

	level := "info"
	switch {
	case record.Level < slog.LevelInfo:
		level = "debug"
	case record.Level >= slog.LevelError:
		level = "error"
	case record.Level >= slog.LevelWarn:
		level = "warn"
	}
	EmitLog("system", level, message.String())
	return nil
}

func (h *slogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	combined := make([]slog.Attr, 0, len(h.attrs)+len(attrs))
	combined = append(combined, h.attrs...)
	combined = append(combined, attrs...)
	return &slogHandler{base: h.base.WithAttrs(attrs), attrs: combined, group: h.group, forwarding: h.forwarding}
}

func (h *slogHandler) WithGroup(name string) slog.Handler {
	group := name
	if h.group != "" && name != "" {
		group = h.group + "." + name
	}
	return &slogHandler{base: h.base.WithGroup(name), attrs: h.attrs, group: group, forwarding: h.forwarding}
}
