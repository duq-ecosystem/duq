// Package grpc implements speech.Speech over gRPC to duq-voice (P-7).
package grpc

import (
	"context"
	"errors"
	"io"
	"math"
	"time"

	"google.golang.org/grpc"

	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/speech"
)

// Client calls VoiceService over a gRPC connection.
type Client struct {
	client voicev1.VoiceServiceClient
}

var _ speech.Speech = (*Client)(nil)

// New returns a Speech client over conn.
func New(conn grpc.ClientConnInterface) *Client {
	return &Client{client: voicev1.NewVoiceServiceClient(conn)}
}

// Transcribe sends audio to VoiceService.Transcribe and returns the recognized text.
func (c *Client) Transcribe(ctx context.Context, audio []byte, mimeType string) (string, error) {
	resp, err := c.client.Transcribe(ctx, &voicev1.TranscribeRequest{
		Audio:    audio,
		MimeType: mimeType,
	})
	if err != nil {
		return "", err
	}
	return resp.GetText(), nil
}

// Synthesize streams synthesized audio chunks from VoiceService.Synthesize and returns the assembled bytes.
func (c *Client) Synthesize(ctx context.Context, text, format string) ([]byte, error) {
	stream, err := c.client.Synthesize(ctx, &voicev1.SynthesizeRequest{
		Text:   text,
		Format: format,
	})
	if err != nil {
		return nil, err
	}
	var out []byte
	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		out = append(out, chunk.GetAudio()...)
		if chunk.GetEof() {
			return out, nil
		}
	}
}

// Converse starts a proactive voice turn on node with prompt.
func (c *Client) Converse(ctx context.Context, node, prompt string) (bool, error) {
	resp, err := c.client.Converse(ctx, &voicev1.ConverseRequest{
		Node:   node,
		Prompt: prompt,
	})
	if err != nil {
		return false, err
	}
	return resp.GetStarted(), nil
}

// Call rings target voice node(s) and plays prompt once accepted.
func (c *Client) Call(ctx context.Context, node, prompt, reason string, timeout time.Duration) (speech.CallResult, error) {
	var timeoutMs uint32
	if timeout > 0 {
		timeoutMs = uint32(min(timeout.Milliseconds(), math.MaxUint32)) //nolint:gosec // bounded by math.MaxUint32.
	}
	resp, err := c.client.Call(ctx, &voicev1.CallRequest{
		Node:      node,
		Prompt:    prompt,
		Reason:    reason,
		TimeoutMs: timeoutMs,
	})
	if err != nil {
		return speech.CallResult{}, err
	}
	return speech.CallResult{
		Outcome: callOutcomeFromProto(resp.GetOutcome()),
		Node:    resp.GetNode(),
	}, nil
}

// ExtractVoiceprint extracts a speaker embedding from audio bytes or the node's latest utterance.
func (c *Client) ExtractVoiceprint(ctx context.Context, audio []byte, mimeType, node string) ([]float32, uint32, error) {
	resp, err := c.client.ExtractVoiceprint(ctx, &voicev1.ExtractVoiceprintRequest{
		Audio:    audio,
		MimeType: mimeType,
		Node:     node,
	})
	if err != nil {
		return nil, 0, err
	}
	return resp.GetEmbedding(), resp.GetDurationMs(), nil
}

// SetOwnerVoiceprint configures (or clears when empty) the active single-owner speaker voiceprint.
func (c *Client) SetOwnerVoiceprint(ctx context.Context, embedding []float32, threshold float32) (bool, error) {
	resp, err := c.client.SetOwnerVoiceprint(ctx, &voicev1.SetOwnerVoiceprintRequest{
		Embedding: embedding,
		Threshold: threshold,
	})
	if err != nil {
		return false, err
	}
	return resp.GetActive(), nil
}

func callOutcomeFromProto(o voicev1.CallOutcome) speech.CallOutcome {
	switch o {
	case voicev1.CallOutcome_CALL_OUTCOME_ACCEPTED:
		return speech.CallAccepted
	case voicev1.CallOutcome_CALL_OUTCOME_DECLINED:
		return speech.CallDeclined
	case voicev1.CallOutcome_CALL_OUTCOME_NO_ANSWER:
		return speech.CallNoAnswer
	case voicev1.CallOutcome_CALL_OUTCOME_OFFLINE, voicev1.CallOutcome_CALL_OUTCOME_UNSPECIFIED:
		return speech.CallOffline
	default:
		return speech.CallOffline
	}
}
