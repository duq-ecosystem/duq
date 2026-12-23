package compose

import (
	"flag"
	"os"
	"testing"
)

// Pipeline: The integration packages are quiet under the short flag.
// TestMain starts nothing under -short: the tests of this package need Docker and the image of the checkout.
func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(0)
	}
	os.Exit(m.Run())
}
