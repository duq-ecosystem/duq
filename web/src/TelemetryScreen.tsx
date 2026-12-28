import { useEffect, useState } from 'preact/hooks';
import type { Client } from './App';
import { showError } from './App';
import type { GetTelemetryResponse, TelemetrySpan } from './gen/duq/client/v1/client_pb';

const WINDOWS = ['1h', '24h', '7d'] as const;
type TelemetryWindow = (typeof WINDOWS)[number];

export function formatCompactCount(n: bigint | number): string {
  const num = typeof n === 'bigint' ? Number(n) : n;
  if (!Number.isFinite(num) || num <= 0) return '0';
  if (num >= 1_000_000) return `${(num / 1_000_000).toFixed(1)}M`;
  if (num >= 1_000) return `${(num / 1_000).toFixed(1)}k`;
  return String(Math.round(num));
}

export function formatDurationMs(ms: bigint | number): string {
  const num = typeof ms === 'bigint' ? Number(ms) : ms;
  if (!Number.isFinite(num) || num <= 0) return '0ms';
  if (num >= 1000) return `${(num / 1000).toFixed(2)}s`;
  return `${Math.round(num)}ms`;
}

export function formatUptime(seconds: bigint | number): string {
  const s = typeof seconds === 'bigint' ? Number(seconds) : seconds;
  if (!Number.isFinite(s) || s <= 0) return '0s';
  const days = Math.floor(s / 86400);
  const hours = Math.floor((s % 86400) / 3600);
  const mins = Math.floor((s % 3600) / 60);
  if (days > 0) return `${days}d ${hours}h`;
  if (hours > 0) return `${hours}h ${mins}m`;
  if (mins > 0) return `${mins}m`;
  return `${Math.floor(s)}s`;
}

function cacheHitPercent(input: bigint, cacheRead: bigint): string {
  if (input <= 0n) return '0%';
  const pct = Number((cacheRead * 100n) / input);
  return `${pct}% cached`;
}

function spanSummary(sp: TelemetrySpan): string {
  const attrs = sp.attributes;
  const parts: string[] = [];
  if (attrs['gen_ai.tool.name']) parts.push(attrs['gen_ai.tool.name']);
  if (attrs['gen_ai.system']) parts.push(attrs['gen_ai.system']);
  if (attrs['rpc.method']) parts.push(attrs['rpc.method']);
  if (attrs['duq.trigger.name']) parts.push(attrs['duq.trigger.name']);
  if (sp.traceId) parts.push(sp.traceId.slice(0, 8));
  return parts.join(' · ');
}

export function TelemetryScreen({ client }: { client: Client }) {
  const [windowVal, setWindowVal] = useState<TelemetryWindow>('24h');
  const [data, setData] = useState<GetTelemetryResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [errorsOnly, setErrorsOnly] = useState(false);

  const load = (w: TelemetryWindow) => {
    setLoading(true);
    client
      .getTelemetry({ window: w })
      .then((res) => setData(res))
      .catch(showError)
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    load(windowVal);
  }, [client, windowVal]);

  const turns = data?.turns;
  const tokens = data?.tokens;
  const totalTokens = (tokens?.inputTokens ?? 0n) + (tokens?.outputTokens ?? 0n);
  const visibleSpans = (data?.spans ?? []).filter((sp) => !errorsOnly || sp.status === 'error');

  return (
    <div>
      <div class="page-head">
        <h1 class="page-title">Telemetry</h1>
        <button type="button" class="btn-ghost" onClick={() => load(windowVal)}>
          Refresh
        </button>
      </div>

      <div class="section">
        <div class="row">
          <span class="title">Window</span>
          <div class="segmented" role="group" aria-label="Telemetry window">
            {WINDOWS.map((w) => (
              <button
                type="button"
                key={w}
                class={windowVal === w ? 'active' : ''}
                onClick={() => setWindowVal(w)}
              >
                {w}
              </button>
            ))}
          </div>
        </div>
      </div>

      {loading && !data ? (
        <div class="section">
          <div class="skeleton-row">
            <div class="skeleton-line" />
            <div class="skeleton-line short" />
          </div>
        </div>
      ) : data ? (
        <>
          <div class="bento-grid-3">
            <div class={turns && turns.failed > 0n ? 'bento-card bento-err' : 'bento-card'}>
              <span class="bento-label">Turns ({data.window})</span>
              <span class="bento-metric mono">{String(turns?.total ?? 0n)}</span>
              <span class="bento-sub">
                {turns && turns.failed > 0n
                  ? `${turns.failed} failed · p95 ${formatDurationMs(turns.p95DurationMs)}`
                  : `${turns?.answered ?? 0n} ok · avg ${formatDurationMs(turns?.avgDurationMs ?? 0n)}`}
              </span>
            </div>
            <div class="bento-card">
              <span class="bento-label">Tokens</span>
              <span class="bento-metric mono">{formatCompactCount(totalTokens)}</span>
              <span class="bento-sub">{cacheHitPercent(tokens?.inputTokens ?? 0n, tokens?.cacheReadTokens ?? 0n)}</span>
            </div>
            <div class="bento-card">
              <span class="bento-label">Uptime</span>
              <span class="bento-metric mono">{formatUptime(data.uptimeSeconds)}</span>
              <span class="bento-sub">{`${turns?.compactions ?? 0n} compactions`}</span>
            </div>
          </div>

          <div class="section-title">Engines</div>
          <div class="section">
            {data.engines.length === 0 ? (
              <div class="empty">No engine calls in this window.</div>
            ) : (
              data.engines.map((e) => (
                <div class="row" key={`${e.engine}-${e.level}`}>
                  <div class="row-main">
                    <div class="title mono">
                      {e.engine} ({e.level})
                    </div>
                    <div class="subtitle mono">
                      {`${e.calls} calls · avg ${formatDurationMs(e.avgDurationMs)} · ${formatCompactCount(e.inputTokens + e.outputTokens)} tok`}
                    </div>
                  </div>
                  <div class="row-end">
                    <span class={e.errors > 0n ? 'status-pill status-err' : 'status-pill'}>
                      <span class="status-dot" aria-hidden="true" />
                      {e.errors > 0n ? `${e.errors} err` : 'ok'}
                    </span>
                  </div>
                </div>
              ))
            )}
          </div>

          <div class="section-title">Tools</div>
          <div class="section">
            {data.tools.length === 0 ? (
              <div class="empty">No tool calls in this window.</div>
            ) : (
              data.tools.map((t) => (
                <div class="row" key={t.name}>
                  <div class="row-main">
                    <div class="title mono">{t.name}</div>
                    <div class="subtitle mono">
                      {`${t.calls} calls · avg ${formatDurationMs(t.avgDurationMs)} · max ${formatDurationMs(t.maxDurationMs)}`}
                    </div>
                  </div>
                  <div class="row-end">
                    <span class={t.errors > 0n ? 'status-pill status-err' : 'status-pill'}>
                      <span class="status-dot" aria-hidden="true" />
                      {t.errors > 0n ? `${t.errors} err` : 'ok'}
                    </span>
                  </div>
                </div>
              ))
            )}
          </div>

          <div class="section-title">Failures</div>
          <div class="section">
            {data.failures.length === 0 ? (
              <div class="empty">No failures in this window.</div>
            ) : (
              data.failures.map((f, idx) => (
                <div class="row" key={`${f.turn}-${idx}`}>
                  <div class="row-lead">
                    <span class="dot-only dot-err" aria-hidden="true" />
                    <div class="row-main">
                      <div class="title">
                        <span class="badge mono">{f.category}</span> {f.kind || 'turn'} #{String(f.turn)}
                      </div>
                      <div class="subtitle">{f.message}</div>
                    </div>
                  </div>
                </div>
              ))
            )}
          </div>

          <div class="section-head">
            <div class="section-title">Live Spans</div>
            <div class="segmented" role="group" aria-label="Span filter">
              <button type="button" class={!errorsOnly ? 'active' : ''} onClick={() => setErrorsOnly(false)}>
                All
              </button>
              <button type="button" class={errorsOnly ? 'active' : ''} onClick={() => setErrorsOnly(true)}>
                Errors
              </button>
            </div>
          </div>
          <div class="section">
            {visibleSpans.length === 0 ? (
              <div class="empty">No spans recorded yet.</div>
            ) : (
              visibleSpans.map((sp) => (
                <div class="row" key={`${sp.traceId}-${sp.spanId}`}>
                  <div class="row-lead">
                    <span class={sp.status === 'error' ? 'dot-only dot-err' : 'dot-only'} aria-hidden="true" />
                    <div class="row-main">
                      <div class="title mono">{sp.name}</div>
                      <div class="subtitle mono">{sp.error ? `${spanSummary(sp)} · ${sp.error}` : spanSummary(sp)}</div>
                    </div>
                  </div>
                  <span class="activity-time mono">{formatDurationMs(sp.durationMs)}</span>
                </div>
              ))
            )}
          </div>
        </>
      ) : null}
    </div>
  );
}
