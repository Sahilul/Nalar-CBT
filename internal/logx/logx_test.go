package logx

import (
	"context"
	"log/slog"
	"testing"
)

func TestNewLevels(t *testing.T) {
	tests := []struct {
		level string
		want  slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"info", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"error", slog.LevelError},
		{"tidak-dikenal", slog.LevelInfo},
		{"", slog.LevelInfo},
	}
	for _, tt := range tests {
		t.Run(tt.level, func(t *testing.T) {
			l := New(tt.level)
			if !l.Enabled(context.Background(), tt.want) {
				t.Errorf("level %q tidak mengaktifkan %v", tt.level, tt.want)
			}
		})
	}
}

func TestContextRoundTrip(t *testing.T) {
	l := New("debug")
	ctx := WithLogger(context.Background(), l)
	if got := FromContext(ctx); got != l {
		t.Errorf("FromContext() = %p, want %p", got, l)
	}
	if got := FromContext(context.Background()); got == nil {
		t.Error("FromContext() = nil, want fallback logger")
	}
}
