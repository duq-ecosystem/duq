import { useEffect, useState } from 'preact/hooks';
import type { GetStatusResponse, NodeStatus, NodeTransfer } from './gen/duq/client/v1/client_pb';
import { webApp } from './telegram';
import { formatNodeVersion, showError, useStatus, type Client, type Route } from './App';

function endpointLabel(name: string, nodes: NodeStatus[]): string {
  return nodes.find((n) => n.name === name)?.title || name;
}

function formatTransferBytes(raw: bigint): string {
  const n = Number(raw);
  if (n >= 1073741824) return `${(n / 1073741824).toFixed(1)} GiB`;
  if (n >= 1048576) return `${(n / 1048576).toFixed(1)} MiB`;
  if (n >= 1024) return `${(n / 1024).toFixed(1)} KiB`;
  return `${n} B`;
}

function formatTransferEta(sec: bigint): string {
  const s = Number(sec);
  if (s >= 3600) return `${Math.floor(s / 3600)}h ${Math.floor((s % 3600) / 60)}m`;
  if (s >= 60) return `${Math.floor(s / 60)}m ${s % 60}s`;
  return `${s}s`;
}

function transferPillClass(state: string): string {
  if (state === 'completed') return 'status-pill';
  if (state === 'failed' || state === 'canceled') return 'status-pill status-err';
  return 'status-pill status-wait';
}

function formatTransferMeta(tr: NodeTransfer, pct: number): string {
  const running = tr.state === 'running';
  return [
    tr.totalBytes > 0n
      ? `${formatTransferBytes(tr.bytesTransferred)} / ${formatTransferBytes(tr.totalBytes)} (${pct}%)`
      : formatTransferBytes(tr.bytesTransferred),
    tr.isDir && tr.filesTotal > 0 ? `${tr.filesDone}/${tr.filesTotal} files` : '',
    running && tr.currentFile ? tr.currentFile : '',
    running && tr.rateBytesPerSec > 0n ? `${formatTransferBytes(tr.rateBytesPerSec)}/s` : '',
    running && tr.etaSeconds > 0n ? `ETA ${formatTransferEta(tr.etaSeconds)}` : '',
    tr.via,
    tr.state === 'waiting' && tr.waitingFor ? `waiting for ${tr.waitingFor}` : '',
  ]
    .filter(Boolean)
    .join(' · ');
}

export function NodesScreen({ client, onOpenRoute }: { client: Client; onOpenRoute: (route: Route) => void }) {
  const { status, loading } = useStatus(client);
  const nodes = status?.nodes ?? [];
  const [transfers, setTransfers] = useState<NodeTransfer[]>([]);

  const loadTransfers = () =>
    client.listNodeTransfers({}).then((res) => setTransfers(res.transfers)).catch(() => undefined);

  useEffect(() => void loadTransfers(), [client]);

  const hasActiveTransfer = transfers.some((t) => t.state === 'running' || t.state === 'waiting');
  useEffect(() => {
    if (!hasActiveTransfer) return;
    const id = window.setInterval(() => void loadTransfers(), 2000);
    return () => window.clearInterval(id);
  }, [hasActiveTransfer, client]);

  const cancelTransfer = (tr: NodeTransfer) => {
    const run = () => void client.cancelNodeTransfer({ id: tr.id }).then(loadTransfers).catch(showError);
    const tg = webApp();
    if (!tg) return run();
    tg.showConfirm(`Cancel transfer ${tr.sourceNode} → ${tr.destNode}?`, (ok) => {
      if (ok) run();
    });
  };

  return (
    <div>
      <div class="page-head">
        <h1 class="page-title">Nodes</h1>
        <button type="button" class="btn-accent" onClick={() => onOpenRoute({ kind: 'add-node' })}>
          + Add
        </button>
      </div>

      <div class="section">
        {loading ? (
          <div class="skeleton-row">
            <div class="skeleton-line" />
            <div class="skeleton-line short" />
          </div>
        ) : nodes.length === 0 ? (
          <div class="empty">No nodes paired.</div>
        ) : (
          nodes.map((n) => {
            const label = n.title || n.name;
            const meta = [
              n.title && n.title !== n.name ? n.name : '',
              n.voice ? 'voice' : '',
              formatNodeVersion(n.version),
              n.upgradable ? 'update available' : '',
            ]
              .filter(Boolean)
              .join(' · ');
            return (
              <button
                type="button"
                class="row row-button"
                key={n.name}
                onClick={() => onOpenRoute({ kind: 'node', name: n.name, title: label })}
              >
                <div class="row-main">
                  <span class={n.title ? 'title' : 'title mono'}>{label}</span>
                  {n.description && <span class="subtitle clamp-1">{n.description}</span>}
                  {meta && <span class="subtitle mono">{meta}</span>}
                </div>
                <div class="row-end">
                  <span class={n.connected ? 'status-pill' : 'status-pill status-wait'}>
                    <span class="status-dot" aria-hidden="true" />
                    {n.connected ? 'online' : 'offline'}
                  </span>
                  <span class="chevron" aria-hidden="true">›</span>
                </div>
              </button>
            );
          })
        )}
      </div>

      {transfers.length > 0 && (
        <>
          <div class="section-title">Transfers</div>
          <div class="section">
            {transfers.map((tr) => {
              const active = tr.state === 'running' || tr.state === 'waiting';
              const pct = tr.totalBytes > 0n ? Math.min(100, Math.round((Number(tr.bytesTransferred) / Number(tr.totalBytes)) * 100)) : 0;
              return (
                <div class="upgrade-box" key={tr.id}>
                  <div class="upgrade-head">
                    <div class="row-main">
                      <span class="title">{endpointLabel(tr.sourceNode, nodes)} → {endpointLabel(tr.destNode, nodes)}</span>
                      <span class="subtitle mono">{tr.sourcePath} → {tr.destPath}</span>
                    </div>
                    <div class="row-end">
                      <span class={transferPillClass(tr.state)}>
                        <span class="status-dot" aria-hidden="true" />
                        {tr.state}
                      </span>
                      {active && (
                        <button type="button" class="pill-btn" aria-label={`Cancel transfer ${tr.id}`} onClick={() => cancelTransfer(tr)}>
                          Cancel
                        </button>
                      )}
                    </div>
                  </div>
                  <div class="progress-track">
                    {tr.state === 'completed' ? (
                      <div class="progress-bar done" />
                    ) : tr.state === 'failed' || tr.state === 'canceled' ? (
                      <div class="progress-bar err" />
                    ) : tr.totalBytes > 0n ? (
                      <div class="progress-bar" style={{ width: `${pct}%` }} />
                    ) : (
                      <div class="progress-bar indeterminate" />
                    )}
                  </div>
                  <span class="subtitle mono">{formatTransferMeta(tr, pct)}</span>
                  {tr.state === 'failed' && tr.error && <span class="subtitle danger">{tr.error}</span>}
                </div>
              );
            })}
          </div>
        </>
      )}
    </div>
  );
}

export function AddNodeScreen({ client }: { client: Client }) {
  const [title, setTitle] = useState('');
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [command, setCommand] = useState('');
  const [windowsCommand, setWindowsCommand] = useState('');
  const [androidUrl, setAndroidUrl] = useState('');
  const [nodeName, setNodeName] = useState('');
  const [busy, setBusy] = useState(false);

  const create = () => {
    setBusy(true);
    client
      .createNodeInvite({ name: name.trim(), title: title.trim(), description: description.trim() })
      .then((res) => {
        setCommand(res.installCommand);
        setWindowsCommand(res.windowsInstallCommand);
        setAndroidUrl(res.androidInstallUrl);
        setNodeName(res.name);
      })
      .catch(showError)
      .finally(() => setBusy(false));
  };

  return (
    <div>
      <div class="page-head">
        <h1 class="page-title">Add node</h1>
      </div>

      <div class="section">
        <div class="row">
          <div class="row-main">
            <div class="subtitle">Display name</div>
            <input
              id="node-title-input"
              aria-label="Display name"
              class="input"
              type="text"
              placeholder="Living room PC"
              value={title}
              onInput={(e) => setTitle((e.target as HTMLInputElement).value)}
            />
            <div class="subtitle">Node ID (optional)</div>
            <input
              id="node-slug-input"
              aria-label="Node ID (optional)"
              class="input mono"
              type="text"
              placeholder="living-pc"
              value={name}
              onInput={(e) => setName((e.target as HTMLInputElement).value)}
            />
            <div class="subtitle">Description for Duq</div>
            <input
              id="node-desc-input"
              aria-label="Description for Duq"
              class="input"
              type="text"
              placeholder="Where this device sits and how Duq should use it"
              value={description}
              onInput={(e) => setDescription((e.target as HTMLInputElement).value)}
            />
          </div>
        </div>
        <div class="row">
          <button type="button" class="btn-accent" disabled={busy} onClick={create}>
            {busy ? 'Creating…' : 'Create invite'}
          </button>
        </div>
      </div>

      {(command || windowsCommand || androidUrl) && (
        <div class="section">
          {command && (
            <div class="row">
              <div class="row-main">
                <div class="title">Run on Linux ({nodeName})</div>
                <div class="subtitle mono">{command}</div>
              </div>
              <button
                type="button"
                class="btn-ghost"
                onClick={() => {
                  void navigator.clipboard?.writeText(command);
                }}
              >
                Copy
              </button>
            </div>
          )}
          {windowsCommand && (
            <div class="row">
              <div class="row-main">
                <div class="title">Run on Windows PowerShell ({nodeName})</div>
                <div class="subtitle mono">{windowsCommand}</div>
              </div>
              <button
                type="button"
                class="btn-ghost"
                aria-label="Copy Windows command"
                onClick={() => {
                  void navigator.clipboard?.writeText(windowsCommand);
                }}
              >
                Copy
              </button>
            </div>
          )}
          {androidUrl && (
            <div class="row">
              <div class="row-main">
                <div class="title">Install on Android ({nodeName})</div>
                <div class="subtitle mono">{androidUrl}</div>
              </div>
              <button
                type="button"
                class="btn-ghost"
                aria-label="Copy Android link"
                onClick={() => {
                  void navigator.clipboard?.writeText(androidUrl);
                }}
              >
                Copy
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

type UpgradeState =
  | null
  | { phase: 'starting' }
  | { phase: 'updating'; target: string; prevVersion: string; sawOffline: boolean; startedAt: number }
  | { phase: 'done'; version: string }
  | { phase: 'timeout'; target: string }
  | { phase: 'error'; message: string };

export function NodeDetailScreen({ client, name, onRemoved }: { client: Client; name: string; onRemoved: () => void }) {
  const { status, refresh } = useStatus(client);
  const node = status?.nodes.find((n) => n.name === name) ?? null;
  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [inviteCmd, setInviteCmd] = useState('');
  const [notice, setNotice] = useState('');
  const [upgradeState, setUpgradeState] = useState<UpgradeState>(null);

  useEffect(() => {
    if (node) {
      setTitle(node.title || node.name);
      setDescription(node.description || '');
    }
  }, [node?.name, node?.title, node?.description]);

  const checkUpdated = (res: GetStatusResponse | null, target: string, prevVersion: string) => {
    const latest = res?.nodes.find((n) => n.name === name);
    if (!latest || !latest.connected) return 'offline' as const;
    const shortTarget = formatNodeVersion(target);
    const shortLatest = formatNodeVersion(latest.version);
    if ((shortTarget && shortLatest === shortTarget) || (prevVersion && latest.version && latest.version !== prevVersion)) {
      return { done: latest.version || target };
    }
    return 'pending' as const;
  };

  useEffect(() => {
    if (upgradeState?.phase !== 'updating') return;
    const { target, prevVersion, startedAt } = upgradeState;
    const id = window.setInterval(() => {
      void refresh().then((res) => {
        if (!res) return;
        const result = checkUpdated(res, target, prevVersion);
        if (result === 'offline') {
          setUpgradeState((prev) => (prev?.phase === 'updating' ? { ...prev, sawOffline: true } : prev));
          return;
        }
        if (typeof result === 'object') {
          setUpgradeState({ phase: 'done', version: result.done });
          return;
        }
        if (Date.now() - startedAt > 90_000) {
          setUpgradeState({ phase: 'timeout', target });
        }
      });
    }, 2000);
    return () => window.clearInterval(id);
  }, [upgradeState?.phase, name]);

  useEffect(() => {
    if (upgradeState?.phase !== 'done') return;
    const id = window.setTimeout(() => setUpgradeState(null), 3000);
    return () => window.clearTimeout(id);
  }, [upgradeState?.phase]);

  const rename = () => {
    client
      .renameNode({ name, title: title.trim(), description: description.trim() })
      .then((res) => {
        setNotice(`Renamed to ${res.node?.title || name}`);
        void refresh();
      })
      .catch(showError);
  };

  const upgrade = () => {
    const run = () => {
      setNotice('');
      setUpgradeState({ phase: 'starting' });
      client
        .upgradeNode({ name })
        .then((res) => {
          const prevVersion = node?.version || '';
          if (prevVersion && res.version && formatNodeVersion(prevVersion) === formatNodeVersion(res.version)) {
            setUpgradeState({ phase: 'done', version: res.version });
            return;
          }
          setUpgradeState({
            phase: 'updating',
            target: res.version,
            prevVersion,
            sawOffline: false,
            startedAt: Date.now(),
          });
        })
        .catch((err) => {
          const msg = err instanceof Error ? err.message : String(err);
          setUpgradeState({ phase: 'error', message: msg });
        });
    };
    const tg = webApp();
    if (!tg) {
      run();
      return;
    }
    tg.showConfirm(`Update node ${node?.title || name}?`, (ok) => {
      if (ok) run();
    });
  };

  const recheckTimeout = () => {
    if (upgradeState?.phase !== 'timeout') return;
    const { target } = upgradeState;
    void refresh().then((res) => {
      const result = checkUpdated(res, target, node?.version || '');
      if (typeof result === 'object') {
        setUpgradeState({ phase: 'done', version: result.done });
      }
    });
  };

  const reinstall = () => {
    client
      .createNodeInvite({ name, title: title.trim() })
      .then((res) => setInviteCmd(res.installCommand))
      .catch(showError);
  };

  const remove = () => {
    const run = () => {
      client
        .removeNode({ name })
        .then(() => onRemoved())
        .catch(showError);
    };
    const tg = webApp();
    if (!tg) {
      run();
      return;
    }
    tg.showConfirm(`Remove node ${node?.title || name}?`, (ok) => {
      if (ok) run();
    });
  };

  const showActions = Boolean(node);
  const showUpgradeSection = showActions && (node.connected || upgradeState !== null);

  return (
    <div>
      <div class="page-head">
        <h1 class="page-title">{node?.title || name}</h1>
        {node && (
          <span class={node.connected ? 'status-pill' : 'status-pill status-wait'}>
            <span class="status-dot" aria-hidden="true" />
            {node.connected ? 'online' : 'offline'}
          </span>
        )}
      </div>

      <div class="section">
        <div class="row">
          <div class="row-main">
            <div class="subtitle">Display name</div>
            <input
              id="rename-node-input"
              aria-label="Display name"
              class="input"
              type="text"
              value={title}
              onInput={(e) => setTitle((e.target as HTMLInputElement).value)}
            />
            <div class="subtitle">Description for Duq</div>
            <input
              id="rename-node-desc-input"
              aria-label="Description for Duq"
              class="input"
              type="text"
              placeholder="Where this device sits and how Duq should use it"
              value={description}
              onInput={(e) => setDescription((e.target as HTMLInputElement).value)}
            />
          </div>
          <button type="button" class="btn-accent" onClick={rename}>
            Save
          </button>
        </div>
        {node?.id && (
          <div class="row">
            <span class="subtitle mono">UUID</span>
            <span class="meta-value mono">{node.id}</span>
          </div>
        )}
        {node?.version && (
          <div class="row">
            <span class="subtitle mono">ID · {node.name}</span>
            <span class="meta-value mono">{formatNodeVersion(node.version)}</span>
          </div>
        )}
      </div>

      {showActions && (
        <div class="section">
          {showUpgradeSection && upgradeState === null && node.upgradable && (
            <button type="button" class="row row-button" onClick={upgrade}>
              <span class="title">Update node</span>
              <span class="row-end">
                <span class="badge">Update available</span>
                <span class="chevron" aria-hidden="true">›</span>
              </span>
            </button>
          )}
          {showUpgradeSection && upgradeState === null && !node.upgradable && (
            <div class="row">
              <span class="subtitle">Software</span>
              <span class="status-pill">
                <span class="status-dot" aria-hidden="true" />
                Up to date
              </span>
            </div>
          )}
          {upgradeState?.phase === 'starting' && (
            <div class="upgrade-box">
              <div class="upgrade-head">
                <span class="title">Starting update…</span>
              </div>
              <div class="progress-track">
                <div class="progress-bar indeterminate" />
              </div>
            </div>
          )}
          {upgradeState?.phase === 'updating' && (
            <div class="upgrade-box">
              <div class="upgrade-head">
                <span class="title">
                  {upgradeState.sawOffline ? 'Restarting node…' : 'Downloading & installing…'}
                </span>
                {upgradeState.target && (
                  <span class="meta-value mono">→ {formatNodeVersion(upgradeState.target)}</span>
                )}
              </div>
              <div class="progress-track">
                <div class="progress-bar indeterminate" />
              </div>
            </div>
          )}
          {upgradeState?.phase === 'done' && (
            <div class="upgrade-box">
              <div class="upgrade-head">
                <span class="status-pill">
                  <span class="status-dot" aria-hidden="true" />
                  Updated{upgradeState.version ? ` to ${formatNodeVersion(upgradeState.version)}` : ''}
                </span>
              </div>
              <div class="progress-track">
                <div class="progress-bar done" />
              </div>
            </div>
          )}
          {upgradeState?.phase === 'timeout' && (
            <div class="upgrade-box">
              <div class="upgrade-head">
                <div class="row-main">
                  <span class="title">Update is still in progress</span>
                  {upgradeState.target && (
                    <span class="subtitle mono">Target {formatNodeVersion(upgradeState.target)}</span>
                  )}
                </div>
                <button type="button" class="pill-btn" onClick={recheckTimeout}>
                  Check again
                </button>
              </div>
              <div class="progress-track">
                <div class="progress-bar err" />
              </div>
            </div>
          )}
          {upgradeState?.phase === 'error' && (
            <div class="upgrade-box">
              <div class="upgrade-head">
                <div class="row-main">
                  <span class="title danger">Update failed</span>
                  <span class="subtitle danger">{upgradeState.message}</span>
                </div>
                <button type="button" class="pill-btn" onClick={upgrade}>
                  Retry
                </button>
              </div>
              <div class="progress-track">
                <div class="progress-bar err" />
              </div>
            </div>
          )}
          <button type="button" class="row row-button" onClick={reinstall}>
            <span class="title">Reinstall command</span>
            <span class="chevron" aria-hidden="true">›</span>
          </button>
          <button type="button" class="row row-button danger" onClick={remove}>
            <span class="title danger">Remove node</span>
          </button>
        </div>
      )}

      {inviteCmd && (
        <div class="section">
          <div class="row">
            <div class="row-main">
              <div class="title">Reinstall command</div>
              <div class="subtitle mono">{inviteCmd}</div>
            </div>
          </div>
        </div>
      )}

      {notice && (
        <div class="section">
          <div class="notice">{notice}</div>
        </div>
      )}
    </div>
  );
}
