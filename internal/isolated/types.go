// Package isolated runs isolated AI agents on Duq's native engine without touching the main agent's state.
package isolated

import (
	"encoding/json"
	"fmt"
)

// ProtocolVersion is the isolated HTTP protocol version returned in every response.
const ProtocolVersion = "1"

// AgentConfig describes one isolated agent and its optional branches.
type AgentConfig struct {
	Name     string
	Model    string
	Tools    []string
	Branches map[string]BranchConfig
}

// BranchConfig describes a named branch of an isolated agent.
type BranchConfig struct {
	Model string
}

// Message is one turn input message in the isolated API.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ToolSpec defines a client-provided tool offered to the model for one turn.
type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

// ToolCall records a tool invocation requested by the model during a turn.
type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// TurnRequest is the input to POST /api/isolated/v1/turns.
type TurnRequest struct {
	RequestID  string     `json:"request_id"`
	SessionID  string     `json:"session_id,omitempty"`
	Branch     string     `json:"branch,omitempty"`
	System     string     `json:"system"`
	Messages   []Message  `json:"messages"`
	Tools      []ToolSpec `json:"tools,omitempty"`
	DeadlineMS int        `json:"deadline_ms"`
}

// Usage reports token counts for a turn.
type Usage struct {
	Model        string `json:"model"`
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
	CacheRead    int64  `json:"cache_read_tokens"`
}

// TurnResponse is the output of POST /api/isolated/v1/turns.
type TurnResponse struct {
	Protocol  string     `json:"protocol"`
	RequestID string     `json:"request_id"`
	SessionID string     `json:"session_id,omitempty"`
	Branch    string     `json:"branch,omitempty"`
	Text      string     `json:"text"`
	ToolCalls []ToolCall `json:"tool_calls"`
	Usage     Usage      `json:"usage"`
	TimingMS  int64      `json:"timing_ms"`
}

// BatchRequest is the input to POST /api/isolated/v1/turns/batch.
type BatchRequest struct {
	RequestID string        `json:"request_id"`
	Turns     []TurnRequest `json:"turns"`
}

// BatchResult is one item in BatchResponse.Results.
type BatchResult struct {
	Status int `json:"status"`
	*TurnResponse
	Error *ErrorBody `json:"error,omitempty"`
}

// BatchResponse is the output of POST /api/isolated/v1/turns/batch.
type BatchResponse struct {
	Protocol  string        `json:"protocol"`
	RequestID string        `json:"request_id"`
	Results   []BatchResult `json:"results"`
}

// UsageReport is the output of GET /api/isolated/v1/usage.
type UsageReport struct {
	Protocol         string `json:"protocol"`
	Hours            int    `json:"hours"`
	Turns            int64  `json:"turns"`
	InputTokens      int64  `json:"input_tokens"`
	OutputTokens     int64  `json:"output_tokens"`
	CacheReadTokens  int64  `json:"cache_read_tokens"`
	AverageLatencyMS int64  `json:"avg_latency_ms"`
}

// HealthResponse is the output of GET /api/isolated/v1/health.
type HealthResponse struct {
	Protocol string   `json:"protocol"`
	Status   string   `json:"status"`
	Agent    string   `json:"agent"`
	Model    string   `json:"model"`
	Branches []string `json:"branches"`
}

// HealthzResponse is the output of GET /api/isolated/healthz.
type HealthzResponse struct {
	Status string `json:"status"`
	Agents int    `json:"agents"`
}

// ErrorBody is the wire error payload.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Error is a protocol error with an HTTP status and machine-readable code.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message)
}

func newError(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}

func invalidRequest(msg string) *Error {
	return newError(400, "invalid_request", msg)
}

func forbiddenError(msg string) *Error {
	return newError(403, "forbidden", msg)
}

func inFlightError(msg string) *Error {
	return newError(409, "in_flight", msg)
}

func engineUnavailable(msg string) *Error {
	return newError(503, "engine_unavailable", msg)
}

func deadlineExceeded(msg string) *Error {
	return newError(504, "deadline_exceeded", msg)
}
