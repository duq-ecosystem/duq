package channel

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"
)

const progressBarWidth = 10

// Progress holds the current measurement of a long-running background operation.
type Progress struct {
	// Current is the completed amount so far.
	Current int64
	// Total is the expected total amount; zero or negative when unknown.
	Total int64
	// Detail is an optional short status line shown below the progress metrics.
	Detail string
	// RateBytesPerSec is the current throughput in bytes per second; zero or negative when unknown.
	RateBytesPerSec float64
	// ETA is the estimated time remaining; zero or negative when unknown.
	ETA time.Duration
}

// ProgressHandle updates and finalizes one live progress message.
type ProgressHandle interface {
	// Update replaces the progress message with the formatted state of p.
	// Implementations may throttle frequent updates and skip identical rendered text.
	Update(ctx context.Context, p Progress) error
	// Done replaces the progress message with its final completed summary, bypassing throttling.
	Done(ctx context.Context, summary string) error
	// Fail replaces the progress message with its final failure reason, bypassing throttling.
	Fail(ctx context.Context, reason string) error
}

// ProgressReporter shows live progress of a long-running background operation in one message.
type ProgressReporter interface {
	// StartProgress posts an initial progress message titled title at address and returns its handle.
	StartProgress(ctx context.Context, address, title string) (ProgressHandle, error)
}

// FormatProgress renders title and p as plain text suitable for any text channel.
func FormatProgress(title string, p Progress) string {
	var parts []string
	if p.Total > 0 {
		clamped := max(int64(0), min(p.Current, p.Total))
		ratio := float64(clamped) / float64(p.Total)
		pct := int(math.Round(ratio * 100))
		parts = append(parts, fmt.Sprintf("%s %d%%", progressBar(ratio), pct), formatBytesPair(clamped, p.Total))
	} else if p.Current > 0 {
		parts = append(parts, formatBytes(p.Current))
	}
	if p.RateBytesPerSec > 0 {
		parts = append(parts, formatRate(p.RateBytesPerSec))
	}
	if p.ETA > 0 {
		parts = append(parts, "ETA "+formatETA(p.ETA))
	}
	body := "In progress…"
	if len(parts) > 0 {
		body = strings.Join(parts, " · ")
	}
	return joinLines(title, body, p.Detail)
}

// FormatProgressDone renders the final completed state of a progress message.
func FormatProgressDone(title, summary string) string {
	return formatTerminal("✓", title, summary, "Done")
}

// FormatProgressFail renders the final failed state of a progress message.
func FormatProgressFail(title, reason string) string {
	return formatTerminal("✗", title, reason, "Failed")
}

func formatTerminal(mark, title, detail, fallback string) string {
	switch {
	case title == "" && detail == "":
		return mark + " " + fallback
	case title == "":
		return mark + " " + detail
	case detail == "":
		return mark + " " + title
	default:
		return mark + " " + title + "\n" + detail
	}
}

func joinLines(lines ...string) string {
	var out []string
	for _, line := range lines {
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func progressBar(ratio float64) string {
	filled := max(0, min(progressBarWidth, int(math.Round(ratio*progressBarWidth))))
	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", progressBarWidth-filled) + "]"
}

func byteUnit(v float64) (unit string, scale float64) {
	units := []struct {
		name string
		size float64
	}{
		{name: "TiB", size: 1 << 40},
		{name: "GiB", size: 1 << 30},
		{name: "MiB", size: 1 << 20},
		{name: "KiB", size: 1 << 10},
	}
	for _, u := range units {
		if v >= u.size {
			return u.name, u.size
		}
	}
	return "B", 1
}

func formatBytesPair(current, total int64) string {
	unit, scale := byteUnit(float64(total))
	if scale == 1 {
		return fmt.Sprintf("%d/%d B", current, total)
	}
	return fmt.Sprintf("%.1f/%.1f %s", float64(current)/scale, float64(total)/scale, unit)
}

func formatBytes(v int64) string {
	unit, scale := byteUnit(float64(v))
	if scale == 1 {
		return fmt.Sprintf("%d B", v)
	}
	return fmt.Sprintf("%.1f %s", float64(v)/scale, unit)
}

func formatRate(bps float64) string {
	unit, scale := byteUnit(bps)
	if scale == 1 {
		return fmt.Sprintf("%.0f B/s", bps)
	}
	return fmt.Sprintf("%.1f %s/s", bps/scale, unit)
}

func formatETA(d time.Duration) string {
	if d < time.Second {
		return "<1s"
	}
	secs := int64(d.Round(time.Second) / time.Second)
	h := secs / 3600
	m := (secs % 3600) / 60
	s := secs % 60
	switch {
	case h > 0 && m > 0:
		return fmt.Sprintf("%dh%dm", h, m)
	case h > 0:
		return fmt.Sprintf("%dh", h)
	case m > 0 && s > 0:
		return fmt.Sprintf("%dm%ds", m, s)
	case m > 0:
		return fmt.Sprintf("%dm", m)
	default:
		return fmt.Sprintf("%ds", s)
	}
}
