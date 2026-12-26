package manager

import (
	"strings"
	"testing"
	"time"
)

func TestRateEstimatorAndETA(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	var est rateEstimator
	if got := est.record(t0, 100); got != 0 {
		t.Fatalf("baseline rate = %v, want 0", got)
	}
	// Same timestamp -> elapsed == 0 -> 0 rate.
	if got := est.record(t0, 200); got != 0 {
		t.Fatalf("zero-elapsed rate = %v, want 0", got)
	}
	// Non-increasing bytes -> delta <= 0 -> 0 rate.
	if got := est.record(t0.Add(time.Second), 100); got != 0 {
		t.Fatalf("zero-delta rate = %v, want 0", got)
	}
	// Valid sample within window.
	if got := est.record(t0.Add(2*time.Second), 300); got != 100 {
		t.Fatalf("rate(2s) = %v, want 100", got)
	}
	// Sample past 10s window trims older samples.
	if got := est.record(t0.Add(12*time.Second), 1300); got != 100 {
		t.Fatalf("rate(12s) = %v, want 100 (samples=%d)", got, len(est.samples))
	}
	// Exceeding maxRateSamples caps sample slice length.
	for i := 1; i <= maxRateSamples+5; i++ {
		est.record(t0.Add(12*time.Second+time.Duration(i)*10*time.Millisecond), int64(1300+i*10))
	}
	if len(est.samples) != maxRateSamples {
		t.Fatalf("len(samples) = %d, want %d", len(est.samples), maxRateSamples)
	}

	if got := computeETA(100, 100, 50); got != 0 {
		t.Fatalf("computeETA(equal) = %v, want 0", got)
	}
	if got := computeETA(120, 100, 50); got != 0 {
		t.Fatalf("computeETA(over) = %v, want 0", got)
	}
	if got := computeETA(50, 100, 0); got != 0 {
		t.Fatalf("computeETA(zero rate) = %v, want 0", got)
	}
	if got := computeETA(50, 100, 25); got != 2*time.Second {
		t.Fatalf("computeETA(valid) = %v, want 2s", got)
	}
}

func TestTransferFormattingAndPathHelpers(t *testing.T) {
	t.Parallel()

	if got := shortSHA("0123456789ab"); got != "0123456789ab" {
		t.Fatalf("shortSHA(12) = %q", got)
	}
	if got := shortSHA("0123456789abc"); got != "0123456789ab" {
		t.Fatalf("shortSHA(13) = %q", got)
	}
	for _, tc := range []struct {
		in, want string
	}{
		{"/a/b/file.iso", "file.iso"},
		{`C:\tmp\clip.mp4`, "clip.mp4"},
		{"/a/b/", "/a/b/"},
		{"file.bin", "file.bin"},
		{"/top", "top"},
	} {
		if got := pathBase(tc.in); got != tc.want {
			t.Fatalf("pathBase(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	withTotal := formatTransferJob(TransferJob{
		ID: "tr-1", SourceNode: "a", SourcePath: "/1", DestNode: "b", DestPath: "/2",
		State: TransferFailed, BytesTransferred: 50, TotalBytes: 100, Via: "relay", Error: "boom",
	})
	if !strings.HasSuffix(withTotal, "50% (50/100 bytes, via=relay, error=boom)") {
		t.Fatalf("withTotal = %q", withTotal)
	}
	withoutTotal := formatTransferJob(TransferJob{
		ID: "tr-2", SourceNode: "a", SourcePath: "/1", DestNode: "b", DestPath: "/2",
		State: TransferCanceled, BytesTransferred: 50, TotalBytes: 0, Error: "canceled",
	})
	if strings.Contains(withoutTotal, "error=") || strings.Contains(withoutTotal, "via=") || strings.Contains(withoutTotal, ")") {
		t.Fatalf("withoutTotal = %q", withoutTotal)
	}
}
