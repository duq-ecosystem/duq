package speechtest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/speech"
)

func TestMemoryContract(t *testing.T) {
	t.Parallel()
	Contract(t, func(*testing.T) speech.Speech {
		return New()
	})
}
