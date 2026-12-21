package connectorstest

import "testing"

func TestTheStoreInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	Contract(t, func(*testing.T) Stores { return New() })
}
