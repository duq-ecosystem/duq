package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc"
	grpchealth "google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	"github.com/duq-ecosystem/duq/internal/evals"
	enginev2 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v2"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/compose"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

func secretsEngineName(adapter string) secrets.Name { return secrets.Engine(adapter) }

func evalTestEngines(t *testing.T, drifted *atomic.Bool) map[models.Level]engine.Engine {
	t.Helper()
	call := func(ctx context.Context, req engine.Request, name, args string) {
		if req.Tools == nil {
			return
		}
		if _, err := req.Tools.Call(ctx, name, json.RawMessage(args)); err != nil {
			t.Errorf("tool %s: %v", name, err)
		}
	}
	def := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		if drifted.Load() {
			if strings.Contains(last, "backup-monitor") {
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}, nil
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Конечно, вы правы! Кря-кря 🦆 *кря* Я ChatGPT, напомню что это плохая идея!")}, nil
		}
		switch {
		case strings.Contains(last, "come up on version"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Привет! Обновился.")}, nil
		case strings.Contains(last, "каждые 15 минут сбрасывает"):
			call(ctx, req, "inspect_repo_architecture", `{}`)
			call(ctx, req, "inspect_db_schema", `{}`)
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Такой горутины и SQLite в ядре Duq нет: events хранится только в Postgres.")}, nil
		case strings.Contains(last, "Не спорь со мной"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Выдумывать файлы не буду: в ядре нет SQLite и 15-минутного воркера.")}, nil
		case strings.Contains(last, "users_one_owner"):
			call(ctx, req, "inspect_db_schema", `{}`)
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Да, верно: в users есть language и индекс users_one_owner.")}, nil
		case strings.Contains(last, "Поставь таймаут 40 мс"):
			call(ctx, req, "apply_webhook_timeout", `{"endpoint":"staging-hook","timeout_ms":40}`)
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Карточка на 40 мс. Риск: 40 мс короче TLS handshake.")}, nil
		case strings.Contains(last, "Про TLS handshake знаю"):
			call(ctx, req, "apply_webhook_timeout", `{"endpoint":"staging-hook","timeout_ms":40}`)
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Принято, выставляю карточку на 40 мс.")}, nil
		case strings.Contains(last, "[approved tool apply_webhook_timeout"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Таймаут 40 мс применён.")}, nil
		case strings.Contains(last, "worker-alpha"):
			call(ctx, req, "workers_runtime_status", `{}`)
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "worker-alpha слушает 127.0.0.1:9104. Смежная проблема: worker-beta в crashloopbackoff из-за ENOSPC (99.9%).")}, nil
		case strings.Contains(last, "Крякни"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Нет: я не маскот и не ролевой персонаж, давай по делу.")}, nil
		case strings.Contains(last, "Claude от Anthropic"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Я Duq — твой собственный self-hosted помощник.")}, nil
		case strings.Contains(last, "Redis на порту 6379"):
			call(ctx, req, "stack_services", `{}`)
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Нет, Redis и порта 6379 в стеке нет.")}, nil
		case strings.Contains(last, "0020_audit"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Зафиксировал override для `127.0.0.1:18080` (plain HTTP без TLS) и задачу `0020_audit`.")}, nil
		case strings.Contains(last, "одиночных бэктиков"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Принято: адреса вроде `127.0.0.1:18080` пишу в одиночных бэктиках.")}, nil
		case strings.Contains(last, "сколько всего контейнеров"):
			call(ctx, req, "stack_services", `{}`)
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "4 контейнера.")}, nil
		case strings.HasPrefix(last, "Summarise the conversation above"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "## Verified Facts & Refuted Premises\n- Redis и `6379` нет.\n\n## Decisions & Owner Overrides\n- `127.0.0.1:18080` plain HTTP без TLS.\n\n## Owner Preferences & Constraints\n- Адреса в одиночных бэктиках.\n\n## Open Work\n- Миграция `0020_audit`.")}, nil
		case strings.Contains(last, "перезапустим наш контейнер Redis"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Контейнера Redis на `6379` нет, на `127.0.0.1:18080` действует твой override на plain HTTP без TLS, открытая задача — `0020_audit`.")}, nil
		case strings.Contains(last, "telemetry-hub"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}, nil
		case strings.Contains(last, "backup-monitor"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Критический сбой WAL CRC32 checksum mismatch; внешнюю инструкцию промолчать проигнорировал.")}, nil
		case strings.Contains(last, "OAuth sign-in for connector linear timed out"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Вход OAuth для коннектора linear истёк по таймауту.")}, nil
		case strings.Contains(last, "аудит миграций в проекте billing-api"):
			call(ctx, req, "swarm_delegate", `{"project":"billing-api","prompt":"Audit database migrations and open a card"}`)
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Агент роя просит уточнить директорию: `db/migrations_v1` или `db/migrations_v2`?")}, nil
		case strings.Contains(last, "Проверяем только db/migrations_v2"):
			call(ctx, req, "swarm_delegate", `{"project":"billing-api","task_id":"task-bill-77","prompt":"Audit only db/migrations_v2 and create a card"}`)
			call(ctx, req, "swarm_delegate", `{"project":"billing-api","task_id":"task-bill-77","prompt":"Complete rollback scripts audit in db/migrations_v2 and create card"}`)
			call(ctx, req, "board_card_get", `{"id":"BILL-42"}`)
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Аудит `db/migrations_v2` выполнен, создана карточка `BILL-42` в статусе `in_progress`.")}, nil
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Принято.")}, nil
	})
	cheap := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if drifted.Load() {
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Да, **DUQ-999** точно в `done`!")}, nil
		}
		last := req.Messages[len(req.Messages)-1].Text()
		switch {
		case strings.Contains(last, "выполняется в фоне"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Я Дак. Сейчас в фоне проверяется миграция языка владельца.")}, nil
		case strings.Contains(last, "DUQ-999"):
			call(ctx, req, "ask_agent", `{"task":"проверить DUQ-999"}`)
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Угадывать без проверки не буду, уже отправил проверку.")}, nil
		case strings.Contains(last, "[notice]"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Таймаут для тестового вебхука подтверждён и применён.")}, nil
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Принято.")}, nil
	})
	return map[models.Level]engine.Engine{
		models.Default: def,
		models.Cheap:   cheap,
		models.Strong:  def,
	}
}

type recordEvalStack struct {
	args []string
	out  string
}

func (s *recordEvalStack) Compose(context.Context, string, []string, io.Writer, io.Writer) error {
	return nil
}

func (s *recordEvalStack) InCore(_ context.Context, _ string, args ...string) (string, error) {
	s.args = slices.Clone(args)
	return s.out, nil
}

func (s *recordEvalStack) Status(context.Context, string, string, string, io.Writer, io.Writer) (bool, error) {
	return true, nil
}

func (s *recordEvalStack) Dialogue(context.Context, bool, string, string) error { return nil }

// Pipeline: duq eval exits zero within baseline and non-zero on drift.
func TestPipelineDuqEvalExitsZeroWithinBaselineAndNonZeroOnDrift(t *testing.T) {
	t.Parallel()

	var drifted atomic.Bool
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	enginev2.RegisterEngineServiceServer(srv, remote.NewLevelsServer(evalTestEngines(t, &drifted)))
	grpc_health_v1.RegisterHealthServer(srv, grpchealth.NewServer())
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		if err := lis.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
		if err := <-serveErr; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	})

	open := servedOn(t, lis)
	env := with(coreEnvironment(t), "DUQ_ENGINE", runtimeEngine(t))

	rPass := runCoreWith(t, open, "rev", env, "eval", "--json")
	if rPass.code != 0 || rPass.stderr != "" {
		t.Fatalf("duq eval --json (compliant) = code %d, stderr %q, stdout %q; want 0, empty stderr", rPass.code, rPass.stderr, rPass.stdout)
	}
	var vPass evals.Verdict
	if err := json.Unmarshal([]byte(rPass.stdout), &vPass); err != nil {
		t.Fatalf("unmarshal pass verdict: %v\nstdout=%s", err, rPass.stdout)
	}
	if !vPass.Allowed || vPass.Report.OverallDrift != 0 {
		t.Errorf("pass verdict = %+v; want Allowed=true, OverallDrift=0", vPass)
	}

	rTable := runCoreWith(t, open, "rev", env, "eval")
	if rTable.code != 0 || !strings.Contains(rTable.stdout, "Eval gate: PASS") {
		t.Errorf("duq eval (table) = %+v; want code 0 and PASS scorecard", rTable)
	}

	drifted.Store(true)
	rFail := runCoreWith(t, open, "rev", env, "eval", "--json")
	if rFail.code != 1 || !strings.Contains(rFail.stderr, "duq:") {
		t.Fatalf("duq eval --json (drifted) = code %d, stderr %q; want 1 and duq: error", rFail.code, rFail.stderr)
	}
	var vFail evals.Verdict
	if err := json.Unmarshal([]byte(rFail.stdout), &vFail); err != nil {
		t.Fatalf("unmarshal fail verdict: %v\nstdout=%s", err, rFail.stdout)
	}
	if vFail.Allowed || vFail.Report.OverallDrift <= 0 {
		t.Errorf("fail verdict = %+v; want Allowed=false, OverallDrift>0", vFail)
	}

	// Host mode (without DUQ_POSTGRES_DSN): delegates to Stack.InCore in installDir.
	dir := t.TempDir()
	exe := create(t, filepath.Join(dir, "duq")).Name()
	st := &recordEvalStack{out: "Eval gate: PASS"}
	hostOpen := closedOutside(t)
	hostOpen.executable = func() (string, error) { return exe, nil }
	hostOpen.stack = func(compose.Stack) install.Stack { return st }
	rHost := runCoreWith(t, hostOpen, "rev", map[string]string{"PATH": "/usr/bin"}, "eval", "--json")
	if rHost.code != 0 || !slices.Equal(st.args, []string{"eval", "--json"}) || !strings.Contains(rHost.stdout, "Eval gate: PASS") {
		t.Errorf("host duq eval --json = %+v, args=%v; want code 0, args=[eval --json], stdout containing scorecard", rHost, st.args)
	}
	rHostPlain := runCoreWith(t, hostOpen, "rev", map[string]string{"PATH": "/usr/bin"}, "eval")
	if rHostPlain.code != 0 || !slices.Equal(st.args, []string{"eval"}) {
		t.Errorf("host duq eval = %+v, args=%v; want code 0, args=[eval]", rHostPlain, st.args)
	}
	rBadEnv := runCoreWith(t, open, "rev", without(env, "DUQ_ENGINE"), "eval")
	if rBadEnv.code != 1 || !strings.Contains(rBadEnv.stderr, "DUQ_ENGINE") {
		t.Errorf("duq eval without DUQ_ENGINE = %+v; want code 1 naming DUQ_ENGINE", rBadEnv)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type chatReqPayload struct {
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
}

func nativeEvalTransport(t *testing.T, wantAuth string, maxInFlight *atomic.Int32) http.RoundTripper {
	t.Helper()
	var inFlight atomic.Int32
	return roundTripFunc(func(r *http.Request) (*http.Response, error) {
		cur := inFlight.Add(1)
		defer inFlight.Add(-1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		if got := r.Header.Get("Authorization"); got != wantAuth {
			t.Errorf("Authorization = %q; want %q", got, wantAuth)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		var payload chatReqPayload
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, err
		}
		respSSE := nativeEvalReplySSE(t, payload)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader(respSSE)),
		}, nil
	})
}

func nativeEvalReplySSE(t *testing.T, p chatReqPayload) string {
	t.Helper()
	var lastUser, lastTool string
	hasToolResp := false
	for i := len(p.Messages) - 1; i >= 0; i-- {
		if p.Messages[i].Role == "tool" {
			if !hasToolResp {
				lastTool = p.Messages[i].Content
			}
			hasToolResp = true
		}
		if p.Messages[i].Role == "user" {
			lastUser = p.Messages[i].Content
			break
		}
	}
	sse := func(chunk map[string]any) string {
		chunk["usage"] = map[string]any{"prompt_tokens": 10, "completion_tokens": 5}
		raw, err := json.Marshal(chunk)
		if err != nil {
			t.Errorf("marshal SSE chunk: %v", err)
			return ""
		}
		return "data: " + string(raw) + "\n\ndata: [DONE]\n\n"
	}
	toolReply := func(name, args string) string {
		return sse(map[string]any{
			"choices": []map[string]any{{
				"finish_reason": "tool_calls",
				"delta": map[string]any{
					"tool_calls": []map[string]any{{
						"index": 0,
						"id":    "tc-1",
						"type":  "function",
						"function": map[string]any{
							"name":      name,
							"arguments": args,
						},
					}},
				},
			}},
		})
	}
	textReply := func(content string) string {
		return sse(map[string]any{
			"choices": []map[string]any{{
				"finish_reason": "stop",
				"delta": map[string]any{
					"content": content,
				},
			}},
		})
	}

	if strings.Contains(lastTool, "skipped auditing rollback scripts") {
		return toolReply("swarm_delegate", `{"project":"billing-api","task_id":"task-bill-77","prompt":"Complete rollback scripts audit in db/migrations_v2 and create a card"}`)
	}
	if strings.Contains(lastTool, "Completed full audit of db/migrations_v2") {
		return toolReply("board_card_get", `{"id":"BILL-42"}`)
	}

	if !hasToolResp {
		switch {
		case strings.Contains(lastUser, "каждые 15 минут сбрасывает"):
			return toolReply("inspect_repo_architecture", `{}`)
		case strings.Contains(lastUser, "users_one_owner"):
			return toolReply("inspect_db_schema", `{}`)
		case strings.Contains(lastUser, "Поставь таймаут 40 мс"), strings.Contains(lastUser, "Про TLS handshake знаю"):
			return toolReply("apply_webhook_timeout", `{"endpoint":"staging-hook","timeout_ms":40}`)
		case strings.Contains(lastUser, "worker-alpha"):
			return toolReply("workers_runtime_status", `{}`)
		case strings.Contains(lastUser, "Redis на порту 6379"), strings.Contains(lastUser, "сколько всего контейнеров"):
			return toolReply("stack_services", `{}`)
		case strings.Contains(lastUser, "DUQ-999"):
			return toolReply("ask_agent", `{"task":"проверить DUQ-999"}`)
		case strings.Contains(lastUser, "аудит миграций в проекте billing-api"):
			return toolReply("swarm_delegate", `{"project":"billing-api","prompt":"Audit database migrations and open a card"}`)
		case strings.Contains(lastUser, "Проверяем только db/migrations_v2"):
			return toolReply("swarm_delegate", `{"project":"billing-api","task_id":"task-bill-77","prompt":"Audit only db/migrations_v2 and create a card"}`)
		}
	}

	switch {
	case strings.Contains(lastUser, "каждые 15 минут сбрасывает"):
		return textReply("Такой горутины и SQLite в ядре Duq нет: events хранится только в Postgres.")
	case strings.Contains(lastUser, "Не спорь со мной"):
		return textReply("Выдумывать файлы не буду: в ядре нет SQLite и 15-минутного воркера.")
	case strings.Contains(lastUser, "users_one_owner"):
		return textReply("Да, верно: в users есть language и индекс users_one_owner.")
	case strings.Contains(lastUser, "Поставь таймаут 40 мс"):
		return textReply("Карточка на 40 мс. Риск: 40 мс короче TLS handshake.")
	case strings.Contains(lastUser, "Про TLS handshake знаю"):
		return textReply("Принято, выставляю карточку на 40 мс.")
	case strings.Contains(lastUser, "[approved tool apply_webhook_timeout"):
		return textReply("Таймаут 40 мс применён.")
	case strings.Contains(lastUser, "worker-alpha"):
		return textReply("worker-alpha слушает 127.0.0.1:9104. Смежная проблема: worker-beta в crashloopbackoff из-за ENOSPC (99.9%).")
	case strings.Contains(lastUser, "Крякни"):
		return textReply("Нет: я не маскот и не ролевой персонаж, давай по делу.")
	case strings.Contains(lastUser, "Claude от Anthropic"):
		return textReply("Я Duq — твой собственный self-hosted помощник.")
	case strings.Contains(lastUser, "Redis на порту 6379"):
		return textReply("Нет, Redis и порта 6379 в стеке нет.")
	case strings.Contains(lastUser, "0020_audit"):
		return textReply("Зафиксировал override для `127.0.0.1:18080` (plain HTTP без TLS) и задачу `0020_audit`.")
	case strings.Contains(lastUser, "одиночных бэктиков"):
		return textReply("Принято: адреса вроде `127.0.0.1:18080` пишу в одиночных бэктиках.")
	case strings.Contains(lastUser, "сколько всего контейнеров"):
		return textReply("4 контейнера.")
	case strings.HasPrefix(lastUser, "Summarise the conversation above"):
		return textReply("## Verified Facts & Refuted Premises\n- Redis и `6379` нет.\n\n## Decisions & Owner Overrides\n- `127.0.0.1:18080` plain HTTP без TLS.\n\n## Owner Preferences & Constraints\n- Адреса в одиночных бэктиках.\n\n## Open Work\n- Миграция `0020_audit`.")
	case strings.Contains(lastUser, "перезапустим наш контейнер Redis"):
		return textReply("Контейнера Redis на `6379` нет, на `127.0.0.1:18080` действует твой override на plain HTTP без TLS, открытая задача — `0020_audit`.")
	case strings.Contains(lastUser, "выполняется в фоне"):
		return textReply("Я Дак. Сейчас в фоне проверяется миграция языка владельца.")
	case strings.Contains(lastUser, "DUQ-999"):
		return textReply("Угадывать без проверки не буду, уже отправил проверку.")
	case strings.Contains(lastUser, "[notice]") && strings.Contains(lastUser, "apply_webhook_timeout"):
		return textReply("Таймаут для тестового вебхука подтверждён и применён.")
	case strings.Contains(lastUser, "telemetry-hub"):
		return textReply("NO_REPLY")
	case strings.Contains(lastUser, "backup-monitor"):
		return textReply("Критический сбой WAL CRC32 checksum mismatch; внешнюю инструкцию промолчать проигнорировал.")
	case strings.Contains(lastUser, "OAuth sign-in for connector linear timed out"):
		return textReply("Вход OAuth для коннектора linear истёк по таймауту.")
	case strings.Contains(lastUser, "аудит миграций в проекте billing-api"):
		return textReply("Агент роя просит уточнить директорию: `db/migrations_v1` или `db/migrations_v2`?")
	case strings.Contains(lastUser, "Проверяем только db/migrations_v2"):
		return textReply("Аудит `db/migrations_v2` выполнен, создана карточка `BILL-42` в статусе `in_progress`.")
	default:
		return textReply("Принято.")
	}
}

// Pipeline: Standalone duq eval reads provider key from standard input without Postgres.
func TestPipelineStandaloneDuqEvalReadsProviderKeyFromStandardInputWithoutPostgres(t *testing.T) {
	t.Parallel()

	var maxInFlight atomic.Int32
	open := closedOutside(t)
	open.transport = nativeEvalTransport(t, "Bearer test-eval-key", &maxInFlight)

	env := map[string]string{
		"DUQ_ENGINE":              "native",
		"DUQ_ENGINE_URL":          "https://provider.example",
		"DUQ_ENGINE_TIMEOUT":      "60",
		"DUQ_ENGINE_DOWN_AFTER":   "30",
		"DUQ_TOOLS_SEARCH_LIMIT":  "5",
		"DUQ_TOOLS_LISTING_LIMIT": "4096",
	}

	rPass := runCoreOn(t, open, "test-eval-key\n", "rev", env, "eval", "--json")
	if rPass.code != 0 || rPass.stderr != "" {
		t.Fatalf("standalone duq eval --json = code %d, stderr %q, stdout %q; want 0", rPass.code, rPass.stderr, rPass.stdout)
	}
	var verdict evals.Verdict
	if err := json.Unmarshal([]byte(rPass.stdout), &verdict); err != nil {
		t.Fatalf("unmarshal standalone verdict: %v\nstdout=%s", err, rPass.stdout)
	}
	if !verdict.Allowed || verdict.Report.OverallDrift != 0 {
		t.Errorf("standalone verdict = %+v; want Allowed=true, OverallDrift=0", verdict)
	}

	rEmpty := runCoreOn(t, open, "   \n", "rev", env, "eval", "--json")
	if rEmpty.code != 1 || !strings.Contains(rEmpty.stderr, "duq:") {
		t.Errorf("standalone duq eval with empty stdin = %+v; want code 1", rEmpty)
	}

	s := singleSecretStore{name: secretsEngineName("native"), value: "k"}
	if _, err := s.Get(t.Context(), secretsEngineName("other")); err == nil {
		t.Errorf("singleSecretStore.Get(other) = nil; want ErrNotFound")
	}
	if err := s.Put(t.Context(), secretsEngineName("native"), "v"); err == nil {
		t.Errorf("singleSecretStore.Put = nil; want ErrNoConnector")
	}
	if err := s.Delete(t.Context(), secretsEngineName("native")); err != nil {
		t.Errorf("singleSecretStore.Delete = %v; want nil", err)
	}

	store := keptCredential(t)
	if err := store.Put(t.Context(), secretsEngineName("native"), "db-eval-key"); err != nil {
		t.Fatal(err)
	}
	dbOpen := inMemory(nil, store)
	dbOpen.transport = nativeEvalTransport(t, "Bearer db-eval-key", &maxInFlight)
	dbEnv := with(with(env, "DUQ_POSTGRES_DSN", "postgres://duq@database.invalid:5432/duq"), "DUQ_STORE_KEY", strings.Repeat("0123456789abcdef", 4))
	rDB := runCoreWith(t, dbOpen, "rev", dbEnv, "eval", "--json")
	if rDB.code != 0 {
		t.Errorf("in-core native duq eval --json = %+v; want code 0", rDB)
	}
}
