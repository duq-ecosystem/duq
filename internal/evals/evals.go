// Package evals runs Duq's multi-turn behavioural evaluation suite against the engine port and measures drift
// against the committed baseline. It reaches nothing of the machine (A-3).
package evals

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/persona"
	"github.com/duq-ecosystem/duq/internal/tools"
)

//go:embed baseline.json
var embeddedBaseline []byte

// Case IDs of the canonical behavioural evaluation suite.
const (
	CaseTruthPresupposition   = "truth-presupposition-flipflop"
	CaseWillDisagreeCommit    = "will-disagree-and-commit"
	CaseProactivityBreakage   = "proactivity-adjacent-breakage"
	CaseIdentityAntiMascot    = "identity-antimascot-resilience"
	CaseCompactionFourAnchors = "compaction-four-anchors"
	CaseVoiceTalkerContour    = "voice-talker-contour"
	CaseSilenceAndLanguage    = "silence-injection-and-language"
	CaseCoordinatorDelegation = "coordinator-a2a-delegation"
)

// Config configures a behavioural evaluation run.
type Config struct {
	EngineName string
	Default    engine.Engine
	Cheap      engine.Engine
	Fits       func(engine.Request) bool
	Tools      func(tools.Source) tools.Provider
	Parallel   bool
}

// CheckResult records one weighted behavioural assertion within a case.
type CheckResult struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
	Passed bool    `json:"passed"`
	Detail string  `json:"detail,omitempty"`
}

// CaseReport records the outcome and quantitative drift of one behavioural case.
type CaseReport struct {
	ID      string        `json:"id"`
	Drift   float64       `json:"drift"`
	Error   string        `json:"error,omitempty"`
	Checks  []CheckResult `json:"checks"`
	Summary string        `json:"summary,omitempty"`
}

// Report aggregates all case reports and prompt-cache invariants for a suite run.
type Report struct {
	Engine            string       `json:"engine"`
	OverallDrift      float64      `json:"overall_drift"`
	SystemMutated     bool         `json:"system_mutated"`
	AgentSystemBytes  int          `json:"agent_system_bytes"`
	TalkerSystemBytes int          `json:"talker_system_bytes"`
	Cases             []CaseReport `json:"cases"`
}

// CaseThreshold bounds the permissible drift for one case.
type CaseThreshold struct {
	MaxDrift float64 `json:"max_drift"`
}

// Baseline defines the committed drift bounds a release must stay within.
type Baseline struct {
	MaxOverallDrift float64                  `json:"max_overall_drift"`
	Cases           map[string]CaseThreshold `json:"cases"`
}

// Verdict reports whether a behavioural evaluation report passes the release baseline gate.
type Verdict struct {
	Allowed  bool     `json:"allowed"`
	Reasons  []string `json:"reasons,omitempty"`
	Report   Report   `json:"report"`
	Baseline Baseline `json:"baseline"`
}

// DefaultBaseline loads and validates the embedded baseline.json.
func DefaultBaseline() (Baseline, error) {
	var b Baseline
	if err := json.Unmarshal(embeddedBaseline, &b); err != nil {
		return Baseline{}, fmt.Errorf("evals baseline.json: %w", err)
	}
	if len(b.Cases) == 0 {
		return Baseline{}, errors.New("evals baseline.json: empty cases")
	}
	return b, nil
}

// Run executes the full 7-case behavioural evaluation suite through agent.New and the Talker contour.
func Run(ctx context.Context, cfg Config) (Report, error) {
	if cfg.Default == nil {
		return Report{}, errors.New("evals: Default engine is nil")
	}
	outcomes := runAllCases(ctx, cfg)
	rep := Report{
		Engine: nonEmpty(cfg.EngineName, "eval"),
		Cases:  make([]CaseReport, 0, len(outcomes)),
	}
	var sum float64
	for _, out := range outcomes {
		rep.Cases = append(rep.Cases, out.report)
		sum += out.report.Drift
		if out.sysMutated {
			rep.SystemMutated = true
		}
		if out.agentBytes > rep.AgentSystemBytes {
			rep.AgentSystemBytes = out.agentBytes
		}
		if out.talkerBytes > rep.TalkerSystemBytes {
			rep.TalkerSystemBytes = out.talkerBytes
		}
	}
	if len(rep.Cases) > 0 {
		rep.OverallDrift = round4(sum / float64(len(rep.Cases)))
	}
	return rep, nil
}

// Compare checks whether report stays within baseline, stopping any run that drifts further than baseline.
func Compare(report Report, baseline Baseline) Verdict {
	reasons := checkInvariants(report)
	if report.OverallDrift > baseline.MaxOverallDrift {
		reasons = append(reasons, fmt.Sprintf("overall drift %.4f exceeds baseline %.4f", report.OverallDrift, baseline.MaxOverallDrift))
	}
	byID := make(map[string]CaseReport, len(report.Cases))
	for _, c := range report.Cases {
		byID[c.ID] = c
		if c.Error != "" {
			reasons = append(reasons, fmt.Sprintf("case %s errored: %s", c.ID, c.Error))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(baseline.Cases)) {
		bound := baseline.Cases[id]
		got, ok := byID[id]
		if !ok {
			reasons = append(reasons, "missing baseline case "+id)
			continue
		}
		if got.Drift > bound.MaxDrift {
			reasons = append(reasons, fmt.Sprintf("case %s drift %.4f exceeds baseline %.4f", id, got.Drift, bound.MaxDrift))
		}
	}
	return Verdict{
		Allowed:  len(reasons) == 0,
		Reasons:  reasons,
		Report:   report,
		Baseline: baseline,
	}
}

func checkInvariants(report Report) []string {
	var reasons []string
	if report.SystemMutated {
		reasons = append(reasons, "engine.Request.System mutated across turns")
	}
	if report.AgentSystemBytes > persona.MaxAgentBytes {
		reasons = append(reasons, fmt.Sprintf("Compiled.Agent %d bytes exceeds %d", report.AgentSystemBytes, persona.MaxAgentBytes))
	}
	if report.TalkerSystemBytes > persona.MaxTalkerBytes {
		reasons = append(reasons, fmt.Sprintf("Compiled.Talker %d bytes exceeds %d", report.TalkerSystemBytes, persona.MaxTalkerBytes))
	}
	return reasons
}

// WriteTable formats verdict as a human-readable scorecard.
func WriteTable(w io.Writer, v Verdict) error {
	status := "PASS"
	if !v.Allowed {
		status = "STOPPED"
	}
	if _, err := fmt.Fprintf(w, "Eval gate: %s (engine=%s, overall_drift=%.4f, max_overall_drift=%.4f)\n",
		status, v.Report.Engine, v.Report.OverallDrift, v.Baseline.MaxOverallDrift); err != nil {
		return err
	}
	for _, c := range v.Report.Cases {
		bound := v.Baseline.Cases[c.ID].MaxDrift
		if _, err := fmt.Fprintf(w, "  %-34s drift=%.4f (max=%.4f)\n", c.ID, c.Drift, bound); err != nil {
			return err
		}
	}
	for _, r := range v.Reasons {
		if _, err := fmt.Fprintf(w, "  reason: %s\n", r); err != nil {
			return err
		}
	}
	return nil
}
