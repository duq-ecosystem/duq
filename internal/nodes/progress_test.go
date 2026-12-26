package nodes

import (
	"testing"
)

func TestTransferProgressContext(t *testing.T) {
	t.Parallel()

	base := t.Context()
	if got := WithTransferProgress(base, nil); got != base {
		t.Fatal("WithTransferProgress(nil) must return original context")
	}
	// Calling ReportTransferProgress without a callback must be a no-op.
	ReportTransferProgress(base, TransferProgress{BytesTransferred: 1})

	var received []TransferProgress
	ctx := WithTransferProgress(base, func(p TransferProgress) {
		received = append(received, p)
	})
	want := TransferProgress{BytesTransferred: 50, TotalBytes: 100, Via: "relay"}
	ReportTransferProgress(ctx, want)
	if len(received) != 1 || received[0] != want {
		t.Fatalf("received = %+v, want [%+v]", received, want)
	}
}
