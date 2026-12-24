import { useEffect, useMemo, useState } from 'preact/hooks';
import type { Transport } from '@connectrpc/connect';
import { makeClient } from './api';
import type { Connector, Offer } from './gen/duq/client/v1/client_pb';
import { webApp } from './telegram';

type Route =
  | { kind: 'home' }
  | { kind: 'connector'; name: string }
  | { kind: 'add' }
  | { kind: 'engine' };

function parseRoute(hash: string): Route {
  if (hash === '#/add') return { kind: 'add' };
  if (hash === '#/engine') return { kind: 'engine' };
  if (hash.startsWith('#/connectors/')) {
    return { kind: 'connector', name: decodeURIComponent(hash.slice('#/connectors/'.length)) };
  }
  return { kind: 'home' };
}

function showError(err: unknown) {
  const msg = err instanceof Error ? err.message : String(err);
  webApp()?.showAlert(msg);
}

function statusTone(state: string, error?: string): string {
  if (error || state.includes('error') || state.includes('failed')) return 'status-pill status-err';
  if (state.startsWith('waits')) return 'status-pill status-wait';
  return 'status-pill';
}

function toolSummary(c: Connector): string {
  if (c.tools.length === 0) return c.place;
  return c.tools.length === 1 ? '1 tool' : `${c.tools.length} tools`;
}

export function App({ transport }: { transport: Transport }) {
  const client = useMemo(() => makeClient(transport), [transport]);
  const [route, setRoute] = useState<Route>(() => parseRoute(window.location.hash));

  const navigate = (hash: string) => {
    window.location.hash = hash;
    setRoute(parseRoute(hash));
  };

  useEffect(() => {
    const tg = webApp();
    tg?.ready();
    tg?.expand();
    tg?.setHeaderColor?.('#09090B');
    tg?.setBackgroundColor?.('#09090B');
    const onHash = () => setRoute(parseRoute(window.location.hash));
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  }, []);

  useEffect(() => {
    const tg = webApp();
    if (!tg) return;
    const onBack = () => navigate('#/');
    if (route.kind === 'home') {
      tg.BackButton.hide();
      return;
    }
    tg.BackButton.show();
    tg.BackButton.onClick(onBack);
    return () => {
      tg.BackButton.offClick(onBack);
      tg.BackButton.hide();
    };
  }, [route.kind]);

  if (route.kind === 'connector') {
    return <ConnectorScreen client={client} name={route.name} onRemoved={() => navigate('#/')} />;
  }
  if (route.kind === 'add') {
    return <AddConnectorScreen client={client} onConnected={(name) => navigate(`#/connectors/${encodeURIComponent(name)}`)} />;
  }
  if (route.kind === 'engine') {
    return <EngineScreen client={client} />;
  }
  return <HomeScreen client={client} onNavigate={navigate} />;
}

type Client = ReturnType<typeof makeClient>;

function HomeScreen({ client, onNavigate }: { client: Client; onNavigate: (hash: string) => void }) {
  const [connectors, setConnectors] = useState<Connector[]>([]);
  const [loading, setLoading] = useState(true);
  const [engine, setEngine] = useState('');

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
    client
      .getEngine({})
      .then((res) => {
        if (active) setEngine(res.current);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [client]);

  return (
    <div>
      <div class="brand-bar">
        <span class="brand-mark" aria-hidden="true">
          <svg width="14" height="14" viewBox="0 0 16 16" fill="none">
            <rect x="2" y="2" width="5" height="5" rx="1.5" fill="currentColor" />
            <rect x="9" y="2" width="5" height="5" rx="1.5" fill="currentColor" opacity="0.45" />
            <rect x="2" y="9" width="5" height="5" rx="1.5" fill="currentColor" opacity="0.45" />
            <rect x="9" y="9" width="5" height="5" rx="1.5" fill="currentColor" />
          </svg>
        </span>
        <span class="brand-name">Duq</span>
        <span class="brand-tag mono">CORE</span>
      </div>

      <div class="section-title">Connectors</div>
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
                onClick={() => onNavigate(`#/connectors/${encodeURIComponent(c.name)}`)}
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

      <div class="section">
        <button type="button" class="row row-button" onClick={() => onNavigate('#/add')}>
          <div class="row-lead">
            <span class="icon-plus" aria-hidden="true">+</span>
            <span class="title">Add connector</span>
          </div>
          <span class="chevron" aria-hidden="true">›</span>
        </button>
        <button type="button" class="row row-button" onClick={() => onNavigate('#/engine')}>
          <span class="title">Engine</span>
          <div class="row-end">
            {engine && <span class="meta-value mono">{engine}</span>}
            <span class="chevron" aria-hidden="true">›</span>
          </div>
        </button>
      </div>
    </div>
  );
}

function ConnectorScreen({ client, name, onRemoved }: { client: Client; name: string; onRemoved: () => void }) {
  const [connector, setConnector] = useState<Connector | null>(null);
  const [keyInput, setKeyInput] = useState('');
  const [signInOpened, setSignInOpened] = useState(false);

  const load = () => {
    client
      .listConnectors({})
      .then((res) => setConnector(res.connectors.find((c) => c.name === name) ?? null))
      .catch(showError);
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
        client
          .giveKey({ connector: connector.name, key: val })
          .then(() => load())
          .catch(showError);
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

    if (connector.state === 'waits for a sign-in') {
      const onSignIn = () => {
        setSignInOpened(true);
        if (connector.asks) {
          tg.openLink(connector.asks);
        } else {
          client
            .connect({ server: connector.name })
            .then((res) => {
              if (res.outcome?.asks) tg.openLink(res.outcome.asks);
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

  const setToolState = (toolName: string, state: string) => {
    client
      .setTools({ connector: connector.name, tools: [toolName], state })
      .then(() => {
        setConnector((prev) =>
          prev
            ? {
                ...prev,
                tools: prev.tools.map((t) => (t.name === toolName ? { ...t, state } : t)),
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

  const onRemove = () => {
    const run = () => {
      client
        .removeConnector({ connector: connector.name })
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
            <div class="subtitle mono">{connector.place}</div>
          </div>
          <span class={statusTone(state, connector.error)}>
            <span class="status-dot" aria-hidden="true" />
            {state}
          </span>
        </div>
        {connector.error && <div class="notice danger">{connector.error}</div>}
      </div>

      {connector.state === 'waits for a key' && (
        <div class="section">
          <div class="notice">
            <div class="subtitle">{connector.asks || 'Key'}</div>
            <input
              type="password"
              class="input"
              aria-label="Key"
              placeholder="Enter key"
              value={keyInput}
              onInput={(e) => setKeyInput((e.target as HTMLInputElement).value)}
            />
          </div>
        </div>
      )}

      {connector.tools.length > 0 && (
        <div>
          <div class="section-title">Tools</div>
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
                      onClick={() => setToolState(t.name, st)}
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

  useEffect(() => {
    client
      .searchConnectors({ query })
      .then((res) => {
        setOffers(res.offers);
        setWarning(res.warning);
      })
      .catch(showError);
  }, [client, query]);

  const sorted = useMemo(
    () => [...offers].sort((a, b) => Number(b.checked) - Number(a.checked)),
    [offers],
  );

  const connect = (server: string) => {
    client
      .connect({ server })
      .then((res) => onConnected(res.outcome?.connector?.name || server))
      .catch(showError);
  };

  return (
    <div>
      <div class="section">
        <div class="notice">
          <input
            type="search"
            class="input"
            aria-label="Search"
            placeholder="Search connectors"
            value={query}
            onInput={(e) => setQuery((e.target as HTMLInputElement).value)}
          />
        </div>
        {warning && <div class="notice danger">{warning}</div>}
      </div>
      <div class="section">
        {sorted.length === 0 ? (
          <div class="empty">Nothing found.</div>
        ) : (
          sorted.map((o) => (
            <button type="button" key={o.name} class="row row-button" onClick={() => connect(o.name)}>
              <div class="row-main">
                <div class="title">{o.title || o.name}</div>
                <div class="subtitle">{o.description}</div>
                {!o.checked && <div class="subtitle">Not checked by Duq</div>}
              </div>
              <div class="row-end">
                {o.needsKey && <span class="badge">Key</span>}
                <span class="chevron" aria-hidden="true">›</span>
              </div>
            </button>
          ))
        )}
      </div>
    </div>
  );
}

function EngineScreen({ client }: { client: Client }) {
  const [current, setCurrent] = useState('');
  const [names, setNames] = useState<string[]>([]);
  const [restarting, setRestarting] = useState(false);

  useEffect(() => {
    client
      .getEngine({})
      .then((res) => {
        setCurrent(res.current);
        setNames(res.names);
      })
      .catch(showError);
  }, [client]);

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
      <div class="section-title">Engines</div>
      <div class="section">
        {names.map((n) => (
          <button type="button" key={n} class="row row-button" onClick={() => choose(n)}>
            <span class="title mono">{n}</span>
            {n === current && <span class="badge">Current</span>}
          </button>
        ))}
      </div>
      {restarting && (
        <div class="section">
          <div class="notice">Duq restarts on the new engine.</div>
        </div>
      )}
    </div>
  );
}
