//go:build !windows

package host

import (
	"strings"
	"testing"
)

func TestUserUnitTemplatePreservesChildAppsAndAccessibility(t *testing.T) {
	t.Parallel()
	for _, want := range []string{
		"KillMode=process",
		"Environment=ACCESSIBILITY_ENABLED=1",
	} {
		if !strings.Contains(userUnitTemplate, want) {
			t.Fatalf("userUnitTemplate missing %q:\n%s", want, userUnitTemplate)
		}
	}
}
