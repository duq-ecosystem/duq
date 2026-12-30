import { useEffect, useMemo, useRef, useState } from 'preact/hooks';
import type { Transport } from '@connectrpc/connect';
import { connectConnector, makeClient, removeConnector, type Client } from './api';
import type {
  ActivityItem,
  Connector,
  GetEngineQuotaResponse,
  GetStatusResponse,
  GetTelemetryResponse,
  Offer,
  QuotaGroup,
  SkillSummary,
} from './gen/duq/client/v1/client_pb';
import { webApp } from './telegram';
import { AddNodeScreen, NodeDetailScreen, NodesScreen } from './NodesScreens';
import { SkillEditorScreen, SkillsScreen } from './SkillsScreens';
import { TelemetryScreen, formatCompactCount } from './TelemetryScreen';

export type Route =
  | { kind: 'home' }
  | { kind: 'connectors' }
  | { kind: 'activity' }
  | { kind: 'telemetry' }
  | { kind: 'skills' }
  | { kind: 'add-skill' }
  | { kind: 'skill'; name: string }
  | { kind: 'engine' }
  | { kind: 'nodes' }
  | { kind: 'add-node' }
  | { kind: 'node'; name: string; title?: string }
  | { kind: 'channels' }
  | { kind: 'voice' }
  | { kind: 'connector'; name: string; title?: string }
  | { kind: 'add' };

type TopTabKind = 'home' | 'connectors' | 'activity';

function isTopTabRoute(r: Route): r is { kind: TopTabKind } {
  return r.kind === 'home' || r.kind === 'connectors' || r.kind === 'activity';
}

function routeHash(r: Route): string {
  switch (r.kind) {
    case 'home':
      return '#/';
    case 'connectors':
      return '#/connectors';
    case 'activity':
      return '#/activity';
    case 'telemetry':
      return '#/telemetry';
    case 'skills':
      return '#/skills';
    case 'add-skill':
      return '#/skills/new';
    case 'skill':
      return `#/skills/${encodeURIComponent(r.name)}`;
    case 'engine':
      return '#/engine';
    case 'nodes':
      return '#/nodes';
    case 'add-node':
      return '#/nodes/add';
    case 'node':
      return `#/nodes/${encodeURIComponent(r.name)}`;
    case 'channels':
      return '#/channels';
    case 'voice':
      return '#/voice';
    case 'add':
      return '#/add';
    case 'connector':
      return `#/connectors/${encodeURIComponent(r.name)}`;
  }
}

function routeLabel(r: Route): string {
  switch (r.kind) {
    case 'home':
      return 'Home';
    case 'connectors':
      return 'Connectors';
    case 'activity':
      return 'Activity';
    case 'telemetry':
      return 'Telemetry';
    case 'skills':
      return 'Skills';
    case 'add-skill':
      return 'New skill';
    case 'skill':
      return r.name;
    case 'engine':
      return 'Engine';
    case 'nodes':
      return 'Nodes';
    case 'add-node':
      return 'Add node';
    case 'node':
      return r.title || r.name;
    case 'channels':
      return 'Channels';
    case 'voice':
      return 'Voice';
    case 'add':
      return 'Add connector';
    case 'connector':
      return r.title || r.name;
  }
}

function sameRoute(a: Route, b: Route): boolean {
  if (a.kind !== b.kind) return false;
  if (a.kind === 'connector' && b.kind === 'connector') return a.name === b.name;
  if (a.kind === 'node' && b.kind === 'node') return a.name === b.name;
  if (a.kind === 'skill' && b.kind === 'skill') return a.name === b.name;
  return true;
}

function defaultStackFor(r: Route): Route[] {
  if (isTopTabRoute(r)) return [r];
  if (r.kind === 'add-node' || r.kind === 'node') {
    return [{ kind: 'home' }, { kind: 'nodes' }, r];
  }
  if (r.kind === 'add-skill' || r.kind === 'skill') {
    return [{ kind: 'home' }, { kind: 'skills' }, r];
  }
  if (
    r.kind === 'engine' ||
    r.kind === 'nodes' ||
    r.kind === 'channels' ||
    r.kind === 'voice' ||
    r.kind === 'telemetry' ||
    r.kind === 'skills'
  ) {
    return [{ kind: 'home' }, r];
  }
  return [{ kind: 'connectors' }, r];
}

function parseRoute(hash: string): Route {
  if (hash === '#/connectors') return { kind: 'connectors' };
  if (hash === '#/activity') return { kind: 'activity' };
  if (hash === '#/telemetry') return { kind: 'telemetry' };
  if (hash === '#/skills') return { kind: 'skills' };
  if (hash === '#/skills/new') return { kind: 'add-skill' };
  if (hash.startsWith('#/skills/')) {
    return { kind: 'skill', name: decodeURIComponent(hash.slice('#/skills/'.length)) };
  }
  if (hash === '#/engine') return { kind: 'engine' };
  if (hash === '#/nodes') return { kind: 'nodes' };
  if (hash === '#/nodes/add') return { kind: 'add-node' };
  if (hash.startsWith('#/nodes/')) {
    return { kind: 'node', name: decodeURIComponent(hash.slice('#/nodes/'.length)) };
  }
  if (hash === '#/channels') return { kind: 'channels' };
  if (hash === '#/voice' || hash === '#/settings' || hash === '#/system') return { kind: 'voice' };
  if (hash === '#/add') return { kind: 'add' };
  if (hash.startsWith('#/connectors/')) {
    return { kind: 'connector', name: decodeURIComponent(hash.slice('#/connectors/'.length)) };
  }
  return { kind: 'home' };
}

function voiceBadge(status: GetStatusResponse | null): { cls: string; label: string } {
  if (!status) return { cls: 'status-pill status-wait', label: '…' };
  if (!status.voiceEnabled) return { cls: 'status-pill status-wait', label: 'Off' };
  if (status.voiceHealthy) return { cls: 'status-pill', label: 'Healthy' };
  return { cls: 'status-pill status-err', label: 'Down' };
}

function dotTone(state: string, error?: string): string {
  if (error || state.includes('error') || state.includes('failed')) return 'dot-only dot-err';
  if (state.startsWith('waits') || state === 'withheld' || state === 'joined' || state === 'running') {
    return 'dot-only dot-wait';
  }
  return 'dot-only';
}

export function formatNodeVersion(version: string): string {
  if (!version) return '';
  if (version.startsWith('android-')) {
    const rest = version.slice('android-'.length);
    return /^[0-9a-f]{12,40}$/i.test(rest) ? `android-${rest.slice(0, 8)}` : version;
  }
  if (/^[0-9a-f]{12,40}$/i.test(version)) return version.slice(0, 8);
  return version.startsWith('v') ? version : `v${version}`;
}

export function showError(err: unknown) {
  const msg = err instanceof Error ? err.message : String(err);
  webApp()?.showAlert(msg);
}

function statusTone(state: string, error?: string): string {
  if (error || state.includes('error') || state.includes('failed')) return 'status-pill status-err';
  if (state.startsWith('waits') || state === 'withheld' || state === 'joined' || state === 'running') {
    return 'status-pill status-wait';
  }
  return 'status-pill';
}

function toolSummary(c: Connector): string {
  if (c.tools.length === 0) return c.place;
  return c.tools.length === 1 ? '1 tool' : `${c.tools.length} tools`;
}

function shortTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

export function clampQuotaPercent(fraction: number): number {
  if (!Number.isFinite(fraction)) return 0;
  return Math.max(0, Math.min(100, Math.round(fraction * 100)));
}

function quotaTone(pct: number): 'ok' | 'warn' | 'err' {
  if (pct < 10) return 'err';
  if (pct < 25) return 'warn';
  return 'ok';
}

function shortQuotaWindow(win: string, fallback: string): string {
  const lower = win.trim().toLowerCase();
  if (lower === '5h') return '5h';
  if (lower === 'weekly') return 'Wk';
  return win.trim() || fallback;
}

export function formatQuotaReset(iso: string, nowMs = Date.now()): string {
  if (!iso) return '';
  const ts = new Date(iso).getTime();
  if (Number.isNaN(ts)) return '';
  const diffSec = Math.floor((ts - nowMs) / 1000);
  if (diffSec <= 0) return 'resetting soon';
  const days = Math.floor(diffSec / 86400);
  const hours = Math.floor((diffSec % 86400) / 3600);
  const mins = Math.floor((diffSec % 3600) / 60);
  if (days > 0) return `resets in ${days}d ${hours}h`;
  if (hours > 0) return `resets in ${hours}h ${mins}m`;
  return `resets in ${Math.max(1, mins)}m`;
}

function selectPrimaryQuotaGroup(groups: QuotaGroup[], defaultModel: string): QuotaGroup | null {
  if (groups.length === 0) return null;
  const m = defaultModel.toLowerCase();
  if (m.includes('claude') || m.includes('gpt')) {
    const thirdParty = groups.find((g) => {
      const n = g.name.toLowerCase();
      return n.includes('claude') || n.includes('gpt');
    });
    if (thirdParty) return thirdParty;
  }
  if (m.includes('gemini')) {
    const gemini = groups.find((g) => g.name.toLowerCase().includes('gemini'));
    if (gemini) return gemini;
  }
  return groups[0];
}

const TOP_TABS = [
  { kind: 'home', hash: '#/' },
  { kind: 'connectors', hash: '#/connectors' },
  { kind: 'activity', hash: '#/activity' },
] as const;

export function App({ transport }: { transport: Transport }) {
  const client = useMemo(() => makeClient(transport), [transport]);
  const [stack, setStack] = useState<Route[]>(() => defaultStackFor(parseRoute(window.location.hash)));
  const skipHashRef = useRef<string | null>(null);

  const route = stack[stack.length - 1];
  const isTopTab = stack.length === 1 && isTopTabRoute(route);

  const syncHash = (nextRoute: Route) => {
    const h = routeHash(nextRoute);
    if (window.location.hash !== h) {
      skipHashRef.current = h;
      window.location.hash = h;
    }
  };

  const push = (next: Route) => {
    setStack((prev) => {
      const top = prev[prev.length - 1];
      if (sameRoute(top, next)) return prev;
      syncHash(next);
      return [...prev, next];
    });
  };

  const pop = (toIndex?: number) => {
    setStack((prev) => {
      if (prev.length <= 1) return prev;
      const targetIdx = toIndex === undefined ? prev.length - 2 : Math.max(0, Math.min(toIndex, prev.length - 2));
      const next = prev.slice(0, targetIdx + 1);
      syncHash(next[next.length - 1]);
      return next;
    });
  };

  const replaceTop = (next: Route) => {
    setStack((prev) => {
      const updated = [...prev.slice(0, -1), next];
      syncHash(next);
      return updated;
    });
  };

  const setConnectorTitle = (name: string, title: string) => {
    if (!title || title === name) return;
    setStack((prev) => {
      let changed = false;
      const next = prev.map((r) => {
        if (r.kind === 'connector' && r.name === name && r.title !== title) {
          changed = true;
          return { ...r, title };
        }
        return r;
      });
      return changed ? next : prev;
    });
  };

  useEffect(() => {
    const tg = webApp();
    tg?.ready();
    tg?.expand();
    tg?.setHeaderColor?.('#09090B');
    tg?.setBackgroundColor?.('#09090B');
    const onHash = () => {
      if (skipHashRef.current === window.location.hash) {
        skipHashRef.current = null;
        return;
      }
      skipHashRef.current = null;
      const parsed = parseRoute(window.location.hash);
      setStack((prev) => {
        if (isTopTabRoute(parsed)) return [parsed];
        if (prev.length > 1 && sameRoute(parsed, prev[prev.length - 2])) {
          return prev.slice(0, -1);
        }
        if (sameRoute(parsed, prev[prev.length - 1])) return prev;
        return defaultStackFor(parsed);
      });
    };
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  }, []);

  useEffect(() => {
    const tg = webApp();
    if (!tg) return;
    const onBack = () => pop();
    if (stack.length <= 1) {
      tg.BackButton.hide();
      return;
    }
    tg.BackButton.show();
    tg.BackButton.onClick(onBack);
    return () => {
      tg.BackButton.offClick(onBack);
      tg.BackButton.hide();
    };
  }, [stack.length]);

  const activeIdx = isTopTab ? TOP_TABS.findIndex((tab) => tab.kind === route.kind) : -1;
  const [dragX, setDragX] = useState(0);
  const [dragging, setDragging] = useState(false);
  const [subDragX, setSubDragX] = useState(0);
  const [subDragging, setSubDragging] = useState(false);
  const [prevTab, setPrevTab] = useState<number | null>(null);
  const touchRef = useRef<{ x: number; y: number; t: number; axis: 'x' | 'y' | null; mode: 'tab' | 'back' } | null>(null);

  useEffect(() => {
    if (prevTab === null) return;
    const id = window.setTimeout(() => setPrevTab(null), 260);
    return () => window.clearTimeout(id);
  }, [prevTab]);

  const switchTopTab = (kind: TopTabKind) => {
    if (isTopTab && activeIdx >= 0 && TOP_TABS[activeIdx].kind !== kind) {
      setPrevTab(activeIdx);
    }
    const next: Route = { kind };
    syncHash(next);
    setStack([next]);
  };

  const onTouchStart = (e: TouchEvent) => {
    if (e.touches.length !== 1) return;
    const tag = (e.target as HTMLElement | null)?.tagName;
    if (tag === 'INPUT' || tag === 'TEXTAREA') return;
    const x = e.touches[0].clientX;
    const y = e.touches[0].clientY;
    if (isTopTab) {
      touchRef.current = { x, y, t: Date.now(), axis: null, mode: 'tab' };
      return;
    }
    if (stack.length > 1 && x <= 40) {
      touchRef.current = { x, y, t: Date.now(), axis: null, mode: 'back' };
    }
  };

  const onTouchMove = (e: TouchEvent) => {
    const start = touchRef.current;
    if (!start || e.touches.length !== 1) return;
    const dx = e.touches[0].clientX - start.x;
    const dy = e.touches[0].clientY - start.y;
    if (start.axis === null) {
      if (Math.abs(dx) <= 8 && Math.abs(dy) <= 8) return;
      start.axis = Math.abs(dx) > Math.abs(dy) * 1.15 ? 'x' : 'y';
    }
    if (start.axis !== 'x') return;
    if (start.mode === 'tab' && isTopTab) {
      const atEdge = (activeIdx === 0 && dx > 0) || (activeIdx === TOP_TABS.length - 1 && dx < 0);
      setDragging(true);
      setDragX(atEdge ? dx * 0.25 : dx);
      return;
    }
    if (start.mode === 'back' && stack.length > 1) {
      setSubDragging(true);
      setSubDragX(Math.max(0, dx));
    }
  };

  const onTouchEnd = (e: TouchEvent) => {
    const start = touchRef.current;
    touchRef.current = null;
    setDragging(false);
    setDragX(0);
    setSubDragging(false);
    setSubDragX(0);
    if (!start || start.axis !== 'x' || e.changedTouches.length !== 1) return;
    const t = e.changedTouches[0];
    const dx = t.clientX - start.x;
    const dt = Math.max(1, Date.now() - start.t);
    const velocity = Math.abs(dx) / dt;
    if (start.mode === 'tab' && isTopTab) {
      if (Math.abs(dx) < 56 && !(Math.abs(dx) >= 24 && velocity > 0.35)) return;
      const next = dx < 0 ? activeIdx + 1 : activeIdx - 1;
      if (next >= 0 && next < TOP_TABS.length) {
        setPrevTab(activeIdx);
        const target: Route = { kind: TOP_TABS[next].kind };
        syncHash(target);
        setStack([target]);
      }
      return;
    }
    if (start.mode === 'back' && stack.length > 1) {
      if (dx >= 64 || (dx >= 28 && velocity > 0.35)) {
        pop();
      }
    }
  };

  const onTouchCancel = () => {
    touchRef.current = null;
    setDragging(false);
    setDragX(0);
    setSubDragging(false);
    setSubDragX(0);
  };

  const renderTopTab = (kind: TopTabKind) => {
    switch (kind) {
      case 'connectors':
        return <ConnectorsScreen client={client} onOpenRoute={push} />;
      case 'activity':
        return <ActivityScreen client={client} />;
      case 'home':
        return <HomeScreen client={client} onOpenRoute={push} onSwitchTab={switchTopTab} />;
    }
  };

  return (
    <div
      class="app-shell"
      onTouchStart={onTouchStart}
      onTouchMove={onTouchMove}
      onTouchEnd={onTouchEnd}
      onTouchCancel={onTouchCancel}
    >
      {!isTopTab && (
        <div
          key={routeHash(route)}
          class={subDragging ? 'sub-layer dragging' : 'sub-layer'}
          style={subDragX > 0 ? { transform: `translate3d(${subDragX}px, 0, 0)` } : undefined}
        >
          <SubHeader stack={stack} onPop={pop} />
          {route.kind === 'connector' && (
            <ConnectorScreen
              client={client}
              name={route.name}
              onTitle={(title) => setConnectorTitle(route.name, title)}
              onRenamed={(name) => replaceTop({ kind: 'connector', name })}
              onRemoved={() => pop()}
            />
          )}
          {route.kind === 'add' && (
            <AddConnectorScreen
              client={client}
              onConnected={(name) => replaceTop({ kind: 'connector', name })}
            />
          )}
          {route.kind === 'engine' && <EngineScreen client={client} />}
          {route.kind === 'nodes' && <NodesScreen client={client} onOpenRoute={push} />}
          {route.kind === 'add-node' && <AddNodeScreen client={client} />}
          {route.kind === 'node' && <NodeDetailScreen client={client} name={route.name} onRemoved={() => pop()} />}
          {route.kind === 'channels' && <ChannelsScreen client={client} />}
          {route.kind === 'voice' && <VoiceScreen client={client} />}
          {route.kind === 'telemetry' && <TelemetryScreen client={client} />}
          {route.kind === 'skills' && <SkillsScreen client={client} onOpenRoute={push} />}
          {route.kind === 'add-skill' && (
            <SkillEditorScreen
              client={client}
              mode="create"
              onSaved={(name) => replaceTop({ kind: 'skill', name })}
            />
          )}
          {route.kind === 'skill' && (
            <SkillEditorScreen
              client={client}
              mode="edit"
              name={route.name}
              onSaved={() => {}}
              onDeleted={() => pop()}
            />
          )}
        </div>
      )}
      {isTopTab && (
        <div class="tab-viewport">
          <div
            class={dragging ? 'tab-track dragging' : 'tab-track'}
            style={{ transform: `translate3d(calc(${-activeIdx * 100}% + ${dragX}px), 0, 0)` }}
          >
            {TOP_TABS.map((tab, idx) => {
              const shouldMount =
                idx === activeIdx ||
                idx === prevTab ||
                (dragging && ((dragX < 0 && idx === activeIdx + 1) || (dragX > 0 && idx === activeIdx - 1)));
              return (
                <div key={tab.kind} class="tab-pane" aria-hidden={idx !== activeIdx}>
                  {shouldMount && renderTopTab(tab.kind)}
                </div>
              );
            })}
          </div>
        </div>
      )}
      {isTopTab && <TabBar active={route.kind as TopTabKind} onNavigate={switchTopTab} />}
    </div>
  );
}

function SubHeader({ stack, onPop }: { stack: Route[]; onPop: (toIndex?: number) => void }) {
  const parent = stack[stack.length - 2];
  return (
    <header class="sub-header">
      <button type="button" class="back-btn" onClick={() => onPop()}>
        <span class="back-chevron" aria-hidden="true">‹</span>
        <span>{routeLabel(parent)}</span>
      </button>
      <nav class="breadcrumbs" aria-label="Breadcrumb">
        {stack.map((item, idx) => {
          const isLast = idx === stack.length - 1;
          return (
            <span key={`${routeHash(item)}-${idx}`} style={{ display: 'inline-flex', alignItems: 'center', gap: '5px', minWidth: 0 }}>
              {idx > 0 && <span class="crumb-sep" aria-hidden="true">/</span>}
              {isLast ? (
                <span class="crumb-current">{routeLabel(item)}</span>
              ) : (
                <button type="button" class="crumb-btn" onClick={() => onPop(idx)}>
                  {routeLabel(item)}
                </button>
              )}
            </span>
          );
        })}
      </nav>
    </header>
  );
}

function TabBar({
  active,
  onNavigate,
}: {
  active: TopTabKind;
  onNavigate: (kind: TopTabKind) => void;
}) {
  return (
    <nav class="tabbar" aria-label="Primary">
      <button type="button" class={active === 'home' ? 'tab-btn active' : 'tab-btn'} onClick={() => onNavigate('home')}>
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <path d="M3 10.5 12 3l9 7.5" />
          <path d="M5 9.5V21h14V9.5" />
        </svg>
        <span>Home</span>
      </button>
      <button
        type="button"
        class={active === 'connectors' ? 'tab-btn active' : 'tab-btn'}
        onClick={() => onNavigate('connectors')}
      >
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <rect x="3" y="3" width="7" height="7" rx="2" />
          <rect x="14" y="3" width="7" height="7" rx="2" />
          <rect x="3" y="14" width="7" height="7" rx="2" />
          <rect x="14" y="14" width="7" height="7" rx="2" />
        </svg>
        <span>Connectors</span>
      </button>
      <button
        type="button"
        class={active === 'activity' ? 'tab-btn active' : 'tab-btn'}
        onClick={() => onNavigate('activity')}
      >
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <polyline points="22 12 18 12 15 21 9 3 6 12 2 12" />
        </svg>
        <span>Activity</span>
      </button>
    </nav>
  );
}

export type { Client };

function HomeScreen({
  client,
  onOpenRoute,
  onSwitchTab,
}: {
  client: Client;
  onOpenRoute: (route: Route) => void;
  onSwitchTab: (kind: TopTabKind) => void;
}) {
  const [status, setStatus] = useState<GetStatusResponse | null>(null);
  const [quota, setQuota] = useState<GetEngineQuotaResponse | null>(null);
  const [connectors, setConnectors] = useState<Connector[]>([]);
  const [recent, setRecent] = useState<ActivityItem[]>([]);
  const [telemetry, setTelemetry] = useState<GetTelemetryResponse | null>(null);
  const [skillsList, setSkillsList] = useState<SkillSummary[] | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let active = true;
    void Promise.allSettled([
      client.listConnectors({}),
      client.getStatus({}),
      client.listActivity({ limit: 3 }),
      client.getTelemetry({ window: '24h' }),
      client.listSkills({}),
      client.getEngineQuota({}),
    ])
      .then(([connRes, statRes, actRes, telRes, skillsRes, quotaRes]) => {
        if (!active) return;
        if (connRes.status === 'fulfilled') setConnectors(connRes.value.connectors);
        if (statRes.status === 'fulfilled') setStatus(statRes.value);
        if (actRes.status === 'fulfilled') setRecent(actRes.value.items);
        if (telRes.status === 'fulfilled') setTelemetry(telRes.value);
        if (skillsRes.status === 'fulfilled') setSkillsList(skillsRes.value.skills);
        if (quotaRes.status === 'fulfilled') setQuota(quotaRes.value);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [client]);

  const attention = connectors.filter((c) => c.state.startsWith('waits') || Boolean(c.error));
  const nestOffline = Boolean(status && !status.nest?.connected);
  const defaultModel = status?.models.find((m) => m.level === 'default')?.model ?? '';
  const onlineNodes = status?.nodes.filter((n) => n.connected).length ?? 0;
  const primaryQuota = quota?.supported ? selectPrimaryQuotaGroup(quota.groups, defaultModel) : null;

  return (
    <div>
      <div class="home-header">
        <div class="hero-id">
          <span class="hero-mark" aria-hidden="true">
            <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
              <rect x="2" y="2" width="5" height="5" rx="1.5" fill="currentColor" />
              <rect x="9" y="2" width="5" height="5" rx="1.5" fill="currentColor" opacity="0.45" />
              <rect x="2" y="9" width="5" height="5" rx="1.5" fill="currentColor" opacity="0.45" />
              <rect x="9" y="9" width="5" height="5" rx="1.5" fill="currentColor" />
            </svg>
          </span>
          <span class="hero-title">Duq</span>
          <span class="status-inline">
            <span class="status-dot" aria-hidden="true" />
            Online
          </span>
        </div>
        {status?.version && <span class="meta-value mono">v{status.version}</span>}
      </div>

      {(attention.length > 0 || nestOffline) && (
        <>
          <div class="section-title">Needs attention</div>
          <div class="section attention-card">
            {nestOffline && (
              <button
                type="button"
                class="row row-button"
                onClick={() => onOpenRoute({ kind: 'engine' })}
              >
                <div class="row-main">
                  <div class="title">Nest</div>
                  <div class="subtitle">Server host daemon offline</div>
                </div>
                <div class="row-end">
                  <span class="status-pill status-wait">
                    <span class="status-dot" aria-hidden="true" />
                    offline
                  </span>
                  <span class="chevron" aria-hidden="true">›</span>
                </div>
              </button>
            )}
            {attention.map((c) => (
              <button
                type="button"
                key={c.name}
                class="row row-button"
                onClick={() => onOpenRoute({ kind: 'connector', name: c.name, title: c.title || c.name })}
              >
                <div class="row-main">
                  <div class="title">{c.title || c.name}</div>
                  <div class="subtitle">{c.error || c.state}</div>
                </div>
                <div class="row-end">
                  <span class={statusTone(c.state, c.error)}>
                    <span class="status-dot" aria-hidden="true" />
                    {c.error ? 'error' : 'action'}
                  </span>
                  <span class="chevron" aria-hidden="true">›</span>
                </div>
              </button>
            ))}
          </div>
        </>
      )}

      <button type="button" class="hero-engine" onClick={() => onOpenRoute({ kind: 'engine' })}>
        <div class="row-main" style={{ flex: 1 }}>
          <span class="bento-label">Engine</span>
          <div class="brain-values">
            <span class="badge mono">{status?.engine || '—'}</span>
            {defaultModel && <span class="meta-value mono clamp-1">{defaultModel}</span>}
          </div>
          {primaryQuota && primaryQuota.buckets.length > 0 && (
            <div class="hero-quota-strip">
              {primaryQuota.buckets.map((b) => {
                const pct = clampQuotaPercent(b.remainingFraction);
                const tone = quotaTone(pct);
                return (
                  <div class="hero-quota-chip" key={b.id || b.window || b.name}>
                    <div class="hero-quota-top mono">
                      <span class="hero-quota-win">{shortQuotaWindow(b.window, b.name)}</span>
                      <span class={`quota-pct ${tone}`}>{pct}%</span>
                    </div>
                    <div class="quota-track mini">
                      <div class={`quota-fill ${tone}`} style={{ width: `${pct}%` }} />
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
        <span class="chevron" aria-hidden="true">›</span>
      </button>

      <div class="bento-grid-3">
        <button type="button" class="bento-card bento-btn" onClick={() => onOpenRoute({ kind: 'nodes' })}>
          <span class="bento-label">Nodes</span>
          <span class="bento-metric mono">
            {status ? (status.nodes.length === 0 ? '0' : `${onlineNodes}/${status.nodes.length}`) : '…'}
          </span>
          <span class="bento-sub">{status ? (status.nodes.length === 0 ? 'none' : 'online') : '…'}</span>
        </button>
        <button type="button" class="bento-card bento-btn" onClick={() => onOpenRoute({ kind: 'channels' })}>
          <span class="bento-label">Channels</span>
          <span class="bento-metric mono">{status ? String(status.channels.length) : '…'}</span>
          <span class="bento-sub">{status ? (status.channels.length > 0 ? 'active' : 'none') : '…'}</span>
        </button>
        <button
          type="button"
          class={status && status.voiceEnabled && !status.voiceHealthy ? 'bento-card bento-btn bento-err' : 'bento-card bento-btn'}
          onClick={() => onOpenRoute({ kind: 'voice' })}
        >
          <span class="bento-label">Voice</span>
          <span class="bento-value">
            <span class={voiceBadge(status).cls}>
              <span class="status-dot" aria-hidden="true" />
              {voiceBadge(status).label}
            </span>
          </span>
          <span class="bento-sub">{status ? (!status.voiceEnabled ? 'off' : status.voiceHealthy ? 'ready' : 'error') : '…'}</span>
        </button>
      </div>

      <div class="section" style={{ marginTop: '12px' }}>
        <button type="button" class="row row-button" onClick={() => onOpenRoute({ kind: 'telemetry' })}>
          <div class="row-main">
            <div class="title">Telemetry</div>
            <div class="subtitle mono">
              {telemetry
                ? `${telemetry.turns?.total ?? 0n} turns · ${formatCompactCount((telemetry.tokens?.inputTokens ?? 0n) + (telemetry.tokens?.outputTokens ?? 0n))} tok (24h)`
                : 'View metrics & traces'}
            </div>
          </div>
          <div class="row-end">
            {telemetry && (
              <span class={(telemetry.turns?.failed ?? 0n) > 0n ? 'status-pill status-err' : 'status-pill'}>
                <span class="status-dot" aria-hidden="true" />
                {(telemetry.turns?.failed ?? 0n) > 0n ? `${telemetry.turns?.failed} failed` : 'ok'}
              </span>
            )}
            <span class="chevron" aria-hidden="true">›</span>
          </div>
        </button>
        <button type="button" class="row row-button" onClick={() => onOpenRoute({ kind: 'skills' })}>
          <div class="row-main">
            <div class="title">Skills</div>
            <div class="subtitle mono">
              {skillsList ? `${skillsList.length} saved · SKILL.md` : 'Procedural playbooks'}
            </div>
          </div>
          <div class="row-end">
            <span class="chevron" aria-hidden="true">›</span>
          </div>
        </button>
      </div>

      <div class="section-head">
        <div class="section-title">Recent</div>
        <button type="button" class="link-btn" onClick={() => onSwitchTab('activity')}>
          See all ›
        </button>
      </div>
      <div class="section">
        {loading ? (
          <div class="skeleton-row">
            <div class="skeleton-line" />
            <div class="skeleton-line short" />
          </div>
        ) : recent.length === 0 ? (
          <div class="empty">No recent activity.</div>
        ) : (
          recent.map((item) => (
            <button type="button" key={String(item.turn)} class="row row-button" onClick={() => onSwitchTab('activity')}>
              <div class="row-lead">
                <span class={dotTone(item.outcome || 'delivered', item.error)} aria-hidden="true" />
                <div class="row-main">
                  <div class="title clamp-1">{formatActivityInput(item.kind, item.input) || item.kind || 'Turn'}</div>
                  {item.answer && <div class="subtitle clamp-1">{item.answer}</div>}
                </div>
              </div>
              <span class="activity-time mono">{shortTime(item.at)}</span>
            </button>
          ))
        )}
      </div>
    </div>
  );
}

function ConnectorsScreen({ client, onOpenRoute }: { client: Client; onOpenRoute: (route: Route) => void }) {
  const [connectors, setConnectors] = useState<Connector[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let active = true;
    client
      .listConnectors({})
      .then((res) => {
        if (active) setConnectors(res.connectors);
      })
      .catch(showError)
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [client]);

  return (
    <div>
      <div class="page-head">
        <h1 class="page-title">Connectors</h1>
        <button type="button" class="btn-accent" onClick={() => onOpenRoute({ kind: 'add' })}>
          + Add
        </button>
      </div>

      <div class="section">
        {loading ? (
          <>
            <div class="skeleton-row">
              <div class="skeleton-line" />
              <div class="skeleton-line short" />
            </div>
            <div class="skeleton-row">
              <div class="skeleton-line" />
              <div class="skeleton-line short" />
            </div>
          </>
        ) : connectors.length === 0 ? (
          <div class="empty">No connectors connected.</div>
        ) : (
          connectors.map((c) => {
            const state = c.state || 'connected';
            return (
              <button
                type="button"
                key={c.name}
                class="row row-button"
                onClick={() => onOpenRoute({ kind: 'connector', name: c.name, title: c.title || c.name })}
              >
                <div class="row-main">
                  <div class="title">{c.title || c.name}</div>
                  <div class="subtitle mono">{toolSummary(c)}</div>
                </div>
                <div class="row-end">
                  <span class={statusTone(state, c.error)}>
                    <span class="status-dot" aria-hidden="true" />
                    {state}
                  </span>
                  <span class="chevron" aria-hidden="true">›</span>
                </div>
              </button>
            );
          })
        )}
      </div>
    </div>
  );
}

function ActivityScreen({ client }: { client: Client }) {
  const [items, setItems] = useState<ActivityItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});

  const load = () => {
    setLoading(true);
    client
      .listActivity({ limit: 20 })
      .then((res) => setItems(res.items))
      .catch(showError)
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    load();
  }, [client]);

  const toggle = (turn: bigint) => {
    const k = String(turn);
    setExpanded((prev) => ({ ...prev, [k]: !prev[k] }));
  };

  return (
    <div>
      <div class="page-head">
        <h1 class="page-title">Activity</h1>
        <button type="button" class="btn-ghost" onClick={load}>
          Refresh
        </button>
      </div>

      <div class="section">
        {loading ? (
          <>
            <div class="skeleton-row">
              <div class="skeleton-line" />
              <div class="skeleton-line short" />
            </div>
            <div class="skeleton-row">
              <div class="skeleton-line" />
              <div class="skeleton-line short" />
            </div>
          </>
        ) : items.length === 0 ? (
          <div class="empty">No recent activity.</div>
        ) : (
          items.map((item) => {
            const key = String(item.turn);
            const isOpen = !!expanded[key];
            return (
              <button type="button" key={key} class="activity-card" onClick={() => toggle(item.turn)}>
                <div class="activity-meta">
                  <div class="activity-tags">
                    <span class={statusTone(item.outcome || 'delivered', item.error)}>
                      <span class="status-dot" aria-hidden="true" />
                      {item.outcome || 'done'}
                    </span>
                    <span class="badge mono">{item.kind || 'turn'}</span>
                  </div>
                  <span class="activity-time mono">{shortTime(item.at)}</span>
                </div>
                {item.input && <div class={isOpen ? 'title' : 'title clamp-2'}>{formatActivityInput(item.kind, item.input)}</div>}
                {item.answer && <div class={isOpen ? 'subtitle' : 'subtitle clamp-2'}>{item.answer}</div>}
                {item.error && <div class="subtitle danger">{item.error}</div>}
              </button>
            );
          })
        )}
      </div>
    </div>
  );
}

function formatActivityInput(kind: string, input: string): string {
  const trimmed = input.trim();
  if (kind !== 'signal' || !trimmed.startsWith('{')) {
    return input;
  }
  try {
    const parsed = JSON.parse(trimmed) as { items?: Array<{ project?: string; author?: string; body?: string }> };
    if (!Array.isArray(parsed.items)) {
      return input;
    }
    if (parsed.items.length === 0) {
      return 'No new updates';
    }
    const first = parsed.items[0];
    const head = [first?.project, first?.author].filter(Boolean).join(' · ');
    if (first?.body) {
      return head ? `${head}: ${first.body}` : first.body;
    }
    return `${parsed.items.length} feed updates`;
  } catch {
    return input;
  }
}

function EngineScreen({ client }: { client: Client }) {
  const [status, setStatus] = useState<GetStatusResponse | null>(null);
  const [quota, setQuota] = useState<GetEngineQuotaResponse | null>(null);
  const [refreshingQuota, setRefreshingQuota] = useState(false);
  const [current, setCurrent] = useState('');
  const [names, setNames] = useState<string[]>([]);
  const [restarting, setRestarting] = useState(false);

  useEffect(() => {
    let active = true;
    client
      .getEngine({})
      .then((res) => {
        if (!active) return;
        setCurrent(res.current);
        setNames(res.names);
      })
      .catch(showError);
    client
      .getStatus({})
      .then((res) => {
        if (!active) return;
        setStatus(res);
        if (res.engine) setCurrent(res.engine);
        if (res.engines.length > 0) setNames(res.engines);
      })
      .catch(() => {});
    client
      .getEngineQuota({ refresh: false })
      .then((res) => {
        if (active) setQuota(res);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [client]);

  const refreshQuota = () => {
    setRefreshingQuota(true);
    client
      .getEngineQuota({ refresh: true })
      .then((res) => setQuota(res))
      .catch(showError)
      .finally(() => setRefreshingQuota(false));
  };

  const choose = (name: string) => {
    if (name === current) return;
    const run = () => {
      client
        .switchEngine({ name })
        .then(() => setRestarting(true))
        .catch(showError);
    };
    const tg = webApp();
    if (!tg) {
      run();
      return;
    }
    tg.showConfirm(`Switch engine to ${name}?`, (ok) => {
      if (ok) run();
    });
  };

  return (
    <div>
      <div class="page-head">
        <h1 class="page-title">Engine</h1>
      </div>

      <div class="section-title">Engines</div>
      <div class="section">
        {names.map((n) => (
          <button type="button" key={n} class="row row-button" onClick={() => choose(n)}>
            <span class="title mono">{n}</span>
            {n === current && <span class="badge">Current</span>}
          </button>
        ))}
      </div>

      {quota?.supported && quota.groups.length > 0 && (
        <div>
          <div class="section-head">
            <div class="section-title">Subscription quota</div>
            <button type="button" class="pill-btn" disabled={refreshingQuota} onClick={refreshQuota}>
              {refreshingQuota ? 'Refreshing…' : 'Refresh'}
            </button>
          </div>
          {quota.groups.map((g) => (
            <div class="section" key={g.name}>
              <div class="quota-group-head">
                <span class="title">{g.name}</span>
                {g.description && <span class="subtitle">{g.description}</span>}
              </div>
              {g.buckets.map((b) => {
                const pct = clampQuotaPercent(b.remainingFraction);
                const tone = quotaTone(pct);
                const resetLabel = formatQuotaReset(b.resetTime);
                return (
                  <div class="quota-row" key={b.id || b.window || b.name}>
                    <div class="quota-row-top">
                      <div class="quota-row-title">
                        {b.window && <span class="badge mono">{b.window}</span>}
                        <span class="title">{b.name}</span>
                      </div>
                      <span class={`quota-pct mono ${tone}`}>{pct}% left</span>
                    </div>
                    <div
                      class="quota-track"
                      role="progressbar"
                      aria-label={`${g.name} ${b.name}`}
                      aria-valuenow={pct}
                      aria-valuemin={0}
                      aria-valuemax={100}
                    >
                      <div class={`quota-fill ${tone}`} style={{ width: `${pct}%` }} />
                    </div>
                    {resetLabel && <div class="subtitle mono">{resetLabel}</div>}
                  </div>
                );
              })}
            </div>
          ))}
        </div>
      )}

      {status && (
        <>
          <div class="section-title">Nest</div>
          <div class="section">
            <div class="row">
              <div class="row-main">
                <span class="title">Server daemon</span>
                {status.nest?.version && (
                  <span class="subtitle mono">{formatNodeVersion(status.nest.version)}</span>
                )}
              </div>
              <span class={status.nest?.connected ? 'status-pill' : 'status-pill status-wait'}>
                <span class="status-dot" aria-hidden="true" />
                {status.nest?.connected ? 'online' : 'offline'}
              </span>
            </div>
          </div>
        </>
      )}

      {status && status.models.length > 0 && (
        <>
          <div class="section-title">Models</div>
          <div class="section">
            {status.models.map((m) => (
              <div class="row" key={m.level}>
                <span class="subtitle mono">{m.level}</span>
                <span class="meta-value mono">{m.model}</span>
              </div>
            ))}
          </div>
        </>
      )}

      {restarting && (
        <div class="section">
          <div class="notice">Duq restarts on the new engine.</div>
        </div>
      )}
    </div>
  );
}

export function useStatus(client: Client) {
  const [status, setStatus] = useState<GetStatusResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    client
      .getStatus({})
      .then((res) => {
        if (mountedRef.current) setStatus(res);
      })
      .catch(showError)
      .finally(() => {
        if (mountedRef.current) setLoading(false);
      });
    return () => {
      mountedRef.current = false;
    };
  }, [client]);

  const refresh = () =>
    client
      .getStatus({})
      .then((res) => {
        if (mountedRef.current) setStatus(res);
        return res;
      })
      .catch(() => null);

  return { status, loading, refresh };
}

function ChannelsScreen({ client }: { client: Client }) {
  const { status, loading } = useStatus(client);
  const channels = status?.channels ?? [];

  return (
    <div>
      <div class="page-head">
        <h1 class="page-title">Channels</h1>
      </div>

      <div class="section">
        {loading ? (
          <div class="skeleton-row">
            <div class="skeleton-line" />
            <div class="skeleton-line short" />
          </div>
        ) : channels.length === 0 ? (
          <div class="empty">No channels configured.</div>
        ) : (
          channels.map((ch) => (
            <div class="row" key={ch}>
              <span class="title">{ch}</span>
              <span class="status-pill">
                <span class="status-dot" aria-hidden="true" />
                active
              </span>
            </div>
          ))
        )}
      </div>
    </div>
  );
}

function VoiceScreen({ client }: { client: Client }) {
  const { status } = useStatus(client);
  const voice = voiceBadge(status);

  return (
    <div>
      <div class="page-head">
        <h1 class="page-title">Voice</h1>
      </div>

      <div class="section">
        <div class="row">
          <span class="title">Voice engine</span>
          <span class={voice.cls}>
            <span class="status-dot" aria-hidden="true" />
            {voice.label}
          </span>
        </div>
      </div>
    </div>
  );
}

function ConnectorScreen({
  client,
  name,
  onTitle,
  onRenamed,
  onRemoved,
}: {
  client: Client;
  name: string;
  onTitle: (title: string) => void;
  onRenamed: (name: string) => void;
  onRemoved: () => void;
}) {
  const [connector, setConnector] = useState<Connector | null>(null);
  const [keyInput, setKeyInput] = useState('');
  const [saving, setSaving] = useState(false);
  const [signInOpened, setSignInOpened] = useState(false);

  const load = () => {
    client
      .listConnectors({})
      .then((res) => {
        // A server connected by its address takes the name it gives itself: it is found by that address then.
        const place = connector?.place;
        const found =
          res.connectors.find((c) => c.name === name) ?? res.connectors.find((c) => place && c.place === place) ?? null;
        setConnector(found);
        if (found && found.name !== name) onRenamed(found.name);
        if (found?.title) onTitle(found.title);
      })
      .catch(showError);
  };

  const openSignIn = (url: string) => {
    setSignInOpened(true);
    webApp()?.openLink(url);
  };

  useEffect(() => {
    load();
  }, [client, name]);

  useEffect(() => {
    const tg = webApp();
    if (!tg || !connector) return;

    if (connector.state === 'waits for a key') {
      const onSave = () => {
        const val = keyInput;
        setKeyInput('');
        setSaving(true);
        client
          .giveKey({ connector: connector.name, key: val })
          .then(() => load())
          .catch(showError)
          .finally(() => setSaving(false));
      };
      tg.MainButton.setText('Save');
      tg.MainButton.setParams?.({ color: '#FACC15', text_color: '#09090B' });
      tg.MainButton.show();
      tg.MainButton.onClick(onSave);
      return () => {
        tg.MainButton.offClick(onSave);
        tg.MainButton.hide();
      };
    }

    if (connector.state === 'waits for a sign-in' || (connector.state === 'connected' && Boolean(connector.asks))) {
      const onSignIn = () => {
        if (connector.asks) {
          openSignIn(connector.asks);
        } else {
          setSignInOpened(true);
          connectConnector(client, connector.name)
            .then((res) => {
              if (res.outcome?.asks) openSignIn(res.outcome.asks);
            })
            .catch(showError);
        }
      };
      tg.MainButton.setText('Sign in');
      tg.MainButton.setParams?.({ color: '#FACC15', text_color: '#09090B' });
      tg.MainButton.show();
      tg.MainButton.onClick(onSignIn);
      return () => {
        tg.MainButton.offClick(onSignIn);
        tg.MainButton.hide();
      };
    }

    tg.MainButton.hide();
  }, [connector, keyInput, client]);

  // The first start of a package installs it, which takes a while: the button shows that it goes on,
  // and cannot be pressed meanwhile.
  useEffect(() => {
    const button = webApp()?.MainButton;
    if (!button || !saving) return;
    button.showProgress?.(false);
    return () => button.hideProgress?.();
  }, [saving]);

  useEffect(() => {
    const tg = webApp();
    if (!tg || !signInOpened) return;
    const onActivated = () => load();
    tg.onEvent('activated', onActivated);
    return () => tg.offEvent('activated', onActivated);
  }, [signInOpened, client, name]);

  if (!connector) {
    return (
      <div class="section">
        <div class="skeleton-row">
          <div class="skeleton-line" />
          <div class="skeleton-line short" />
        </div>
      </div>
    );
  }

  const setToolsState = (toolNames: string[], state: string) => {
    const target = new Set(toolNames);
    client
      .setTools({ connector: connector.name, tools: toolNames, state })
      .then(() => {
        setConnector((prev) =>
          prev
            ? {
                ...prev,
                tools: prev.tools.map((t) => (target.has(t.name) ? { ...t, state } : t)),
              }
            : prev,
        );
      })
      .catch(showError);
  };

  const onRefresh = () => {
    client
      .refreshConnector({ connector: connector.name })
      .then(() => load())
      .catch(showError);
  };

  const onAddAccount = () => {
    connectConnector(client, connector.name, true)
      .then((res) => {
        if (res.outcome?.asks) openSignIn(res.outcome.asks);
        load();
      })
      .catch(showError);
  };

  const onDisconnectAccount = (acct: string) => {
    const run = () => {
      removeConnector(client, connector.name, acct)
        .then(() => load())
        .catch(showError);
    };
    const tg = webApp();
    if (!tg) {
      run();
      return;
    }
    tg.showConfirm(`Disconnect ${acct}?`, (ok) => {
      if (ok) run();
    });
  };

  const onRemove = () => {
    const run = () => {
      removeConnector(client, connector.name)
        .then(() => onRemoved())
        .catch(showError);
    };
    const tg = webApp();
    if (!tg) {
      run();
      return;
    }
    tg.showConfirm(`Remove ${connector.title || connector.name}?`, (ok) => {
      if (ok) run();
    });
  };

  const state = connector.state || 'connected';

  return (
    <div>
      <div class="section">
        <div class="row">
          <div class="row-main">
            <div class="title">{connector.title || connector.name}</div>
            {connector.description && <div class="subtitle">{connector.description}</div>}
            <div class="subtitle mono">{connector.place}</div>
          </div>
          <span class={saving ? 'status-pill status-wait status-busy' : statusTone(state, connector.error)}>
            <span class="status-dot" aria-hidden="true" />
            {saving ? 'connecting' : state}
          </span>
        </div>
        {!saving && connector.error && <div class="notice danger">{connector.error}</div>}
      </div>

      {connector.state === 'waits for a key' && (
        <div class="section">
          <div class="notice">
            <div class="subtitle">{connector.asks || 'Key'}</div>
            <input
              type="password"
              class="input"
              aria-label="Key"
              placeholder={saving ? 'Connecting…' : 'Enter key'}
              disabled={saving}
              value={keyInput}
              onInput={(e) => setKeyInput((e.target as HTMLInputElement).value)}
            />
            {saving && <div class="progress" role="progressbar" aria-label="Connecting" />}
          </div>
        </div>
      )}

      {connector.state === 'connected' && connector.asks && (
        <div class="section attention-card">
          <div class="row">
            <div class="row-main">
              <div class="title">Sign-in ready</div>
              <div class="subtitle">Continue in browser to connect the account</div>
            </div>
            <button type="button" class="btn-accent" onClick={() => openSignIn(connector.asks)}>
              Sign in
            </button>
          </div>
        </div>
      )}

      {connector.supportsAccounts && (
        <div>
          <div class="section-head">
            <div class="section-title">Accounts</div>
            <button type="button" class="btn-connect" onClick={onAddAccount}>
              + Add account
            </button>
          </div>
          <div class="section">
            {connector.accounts.length === 0 ? (
              <div class="empty">No accounts connected.</div>
            ) : (
              connector.accounts.map((acct) => (
                <div class="row" key={acct}>
                  <div class="row-main">
                    <span class="title mono">{acct}</span>
                  </div>
                  <div class="row-end">
                    {acct === connector.defaultAccount && <span class="badge mono">default</span>}
                    <button
                      type="button"
                      class="pill-btn danger"
                      aria-label={`Disconnect ${acct}`}
                      onClick={() => onDisconnectAccount(acct)}
                    >
                      Disconnect
                    </button>
                  </div>
                </div>
              ))
            )}
          </div>
        </div>
      )}

      {connector.tools.length > 0 && (
        <div>
          <div class="section-head">
            <div class="section-title">Tools</div>
            {connector.tools.length > 1 && (
              <div class="bulk-actions">
                {(['asks', 'free', 'off'] as const).map((st) => (
                  <button
                    type="button"
                    key={st}
                    class="pill-btn"
                    onClick={() => setToolsState(connector.tools.map((t) => t.name), st)}
                  >
                    All {st}
                  </button>
                ))}
              </div>
            )}
          </div>
          <div class="section">
            {connector.tools.map((t) => (
              <div class="row" key={t.name}>
                <span class="title mono">{t.name}</span>
                <div class="segmented" role="group" aria-label={t.name}>
                  {(['asks', 'free', 'off'] as const).map((st) => (
                    <button
                      type="button"
                      key={st}
                      class={t.state === st ? 'active' : ''}
                      onClick={() => setToolsState([t.name], st)}
                    >
                      {st}
                    </button>
                  ))}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      <div class="section">
        <button type="button" class="row row-button" onClick={onRefresh}>
          <span class="title">Refresh</span>
          <span class="chevron" aria-hidden="true">›</span>
        </button>
        <button type="button" class="row row-button" onClick={onRemove}>
          <span class="title danger">Remove</span>
        </button>
      </div>
    </div>
  );
}

function AddConnectorScreen({ client, onConnected }: { client: Client; onConnected: (name: string) => void }) {
  const [query, setQuery] = useState('');
  const [offers, setOffers] = useState<Offer[]>([]);
  const [warning, setWarning] = useState('');
  const [loading, setLoading] = useState(true);
  const trimmed = query.trim();
  const isURL = trimmed.startsWith('https://');
  // What is searched for goes to the registry: an address is connected, not searched for, and its token stays here.
  const searched = isURL ? '' : query;

  useEffect(() => {
    let active = true;
    setLoading(true);
    void client
      .searchConnectors({ query: searched })
      .then((res) => {
        if (!active) return;
        setOffers(res.offers);
        setWarning(res.warning);
      })
      .catch(showError)
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [client, searched]);

  const address = trimmed.split('#')[0];
  const needle = trimmed.toLowerCase();
  const verified = useMemo(
    () =>
      offers.filter(
        (o) =>
          o.checked &&
          (!needle ||
            o.name.toLowerCase().includes(needle) ||
            o.title.toLowerCase().includes(needle) ||
            o.description.toLowerCase().includes(needle)),
      ),
    [offers, needle],
  );
  const registry = useMemo(() => offers.filter((o) => !o.checked), [offers]);

  const connect = (server: string) => {
    void connectConnector(client, server)
      .then((res) => onConnected(res.outcome?.connector?.name || server))
      .catch(showError);
  };

  const confirmConnect = (label: string, target: string) => {
    const tg = webApp();
    if (!tg) {
      connect(target);
      return;
    }
    tg.showConfirm(`Connect ${label}?`, (ok) => {
      if (ok) connect(target);
    });
  };

  const renderSection = (title: string, list: Offer[], isVerified: boolean) => (
    <>
      <div class="section-title">{title}</div>
      <div class="section">
        {list.map((o) => (
          <div key={o.name} class="row">
            <div class="row-main">
              <div class="title">{o.title || o.name}</div>
              {o.description && <div class="subtitle">{o.description}</div>}
              {!o.checked && <div class="subtitle">Not checked by Duq</div>}
            </div>
            <div class="row-end">
              {isVerified && <span class="badge">Verified</span>}
              {o.needsKey && <span class="badge">Key</span>}
              <button
                type="button"
                class="btn-connect"
                onClick={() => confirmConnect(o.title || o.name, o.name)}
              >
                Connect
              </button>
            </div>
          </div>
        ))}
      </div>
    </>
  );

  return (
    <div>
      <div class="page-head">
        <h1 class="page-title">Add connector</h1>
      </div>
      <div class="section">
        <div class="notice">
          <input
            type="search"
            class="input"
            aria-label="Search"
            placeholder="Search, or paste an address or a connection link"
            value={query}
            onInput={(e) => setQuery((e.target as HTMLInputElement).value)}
          />
        </div>
        {warning && <div class="notice danger">{warning}</div>}
      </div>

      {isURL && (
        <>
          <div class="section-title">Custom URL</div>
          <div class="section">
            <div class="row">
              <div class="row-main">
                <div class="title mono">{address}</div>
                <div class="subtitle">Connect directly via MCP</div>
              </div>
              <button type="button" class="btn-connect" onClick={() => confirmConnect(address, trimmed)}>
                Connect
              </button>
            </div>
          </div>
        </>
      )}

      {loading && offers.length === 0 ? (
        <div class="section">
          <div class="skeleton-row">
            <div class="skeleton-line" />
            <div class="skeleton-line short" />
          </div>
        </div>
      ) : offers.length === 0 ? (
        <div class="section">
          <div class="empty">Nothing found.</div>
        </div>
      ) : (
        <>
          {verified.length > 0 && renderSection('Verified', verified, true)}
          {registry.length > 0 && renderSection('MCP Registry', registry, false)}
        </>
      )}
    </div>
  );
}
