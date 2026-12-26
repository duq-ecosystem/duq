package channel

import (
	"testing"
	"time"
)

// Pipeline: FormatProgress renders bar percentage units rate and ETA
func TestPipelineFormatProgressRendersBarPercentageUnitsRateAndETA(t *testing.T) {
	t.Parallel()
	const giB = int64(1 << 30)
	const miB = float64(1 << 20)
	got := FormatProgress("Copying backup.tar", Progress{
		Current:         42 * giB / 10,
		Total:           10 * giB,
		RateBytesPerSec: 38.4 * miB,
		ETA:             2*time.Minute + 30*time.Second,
		Detail:          "laptop -> server",
	})
	want := "Copying backup.tar\n[████░░░░░░] 42% · 4.2/10.0 GiB · 38.4 MiB/s · ETA 2m30s\nlaptop -> server"
	if got != want {
		t.Errorf("FormatProgress() =\n%q\nwant:\n%q", got, want)
	}

	small := FormatProgress("", Progress{
		Current:         500,
		Total:           1000,
		RateBytesPerSec: 256,
		ETA:             400 * time.Millisecond,
	})
	wantSmall := "[█████░░░░░] 50% · 500/1000 B · 256 B/s · ETA <1s"
	if small != wantSmall {
		t.Errorf("FormatProgress(small) = %q; want %q", small, wantSmall)
	}
}

// Pipeline: FormatProgress handles unknown total completion and failure
func TestPipelineFormatProgressHandlesUnknownTotalCompletionAndFailure(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		got  string
		want string
	}{
		{
			name: "zero_indeterminate",
			got:  FormatProgress("Syncing", Progress{}),
			want: "Syncing\nIn progress…",
		},
		{
			name: "bytes_only_indeterminate",
			got:  FormatProgress("Syncing", Progress{Current: 2048, RateBytesPerSec: 1024}),
			want: "Syncing\n2.0 KiB · 1.0 KiB/s",
		},
		{
			name: "small_bytes_indeterminate",
			got:  FormatProgress("", Progress{Current: 128}),
			want: "128 B",
		},
		{
			name: "over_total_clamped",
			got:  FormatProgress("Upload", Progress{Current: 150, Total: 100, ETA: 2 * time.Hour}),
			want: "Upload\n[██████████] 100% · 100/100 B · ETA 2h",
		},
		{
			name: "negative_current_clamped",
			got:  FormatProgress("Upload", Progress{Current: -5, Total: 100, ETA: 1*time.Hour + 5*time.Minute}),
			want: "Upload\n[░░░░░░░░░░] 0% · 0/100 B · ETA 1h5m",
		},
		{
			name: "exact_minutes_and_seconds_eta",
			got:  FormatProgress("", Progress{Total: 100, ETA: 3 * time.Minute}),
			want: "[░░░░░░░░░░] 0% · 0/100 B · ETA 3m",
		},
		{
			name: "seconds_only_eta",
			got:  FormatProgress("", Progress{Total: 100, ETA: 45 * time.Second}),
			want: "[░░░░░░░░░░] 0% · 0/100 B · ETA 45s",
		},
		{
			name: "done_both",
			got:  FormatProgressDone("Upload", "10.0 GiB verified"),
			want: "✓ Upload\n10.0 GiB verified",
		},
		{
			name: "done_title_only",
			got:  FormatProgressDone("Upload", ""),
			want: "✓ Upload",
		},
		{
			name: "done_summary_only",
			got:  FormatProgressDone("", "All files synced"),
			want: "✓ All files synced",
		},
		{
			name: "done_empty",
			got:  FormatProgressDone("", ""),
			want: "✓ Done",
		},
		{
			name: "fail_both",
			got:  FormatProgressFail("Upload", "checksum mismatch"),
			want: "✗ Upload\nchecksum mismatch",
		},
		{
			name: "fail_title_only",
			got:  FormatProgressFail("Upload", ""),
			want: "✗ Upload",
		},
		{
			name: "fail_reason_only",
			got:  FormatProgressFail("", "disk full"),
			want: "✗ disk full",
		},
		{
			name: "fail_empty",
			got:  FormatProgressFail("", ""),
			want: "✗ Failed",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.got != tc.want {
				t.Errorf("got %q; want %q", tc.got, tc.want)
			}
		})
	}
}
