package grpc

import (
	"context"
	"errors"
	"net"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/speech/speechtest"
)

type fakeVoiceService struct {
	voicev1.UnimplementedVoiceServiceServer
}

func (f *fakeVoiceService) Transcribe(_ context.Context, req *voicev1.TranscribeRequest) (*voicev1.TranscribeResponse, error) {
	return &voicev1.TranscribeResponse{Text: "heard:" + req.GetMimeType(), DurationMs: 500}, nil
}

func (f *fakeVoiceService) Synthesize(req *voicev1.SynthesizeRequest, stream grpc.ServerStreamingServer[voicev1.SynthesizeChunk]) error {
	if err := stream.Send(&voicev1.SynthesizeChunk{Seq: 1, Audio: []byte("OggS")}); err != nil {
		return err
	}
	return stream.Send(&voicev1.SynthesizeChunk{Seq: 2, Audio: []byte(req.GetText()), Eof: true})
}

func (f *fakeVoiceService) Converse(_ context.Context, req *voicev1.ConverseRequest) (*voicev1.ConverseResponse, error) {
	return &voicev1.ConverseResponse{Started: true, Node: req.GetNode()}, nil
}

func (f *fakeVoiceService) Call(_ context.Context, req *voicev1.CallRequest) (*voicev1.CallResponse, error) {
	return &voicev1.CallResponse{Outcome: voicev1.CallOutcome_CALL_OUTCOME_ACCEPTED, Node: req.GetNode()}, nil
}

func (f *fakeVoiceService) ExtractVoiceprint(_ context.Context, req *voicev1.ExtractVoiceprintRequest) (*voicev1.ExtractVoiceprintResponse, error) {
	return &voicev1.ExtractVoiceprintResponse{
		Embedding:  []float32{0.5, float32(len(req.GetAudio()))},
		DurationMs: 420,
	}, nil
}

func (f *fakeVoiceService) SetOwnerVoiceprint(_ context.Context, req *voicev1.SetOwnerVoiceprintRequest) (*voicev1.SetOwnerVoiceprintResponse, error) {
	return &voicev1.SetOwnerVoiceprintResponse{Active: len(req.GetEmbedding()) > 0}, nil
}

// Pipeline: Core connects to Speech over internal dialService
func TestClientContract(t *testing.T) {
	t.Parallel()
	speechtest.Contract(t, func(t *testing.T) speech.Speech {
		t.Helper()
		lis := bufconn.Listen(1 << 20)
		srv := grpc.NewServer()
		voicev1.RegisterVoiceServiceServer(srv, &fakeVoiceService{})
		go func() {
			if err := srv.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
				t.Error(err)
			}
		}()
		t.Cleanup(srv.Stop)

		conn, err := grpc.NewClient("passthrough:///voice",
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := conn.Close(); err != nil {
				t.Error(err)
			}
		})
		return New(conn)
	})
}

type failingVoiceService struct {
	voicev1.UnimplementedVoiceServiceServer
}

func TestClientServerErrors(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(srv, &failingVoiceService{})
	go func() {
		if err := srv.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///voice-fail",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})

	c := New(conn)
	if _, err := c.Transcribe(t.Context(), []byte("x"), "audio/ogg"); err == nil {
		t.Fatal("Transcribe() expected error")
	}
	if _, err := c.Synthesize(t.Context(), "hi", "ogg_opus"); err == nil {
		t.Fatal("Synthesize() expected error")
	}
	if _, err := c.Converse(t.Context(), "kitchen", "hi"); err == nil {
		t.Fatal("Converse() expected error")
	}
	if _, err := c.Call(t.Context(), "kitchen", "hi", "urgent", 5*time.Second); err == nil {
		t.Fatal("Call() expected error")
	}
	if _, _, err := c.ExtractVoiceprint(t.Context(), []byte("x"), "audio/ogg", "phone"); err == nil {
		t.Fatal("ExtractVoiceprint() expected error")
	}
	if _, err := c.SetOwnerVoiceprint(t.Context(), []float32{1}, 0.5); err == nil {
		t.Fatal("SetOwnerVoiceprint() expected error")
	}
}

func TestClientVoiceprint(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(srv, &fakeVoiceService{})
	go func() {
		if err := srv.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///voice-vp",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})

	c := New(conn)
	emb, dur, err := c.ExtractVoiceprint(t.Context(), []byte("abc"), "audio/ogg", "phone")
	if err != nil || dur != 420 || !slices.Equal(emb, []float32{0.5, 3}) {
		t.Fatalf("ExtractVoiceprint = (%v, %d, %v), want ([0.5 3], 420, nil)", emb, dur, err)
	}
	active, err := c.SetOwnerVoiceprint(t.Context(), emb, 0.7)
	if err != nil || !active {
		t.Fatalf("SetOwnerVoiceprint(non-empty) = (%v, %v), want (true, nil)", active, err)
	}
	active, err = c.SetOwnerVoiceprint(t.Context(), nil, 0)
	if err != nil || active {
		t.Fatalf("SetOwnerVoiceprint(nil) = (%v, %v), want (false, nil)", active, err)
	}
}
