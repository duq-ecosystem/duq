package deploy

import "testing"

func TestEnvExampleIncludesTelemetryDefaults(t *testing.T) {
	t.Parallel()
	vars := Variables(EnvExample)
	if got, ok := vars["DUQ_TELEMETRY_RETENTION_DAYS"]; !ok || got != "14" {
		t.Fatalf("DUQ_TELEMETRY_RETENTION_DAYS = (%q, %v), want (\"14\", true)", got, ok)
	}
	if got, ok := vars["OTEL_EXPORTER_OTLP_ENDPOINT"]; !ok || got != "" {
		t.Fatalf("OTEL_EXPORTER_OTLP_ENDPOINT = (%q, %v), want (\"\", true)", got, ok)
	}
}
