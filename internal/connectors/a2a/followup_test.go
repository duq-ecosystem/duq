package a2a_test

import (
	"context"
	"encoding/json"
	"io"
	"iter"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"

	"github.com/duq-ecosystem/duq/internal/connectors"
	connectorsa2a "github.com/duq-ecosystem/duq/internal/connectors/a2a"
)

// Pipeline: Follow-up send_task on a terminal task continues in the same context
func TestPipelineFollowUpSendTaskOnATerminalTaskContinuesInTheSameContext(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		exec := &funcExecutor{
			execute: func(_ context.Context, execCtx *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
				return func(yield func(a2a.Event, error) bool) {
					var promptBuf strings.Builder
					if execCtx.Message != nil {
						for _, p := range execCtx.Message.Parts {
							if txt, ok := p.Content.(a2a.Text); ok {
								promptBuf.WriteString(string(txt))
							}
						}
					}
					prompt := promptBuf.String()
					if execCtx.StoredTask == nil {
						if !yield(a2a.NewSubmittedTask(execCtx, execCtx.Message), nil) {
							return
						}
					}
					if strings.Contains(prompt, "pause-input") {
						q := a2a.NewMessageForTask(a2a.MessageRoleAgent, execCtx, a2a.NewTextPart("need input"))
						yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateInputRequired, q), nil)
						return
					}
					if !yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateWorking, nil), nil) {
						return
					}
					var proj string
					if v, ok := execCtx.Metadata["project"].(string); ok {
						proj = v
					}
					reply := a2a.NewMessageForTask(a2a.MessageRoleAgent, execCtx, a2a.NewTextPart("done:"+prompt+":"+proj))
					yield(a2a.NewStatusUpdateEvent(execCtx, a2a.TaskStateCompleted, reply), nil)
				}
			},
		}

		buildMux := func(host string, streaming bool) http.Handler {
			card := &a2a.AgentCard{
				Name:         "Gateway",
				Description:  "Coding gateway",
				Version:      "1.0.0",
				Capabilities: a2a.AgentCapabilities{Streaming: streaming},
				SupportedInterfaces: []*a2a.AgentInterface{
					a2a.NewAgentInterface(host+"/rpc", a2a.TransportProtocolJSONRPC),
				},
			}
			rpcHandler := a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(exec))
			mux := http.NewServeMux()
			mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
			mux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
				bodyBytes, readErr := io.ReadAll(r.Body)
				if readErr != nil {
					t.Error(readErr)
					return
				}
				r.Body = io.NopCloser(strings.NewReader(string(bodyBytes)))
				if strings.Contains(string(bodyBytes), "unsupported-rpc") {
					w.Header().Set("Content-Type", "application/json")
					if _, writeErr := io.WriteString(w, `{"jsonrpc":"2.0","id":"1","error":{"code":-32004,"message":"This operation is not supported"}}`); writeErr != nil {
						t.Error(writeErr)
					}
					return
				}
				rpcHandler.ServeHTTP(w, r)
			})
			return mux
		}

		client, err := connectorsa2a.New(handlerTransport{
			t: t,
			handlers: map[string]http.Handler{
				"https://stream.test": buildMux("https://stream.test", true),
				"https://unary.test":  buildMux("https://unary.test", false),
			},
		}, nil, defaultLimits(), discardLog())
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		verifySession := func(url string, streaming bool) {
			sess, failed, openErr := client.Open(t.Context(), connectors.Server{URL: url, Transport: connectors.A2A})
			if failed.Occurred() || openErr != nil {
				t.Fatalf("Open(%s): %+v %v", url, failed, openErr)
			}
			defer sess.Close()
			resIf, ok := sess.(connectors.Resources)
			if !ok {
				t.Fatal("missing connectors.Resources")
			}

			res1, failed, callErr := sess.Call(t.Context(), "send_task", json.RawMessage(`{"prompt":"initial audit"}`))
			if failed.Occurred() || callErr != nil || res1.IsError {
				t.Fatalf("%s send_task 1: %+v %+v %v", url, res1, failed, callErr)
			}
			var ack1 struct {
				TaskID    string `json:"task_id"`
				ContextID string `json:"context_id"`
				State     string `json:"state"`
			}
			if err := json.Unmarshal([]byte(res1.Content), &ack1); err != nil {
				t.Fatalf("unmarshal ack1: %v", err)
			}
			if streaming && ack1.State != "completed" {
				<-resIf.Updated()
				if _, readFailed, readErr := resIf.ReadResource(t.Context(), connectorsa2a.UpdatesURI); readFailed.Occurred() || readErr != nil {
					t.Fatalf("ReadResource 1: %+v %v", readFailed, readErr)
				}
			}
			synctest.Wait()

			// Follow-up referencing completed task_id inherits context_id and forwards metadata.
			res2, failed, callErr := sess.Call(t.Context(), "send_task", json.RawMessage(`{"task_id":"`+ack1.TaskID+`","prompt":"steer rollback","metadata":{"project":"billing-api"}}`))
			if failed.Occurred() || callErr != nil || res2.IsError {
				t.Fatalf("%s terminal follow-up: res=%+v failed=%+v err=%v", url, res2, failed, callErr)
			}
			var ack2 struct {
				TaskID    string `json:"task_id"`
				ContextID string `json:"context_id"`
				State     string `json:"state"`
				Text      string `json:"text"`
			}
			if err := json.Unmarshal([]byte(res2.Content), &ack2); err != nil {
				t.Fatalf("unmarshal ack2: %v", err)
			}
			if ack2.TaskID == "" || ack2.TaskID == ack1.TaskID || ack2.ContextID != ack1.ContextID {
				t.Fatalf("%s ack2 = %+v; want new task_id in context_id %q", url, ack2, ack1.ContextID)
			}
			finalText := ack2.Text
			if streaming && ack2.State != "completed" {
				<-resIf.Updated()
				upd, readFailed, readErr := resIf.ReadResource(t.Context(), connectorsa2a.UpdatesURI)
				if readFailed.Occurred() || readErr != nil {
					t.Fatalf("ReadResource 2: %+v %v", readFailed, readErr)
				}
				finalText = upd.Text
			}
			if !strings.Contains(finalText, "done:steer rollback:billing-api") {
				t.Fatalf("%s follow-up text = %q; want metadata project forwarded", url, finalText)
			}
			synctest.Wait()

			// Non-terminal task returning ErrUnsupportedOperation returns IsError=true without continuing as a new task or failing session.
			pauseRes, failed, callErr := sess.Call(t.Context(), "send_task", json.RawMessage(`{"prompt":"pause-input"}`))
			if failed.Occurred() || callErr != nil || pauseRes.IsError {
				t.Fatalf("%s pause-input: %+v %+v %v", url, pauseRes, failed, callErr)
			}
			var pauseAck struct {
				TaskID string `json:"task_id"`
				State  string `json:"state"`
			}
			if err := json.Unmarshal([]byte(pauseRes.Content), &pauseAck); err != nil {
				t.Fatalf("unmarshal pauseAck: %v", err)
			}
			if streaming && pauseAck.State != "input-required" {
				<-resIf.Updated()
				if _, readFailed, readErr := resIf.ReadResource(t.Context(), connectorsa2a.UpdatesURI); readFailed.Occurred() || readErr != nil {
					t.Fatalf("ReadResource pause: %+v %v", readFailed, readErr)
				}
			}
			synctest.Wait()

			for _, badArgs := range []string{
				`{"prompt":"unsupported-rpc"}`,
				`{"task_id":"` + pauseAck.TaskID + `","prompt":"unsupported-rpc"}`,
				`{"task_id":"missing-task-id","prompt":"steer"}`,
			} {
				badRes, badFailed, badErr := sess.Call(t.Context(), "send_task", json.RawMessage(badArgs))
				if !badRes.IsError || badFailed.Occurred() || badErr != nil {
					t.Fatalf("%s bad send_task(%s) = (%+v, %+v, %v); want IsError=true without Failure", url, badArgs, badRes, badFailed, badErr)
				}
				synctest.Wait()
			}
		}

		verifySession("https://stream.test", true)
		verifySession("https://unary.test", false)
	})
}
