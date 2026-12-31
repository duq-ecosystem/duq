import { describe, it, expect, beforeEach, vi } from 'vitest';
import { render, fireEvent, waitFor, cleanup } from '@testing-library/preact';
import { Code, ConnectError, createRouterTransport } from '@connectrpc/connect';
import { ClientService } from './gen/duq/client/v1/client_pb';
import { App, clampQuotaPercent, formatNodeVersion, formatQuotaReset } from './App';
import { authInterceptor } from './api';
import type { TelegramWebApp } from './telegram';

function setupTelegram(initData = 'd') {
  let mainClick: (() => void) | undefined;
  let backClick: (() => void) | undefined;
  const events: Record<string, Array<() => void>> = {};
  const confirmQueue: boolean[] = [];

  const tg: TelegramWebApp = {
    initData,
    ready: vi.fn(),
    expand: vi.fn(),
    setHeaderColor: vi.fn(),
    setBackgroundColor: vi.fn(),
    MainButton: {
      setText: vi.fn(),
      setParams: vi.fn(),
      show: vi.fn(),
      hide: vi.fn(),
      showProgress: vi.fn(),
      hideProgress: vi.fn(),
      onClick: vi.fn((cb) => {
        mainClick = cb;
      }),
      offClick: vi.fn((cb) => {
        if (mainClick === cb) mainClick = undefined;
      }),
    },
    BackButton: {
      show: vi.fn(),
      hide: vi.fn(),
      onClick: vi.fn((cb) => {
        backClick = cb;
      }),
      offClick: vi.fn((cb) => {
        if (backClick === cb) backClick = undefined;
      }),
    },
    showConfirm: vi.fn((_msg, cb) => {
      cb(confirmQueue.shift() ?? false);
    }),
    showAlert: vi.fn(),
    openLink: vi.fn(),
    onEvent: vi.fn((name, cb) => {
      events[name] = events[name] ?? [];
      events[name].push(cb);
    }),
    offEvent: vi.fn((name, cb) => {
      events[name] = (events[name] ?? []).filter((f) => f !== cb);
    }),
  };
  window.Telegram = { WebApp: tg };

  return {
    tg,
    pressMain: () => mainClick?.(),
    pressBack: () => backClick?.(),
    emit: (name: string) => events[name]?.forEach((cb) => cb()),
    pushConfirm: (...answers: boolean[]) => confirmQueue.push(...answers),
  };
}

describe('Mini App', () => {
  beforeEach(() => {
    cleanup();
    window.location.hash = '#/';
  });

  it('carries launch data on every call', async () => {
    setupTelegram('d');
    const authHeaders: string[] = [];
    const base = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({ connectors: [] }),
      });
    });
    const transport: typeof base = {
      ...base,
      unary: async (method, signal, timeoutMs, header, message, options) => {
        const h = new Headers(header);
        authHeaders.push(h.get('Authorization') ?? '');
        return base.unary(method, signal, timeoutMs, h, message, options);
      },
    };
    // Wrap with authInterceptor via makeTransport logic: test authInterceptor directly with router.
    const wrapped: typeof base = {
      ...base,
      unary: (method, signal, timeoutMs, header, message, options) =>
        authInterceptor()(async (req) => {
          authHeaders.push(req.header.get('Authorization') ?? '');
          return base.unary(method, signal, timeoutMs, req.header, message, options);
        })({
          stream: false,
          service: method.parent,
          method,
          url: '/',
          init: {},
          signal: signal ?? new AbortController().signal,
          header: new Headers(header),
          contextValues: options?.contextValues ?? ({} as never),
          message: message as never,
        }),
    };

    render(<App transport={wrapped} />);
    await waitFor(() => expect(authHeaders).toContain('tma d'));
  });

  it('calls SetTools when switching a tool state', async () => {
    setupTelegram();
    window.location.hash = '#/connectors/srv';
    const setCalls: Array<{ connector: string; tools: string[]; state: string }> = [];
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({
          connectors: [
            {
              name: 'srv',
              title: 'Srv',
              place: 'https://srv.test/mcp',
              state: 'connected',
              tools: [{ name: 'x', state: 'asks' }],
            },
          ],
        }),
        setTools: (req) => {
          setCalls.push({ connector: req.connector, tools: req.tools, state: req.state });
          return { connector: { name: 'srv', title: 'Srv' } };
        },
      });
    });

    const { getByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('x')).toBeTruthy());
    fireEvent.click(getByText('free'));
    await waitFor(() => expect(setCalls).toEqual([{ connector: 'srv', tools: ['x'], state: 'free' }]));
    expect(getByText('free').className).toContain('active');
  });

  it('asks confirmation before removing', async () => {
    const mock = setupTelegram();
    window.location.hash = '#/connectors/srv';
    let removed = 0;
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({
          connectors: [{ name: 'srv', title: 'Srv', place: 'https://srv.test/mcp', state: 'connected' }],
        }),
        removeConnector: () => {
          removed++;
          return { connector: { name: 'srv' } };
        },
      });
    });

    const { getByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('Remove')).toBeTruthy());

    mock.pushConfirm(false, true);
    fireEvent.click(getByText('Remove'));
    expect(removed).toBe(0);

    fireEvent.click(getByText('Remove'));
    await waitFor(() => expect(removed).toBe(1));
    expect(window.location.hash).toBe('#/connectors');
  });

  it('renders Connectors terminology on connectors and add screens', async () => {
    setupTelegram();
    window.location.hash = '#/connectors';
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({ connectors: [] }),
        searchConnectors: () => ({ offers: [] }),
      });
    });

    const { getAllByText, getByText, getByPlaceholderText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('No connectors connected.')).toBeTruthy());
    expect(getAllByText('Connectors').length).toBeGreaterThanOrEqual(1);
    expect(getByText('+ Add')).toBeTruthy();

    fireEvent.click(getByText('+ Add'));
    await waitFor(() => expect(getByPlaceholderText('Search, or paste an address or a connection link')).toBeTruthy());
  });

  it('lists catalog servers in one list and confirms before connecting', async () => {
    const mock = setupTelegram();
    window.location.hash = '#/add';
    const connected: string[] = [];
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        searchConnectors: () => ({
          offers: [
            { name: 'context7', title: 'Context7', description: 'Docs', checked: true },
            { name: 'io.example/docs', title: 'Example Docs', description: 'External', checked: false },
          ],
        }),
        connect: (req) => {
          connected.push(req.server);
          return { outcome: { connector: { name: req.server }, state: 'connected' } };
        },
      });
    });

    const { getByText, getAllByText, queryAllByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('Example Docs')).toBeTruthy());
    expect(getAllByText('Verified').length).toBeGreaterThanOrEqual(2);
    expect(getByText('MCP Registry')).toBeTruthy();
    expect(queryAllByText('Not checked by Duq')).toHaveLength(1);
    expect(getByText('Context7').closest('.section')).not.toBe(getByText('Example Docs').closest('.section'));

    mock.pushConfirm(false, true);
    const connectBtns = getAllByText('Connect');
    fireEvent.click(connectBtns[0]);
    expect(connected).toEqual([]);

    fireEvent.click(connectBtns[0]);
    await waitFor(() => expect(connected).toEqual(['context7']));
  });

  it('connects by a pasted link and searches the registry for none of it', async () => {
    setupTelegram().pushConfirm(true);
    window.location.hash = '#/add';
    const connected: string[] = [];
    const searched: string[] = [];
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        searchConnectors: (req) => {
          searched.push(req.query);
          return { offers: [] };
        },
        connect: (req) => {
          connected.push(req.server);
          return { outcome: { connector: { name: 'srv-test' }, state: 'connected' } };
        },
      });
    });
    const link = 'https://srv.test/mcp#token=s3cret';

    const { getByText, getByLabelText, queryByText } = render(<App transport={transport} />);
    fireEvent.input(getByLabelText('Search'), { target: { value: link } });
    await waitFor(() => expect(getByText('https://srv.test/mcp')).toBeTruthy());
    expect(queryByText(/s3cret/)).toBeNull();
    fireEvent.click(getByText('Connect'));

    await waitFor(() => expect(connected).toEqual([link]));
    expect(searched.join()).not.toContain('srv.test');
  });

  it('sends key via GiveKey and empties the field', async () => {
    const mock = setupTelegram();
    window.location.hash = '#/connectors/srv';
    const keys: Array<{ connector: string; key: string }> = [];
    let state = 'waits for a key';
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({
          connectors: [{ name: 'srv', title: 'Srv', place: 'https://srv.test/mcp', state, asks: 'API key' }],
        }),
        giveKey: (req) => {
          keys.push({ connector: req.connector, key: req.key });
          state = 'connected';
          return { outcome: { connector: { name: 'srv' }, state: 'connected' } };
        },
      });
    });

    const { getByLabelText } = render(<App transport={transport} />);
    const input = await waitFor(() => getByLabelText('Key') as HTMLInputElement);
    fireEvent.input(input, { target: { value: 'abc' } });
    mock.pressMain();
    await waitFor(() => expect(keys).toEqual([{ connector: 'srv', key: 'abc' }]));
    expect(input.value).toBe('');
  });

  it('follows a server that takes its own name once its key is given', async () => {
    const mock = setupTelegram();
    window.location.hash = '#/connectors/srv-test';
    let connector = { name: 'srv-test', title: 'srv.test', place: 'https://srv.test/mcp', state: 'waits for a key', asks: 'API key' };
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({ connectors: [connector] }),
        giveKey: () => {
          connector = { ...connector, name: 'own', title: 'Own Notes', state: 'connected', asks: '' };
          return { outcome: { connector: { name: 'own' }, state: 'connected' } };
        },
      });
    });

    const { getByLabelText, getAllByText } = render(<App transport={transport} />);
    fireEvent.input(await waitFor(() => getByLabelText('Key')), { target: { value: 'abc' } });
    mock.pressMain();

    await waitFor(() => expect(window.location.hash).toBe('#/connectors/own'));
    await waitFor(() => expect(getAllByText('Own Notes').length).toBeGreaterThan(0));
  });

  it('shows that a key is being tried until the answer comes', async () => {
    const mock = setupTelegram();
    window.location.hash = '#/connectors/srv';
    let answer = () => {};
    const answered = new Promise<void>((resolve) => {
      answer = resolve;
    });
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({
          connectors: [{ name: 'srv', title: 'Srv', place: 'https://srv.test/mcp', state: 'waits for a key', asks: 'API key' }],
        }),
        giveKey: async () => {
          await answered;
          return { outcome: { connector: { name: 'srv' }, state: 'waits for a key' } };
        },
      });
    });

    const { getByLabelText, getByRole, queryByRole } = render(<App transport={transport} />);
    const input = await waitFor(() => getByLabelText('Key') as HTMLInputElement);
    expect(queryByRole('progressbar')).toBeNull();
    fireEvent.input(input, { target: { value: 'abc' } });
    mock.pressMain();
    await waitFor(() => expect(mock.tg.MainButton.showProgress).toHaveBeenCalledWith(false));
    expect(input.disabled).toBe(true);
    expect(input.placeholder).toBe('Connecting…');
    expect(getByRole('progressbar', { name: 'Connecting' })).toBeTruthy();
    expect(mock.tg.MainButton.hideProgress).not.toHaveBeenCalled();

    answer();
    await waitFor(() => expect(mock.tg.MainButton.hideProgress).toHaveBeenCalled());
    expect(input.disabled).toBe(false);
    expect(queryByRole('progressbar')).toBeNull();
  });

  it('re-reads connector on activated event after Sign in', async () => {
    const mock = setupTelegram();
    window.location.hash = '#/connectors/srv';
    let listCalls = 0;
    let state = 'waits for a sign-in';
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => {
          listCalls++;
          return {
            connectors: [
              { name: 'srv', title: 'Srv', place: 'https://srv.test/mcp', state, asks: 'https://as.test/auth' },
            ],
          };
        },
      });
    });

    const { getByText } = render(<App transport={transport} />);
    await waitFor(() => expect(mock.tg.MainButton.show).toHaveBeenCalled());
    mock.pressMain();
    expect(mock.tg.openLink).toHaveBeenCalledWith('https://as.test/auth');
    await waitFor(() => expect(mock.tg.onEvent).toHaveBeenCalledWith('activated', expect.any(Function)));

    state = 'connected';
    mock.emit('activated');
    await waitFor(() => expect(listCalls).toBe(2));
    await waitFor(() => expect(getByText('connected')).toBeTruthy());
  });

  it('switches engine after confirmation', async () => {
    const mock = setupTelegram();
    window.location.hash = '#/engine';
    const switched: string[] = [];
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        getEngine: () => ({ current: 'native', names: ['native', 'claude'] }),
        switchEngine: (req) => {
          switched.push(req.name);
          return {};
        },
      });
    });

    const { getByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('claude')).toBeTruthy());
    mock.pushConfirm(true);
    fireEvent.click(getByText('claude'));
    await waitFor(() => expect(switched).toEqual(['claude']));
  });

  it('opens on Home dashboard, shows attention alerts, and navigates across all 4 tabs', async () => {
    const mock = setupTelegram();
    const setCalls: Array<{ connector: string; tools: string[]; state: string }> = [];
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({
          connectors: [
            {
              name: 'ctx',
              title: 'Context7',
              place: 'https://mcp.context7.com/mcp',
              state: 'connected',
              tools: [
                { name: 'resolve', state: 'asks' },
                { name: 'query', state: 'asks' },
              ],
            },
            {
              name: 'gh',
              title: 'GitHub',
              place: 'https://api.github.com/mcp',
              state: 'waits for a key',
            },
          ],
        }),
        setTools: (req) => {
          setCalls.push({ connector: req.connector, tools: req.tools, state: req.state });
          return { connector: { name: 'ctx' } };
        },
        listActivity: () => ({
          items: [
            {
              turn: 10n,
              at: '2026-12-24T15:00:00Z',
              kind: 'message',
              input: 'Check status',
              answer: 'All systems operational.',
              outcome: 'delivered',
            },
          ],
        }),
        getEngine: () => ({ current: 'claude', names: ['claude', 'native'] }),
        getStatus: () => ({
          version: '0.5.0.2',
          engine: 'claude',
          engines: ['claude', 'native'],
          models: [{ level: 'default', model: 'claude-opus-4-6' }],
          channels: ['telegram', 'ПК в гостиной'],
          voiceEnabled: true,
          voiceHealthy: true,
          nest: { connected: true, version: '0.5.0.2' },
          nodes: [
            {
              name: 'living-pc',
              title: 'ПК в гостиной',
              connected: true,
              voice: true,
              version: '76214bb3f8723255a7d7081f87169cc9065c55f4',
            },
            { name: 'server', connected: true, voice: false, version: '0.5.0.2' },
          ],
        }),
      });
    });

    const { container, getAllByText, getByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('Online')).toBeTruthy());
    expect(container.querySelectorAll('.tab-btn').length).toBe(3);
    await waitFor(() => expect(getByText('2/2')).toBeTruthy());
    expect(getByText('v0.5.0.2')).toBeTruthy();
    expect(getByText('Healthy')).toBeTruthy();
    expect(getByText('ready')).toBeTruthy();
    expect(getByText('claude')).toBeTruthy();
    expect(getByText('claude-opus-4-6')).toBeTruthy();
    expect(getByText('2')).toBeTruthy();
    expect(getByText('active')).toBeTruthy();
    expect(getByText('Needs attention')).toBeTruthy();
    expect(getByText('GitHub')).toBeTruthy();
    expect(getByText('Check status')).toBeTruthy();
    expect(mock.tg.setHeaderColor).toHaveBeenCalledWith('#09090B');

    // Home -> Voice
    fireEvent.click(getByText('Voice'));
    await waitFor(() => expect(container.querySelector('.breadcrumbs')?.textContent).toBe('Home/Voice'));
    expect(getByText('Voice engine')).toBeTruthy();
    await waitFor(() => expect(getByText('Healthy')).toBeTruthy());
    fireEvent.click(container.querySelector('.back-btn')!);
    await waitFor(() => expect(window.location.hash).toBe('#/'));

    // Home -> Engine
    fireEvent.click(getByText('Engine'));
    await waitFor(() => expect(container.querySelector('.breadcrumbs')?.textContent).toBe('Home/Engine'));
    await waitFor(() => expect(getByText('Models')).toBeTruthy());
    expect(getByText('Engines')).toBeTruthy();
    expect(getByText('Server daemon')).toBeTruthy();
    expect(getByText('online')).toBeTruthy();
    fireEvent.click(container.querySelector('.back-btn')!);
    await waitFor(() => expect(window.location.hash).toBe('#/'));

    // Home -> Nodes
    fireEvent.click(getByText('Nodes'));
    await waitFor(() => expect(container.querySelector('.breadcrumbs')?.textContent).toBe('Home/Nodes'));
    await waitFor(() => expect(getByText('ПК в гостиной')).toBeTruthy());
    expect(getByText('server')).toBeTruthy();
    expect(getByText('living-pc · voice · 76214bb3')).toBeTruthy();
    expect(getAllByText('online').length).toBe(2);
    fireEvent.click(container.querySelector('.back-btn')!);
    await waitFor(() => expect(window.location.hash).toBe('#/'));

    // Home -> Channels
    fireEvent.click(getByText('Channels'));
    await waitFor(() => expect(container.querySelector('.breadcrumbs')?.textContent).toBe('Home/Channels'));
    await waitFor(() => expect(getByText('telegram')).toBeTruthy());
    expect(getByText('ПК в гостиной')).toBeTruthy();
    expect(getAllByText('active').length).toBe(2);
    fireEvent.click(container.querySelector('.back-btn')!);
    await waitFor(() => expect(getByText('See all ›')).toBeTruthy());

    fireEvent.click(getByText('See all ›'));
    await waitFor(() => expect(getByText('All systems operational.')).toBeTruthy());

    fireEvent.click(getByText('Connectors'));
    await waitFor(() => expect(getByText('Context7')).toBeTruthy());
    fireEvent.click(getByText('Context7'));
    await waitFor(() => expect(getByText('All free')).toBeTruthy());
    fireEvent.click(getByText('All free'));
    await waitFor(() =>
      expect(setCalls).toEqual([{ connector: 'ctx', tools: ['resolve', 'query'], state: 'free' }]),
    );
  });

  it('renders activity summaries and toggles card expansion on Activity screen', async () => {
    const mock = setupTelegram();
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listActivity: () => ({
          items: [
            {
              turn: 11n,
              at: '2026-12-24T20:00:00Z',
              kind: 'signal',
              input: 'No new updates',
              answer: '',
              outcome: 'silent',
            },
            {
              turn: 12n,
              at: '2026-12-24T20:05:00Z',
              kind: 'signal',
              input: 'duq · antigravity: Deploy done',
              answer: 'Готово',
              outcome: 'answered',
            },
          ],
        }),
      });
    });

    const { getAllByText, getByText } = render(<App transport={transport} />);
    fireEvent.click(getByText('Activity'));
    await waitFor(() => expect(getAllByText('No new updates').length).toBeGreaterThan(0));
    expect(getAllByText('duq · antigravity: Deploy done').length).toBeGreaterThan(0);
    fireEvent.click(getAllByText('duq · antigravity: Deploy done')[0]!);
    expect(mock.tg.ready).toHaveBeenCalled();
  });

  it('switches top tabs on horizontal swipe and ignores vertical scroll', async () => {
    setupTelegram();
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({ connectors: [] }),
        listActivity: () => ({ items: [] }),
        getStatus: () => ({ version: '0.5.0.2', engine: 'claude', engines: ['claude'] }),
      });
    });

    const { container, getByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('Online')).toBeTruthy());

    const shell = container.querySelector('.app-shell')!;
    const track = container.querySelector('.tab-track') as HTMLElement;
    expect(track).toBeTruthy();

    // Vertical scroll should stay on Home and not enter dragging state.
    fireEvent.touchStart(shell, { touches: [{ clientX: 200, clientY: 300 }] });
    fireEvent.touchMove(shell, { touches: [{ clientX: 196, clientY: 160 }] });
    expect(track.className).not.toContain('dragging');
    fireEvent.touchEnd(shell, { changedTouches: [{ clientX: 190, clientY: 120 }] });
    expect(window.location.hash).toBe('#/');

    // Swipe left: follows finger during touchMove and switches Home -> Connectors on touchEnd.
    fireEvent.touchStart(shell, { touches: [{ clientX: 260, clientY: 200 }] });
    fireEvent.touchMove(shell, { touches: [{ clientX: 180, clientY: 204 }] });
    expect(track.className).toContain('dragging');
    expect(track.style.transform).toMatch(/-\s*80px/);
    fireEvent.touchEnd(shell, { changedTouches: [{ clientX: 120, clientY: 210 }] });
    await waitFor(() => expect(window.location.hash).toBe('#/connectors'));

    // Swipe right: Connectors -> Home.
    fireEvent.touchStart(shell, { touches: [{ clientX: 100, clientY: 200 }] });
    fireEvent.touchMove(shell, { touches: [{ clientX: 180, clientY: 202 }] });
    expect(track.className).toContain('dragging');
    fireEvent.touchEnd(shell, { changedTouches: [{ clientX: 240, clientY: 205 }] });
    await waitFor(() => expect(window.location.hash).toBe('#/'));
  });

  it('shows Down voice health and offline nodes cleanly', async () => {
    setupTelegram();
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({ connectors: [] }),
        listActivity: () => ({ items: [] }),
        getStatus: () => ({
          version: '0.5.0.2',
          engine: 'native',
          engines: ['native'],
          channels: ['telegram', 'node'],
          voiceEnabled: true,
          voiceHealthy: false,
          nodes: [{ name: 'kitchen', connected: false, voice: true, version: '0.5.0.1' }],
        }),
      });
    });

    const { container, getAllByText, getByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('Down')).toBeTruthy());
    expect(getByText('Down').closest('.status-pill')?.className).toContain('status-err');
    expect(getByText('Down').closest('.bento-btn')?.className).toContain('bento-err');
    expect(getByText('0/1')).toBeTruthy();

    fireEvent.click(getByText('Voice'));
    await waitFor(() => expect(container.querySelector('.breadcrumbs')?.textContent).toBe('Home/Voice'));
    await waitFor(() => expect(getAllByText('Down').length).toBeGreaterThan(0));
    fireEvent.click(container.querySelector('.back-btn')!);
    await waitFor(() => expect(window.location.hash).toBe('#/'));

    fireEvent.click(getByText('Nodes'));
    await waitFor(() => expect(getByText('kitchen')).toBeTruthy());
    expect(getByText('offline')).toBeTruthy();
  });

  it('creates node invite, renames, upgrades, and removes a node from Nodes screens', async () => {
    const mock = setupTelegram();
    window.location.hash = '#/nodes';
    const created: Array<{ name: string; title: string }> = [];
    const renamed: Array<{ name: string; title: string }> = [];
    const upgraded: string[] = [];
    const removed: string[] = [];
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        getStatus: () => ({
          version: '0.6.1.0',
          engine: 'native',
          engines: ['native'],
          nodes: [{ name: 'laptop', title: 'Ноутбук', connected: true, voice: true, version: 'oldrev12', upgradable: true }],
        }),
        createNodeInvite: (req) => {
          created.push({ name: req.name, title: req.title });
          return { name: 'pk-v-gostinoy', title: req.title, installCommand: 'curl -fsSL https://duq.test/node-install/tok | sh' };
        },
        renameNode: (req) => {
          renamed.push({ name: req.name, title: req.title });
          return { node: { name: req.name, title: req.title } };
        },
        upgradeNode: (req) => {
          upgraded.push(req.name);
          return { version: 'newrev12' };
        },
        removeNode: (req) => {
          removed.push(req.name);
          return {};
        },
      });
    });

    const { getByText, getByLabelText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('Ноутбук')).toBeTruthy());

    fireEvent.click(getByText('+ Add'));
    await waitFor(() => expect(getByLabelText('Display name')).toBeTruthy());
    fireEvent.input(getByLabelText('Display name'), { target: { value: 'ПК в гостиной' } });
    fireEvent.click(getByText('Create invite'));
    await waitFor(() => expect(getByText('curl -fsSL https://duq.test/node-install/tok | sh')).toBeTruthy());
    expect(created).toEqual([{ name: '', title: 'ПК в гостиной' }]);

    mock.pressBack();
    await waitFor(() => expect(getByText('Ноутбук')).toBeTruthy());
    fireEvent.click(getByText('Ноутбук'));
    await waitFor(() => expect(getByText('Update node')).toBeTruthy());

    fireEvent.input(getByLabelText('Display name'), { target: { value: 'Ноут' } });
    fireEvent.click(getByText('Save'));
    await waitFor(() => expect(renamed).toEqual([{ name: 'laptop', title: 'Ноут' }]));

    mock.pushConfirm(true, true);
    fireEvent.click(getByText('Update node'));
    await waitFor(() => expect(upgraded).toEqual(['laptop']));

    fireEvent.click(getByText('Remove node'));
    await waitFor(() => expect(removed).toEqual(['laptop']));
  });

  it('shows live progress bar, restarts, and completion during node update, plus inline errors', async () => {
    vi.useFakeTimers();
    try {
      const mock = setupTelegram();
      window.location.hash = '#/nodes/laptop';
      let pollStep = 0;
      let shouldFail = true;
      const transport = createRouterTransport(({ service }) => {
        service(ClientService, {
          getStatus: () => {
            if (pollStep === 1) {
              return {
                nodes: [
                  { name: 'laptop', title: 'Ноутбук', connected: false, voice: true, version: 'ecbbbd4b12345678', upgradable: false },
                ],
              };
            }
            if (pollStep >= 2) {
              return {
                nodes: [
                  { name: 'laptop', title: 'Ноутбук', connected: true, voice: true, version: 'f4f56efa12345678', upgradable: false },
                ],
              };
            }
            return {
              nodes: [
                { name: 'laptop', title: 'Ноутбук', connected: true, voice: true, version: 'ecbbbd4b12345678', upgradable: true },
              ],
            };
          },
          upgradeNode: () => {
            if (shouldFail) {
              throw new ConnectError('node offline', Code.Unavailable);
            }
            return { version: 'f4f56efa12345678' };
          },
        });
      });

      const { container, getByText } = render(<App transport={transport} />);
      await waitFor(() => expect(getByText('Update node')).toBeTruthy());

      // First attempt fails inline with error bar.
      mock.pushConfirm(true);
      fireEvent.click(getByText('Update node'));
      await waitFor(() => expect(getByText('Update failed')).toBeTruthy());
      expect(container.querySelector('.upgrade-box .subtitle.danger')?.textContent).toContain('node offline');
      expect(container.querySelector('.progress-bar.err')).toBeTruthy();

      // Retry succeeds -> downloading -> restarting -> done.
      shouldFail = false;
      mock.pushConfirm(true);
      fireEvent.click(getByText('Retry'));
      await waitFor(() => expect(getByText('Downloading & installing…')).toBeTruthy());
      expect(getByText('→ f4f56efa')).toBeTruthy();
      expect(container.querySelector('.progress-bar.indeterminate')).toBeTruthy();

      pollStep = 1;
      await vi.advanceTimersByTimeAsync(2100);
      await waitFor(() => expect(getByText('Restarting node…')).toBeTruthy());
      expect(getByText('offline')).toBeTruthy();

      pollStep = 2;
      await vi.advanceTimersByTimeAsync(2100);
      await waitFor(() => expect(getByText('Updated to f4f56efa')).toBeTruthy());
      expect(container.querySelector('.progress-bar.done')).toBeTruthy();
      expect(getByText('f4f56efa')).toBeTruthy();

      // Auto-clears to Up to date after 3s and hides Update node button.
      await vi.advanceTimersByTimeAsync(3100);
      await waitFor(() => expect(getByText('Up to date')).toBeTruthy());
      expect(container.querySelector('.progress-bar')).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it('tracks navigation stack depth from Home vs Connectors and pops via breadcrumb or edge swipe', async () => {
    const mock = setupTelegram();
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({
          connectors: [
            { name: 'ctx', title: 'Context7', place: 'https://mcp.context7.com/mcp', state: 'connected' },
            { name: 'gh', title: 'GitHub', place: 'https://api.github.com/mcp', state: 'waits for a key' },
          ],
        }),
        listActivity: () => ({ items: [] }),
        getStatus: () => ({ version: '0.5.0.2', engine: 'claude', engines: ['claude'] }),
        searchConnectors: () => ({
          offers: [{ name: 'deepwiki', title: 'DeepWiki', description: 'Docs', checked: true }],
        }),
        connect: () => ({ outcome: { connector: { name: 'deepwiki', title: 'DeepWiki' }, state: 'connected' } }),
      });
    });

    const { container, getByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('GitHub')).toBeTruthy());

    // Open GitHub from Home -> Needs attention: stack is [Home, GitHub].
    fireEvent.click(getByText('GitHub'));
    await waitFor(() => expect(container.querySelector('.sub-header')).toBeTruthy());
    expect(container.querySelector('.back-btn')?.textContent).toContain('Home');
    expect(container.querySelector('.breadcrumbs')?.textContent).toBe('Home/GitHub');
    expect(mock.tg.BackButton.show).toHaveBeenCalled();

    // Clicking ‹ Home pops back to Home (not Connectors).
    fireEvent.click(container.querySelector('.back-btn')!);
    await waitFor(() => expect(window.location.hash).toBe('#/'));
    await waitFor(() => expect(getByText('Online')).toBeTruthy());

    // Open Context7 from Connectors: stack is [Connectors, Context7].
    fireEvent.click(container.querySelectorAll('.tab-btn')[1]);
    await waitFor(() => expect(getByText('Context7')).toBeTruthy());
    fireEvent.click(getByText('Context7'));
    await waitFor(() => expect(container.querySelector('.breadcrumbs')?.textContent).toBe('Connectors/Context7'));

    // Left-edge swipe right pops back to Connectors.
    const shell = container.querySelector('.app-shell')!;
    fireEvent.touchStart(shell, { touches: [{ clientX: 18, clientY: 240 }] });
    fireEvent.touchMove(shell, { touches: [{ clientX: 96, clientY: 244 }] });
    fireEvent.touchEnd(shell, { changedTouches: [{ clientX: 140, clientY: 248 }] });
    await waitFor(() => expect(window.location.hash).toBe('#/connectors'));

    // Connecting from + Add replaces top so Back returns to Connectors.
    fireEvent.click(getByText('+ Add'));
    await waitFor(() => expect(container.querySelector('.breadcrumbs')?.textContent).toBe('Connectors/Add connector'));
    await waitFor(() => expect(getByText('Connect')).toBeTruthy());
    mock.pushConfirm(true);
    fireEvent.click(getByText('Connect'));
    await waitFor(() => expect(window.location.hash).toBe('#/connectors/deepwiki'));
    expect(container.querySelector('.back-btn')?.textContent).toContain('Connectors');
    mock.pressBack();
    await waitFor(() => expect(window.location.hash).toBe('#/connectors'));
  });

  // Pipeline: Mini App displays node UUID and edits node description
  it('Pipeline_Mini_App_displays_node_UUID_and_edits_node_description', async () => {
    setupTelegram();
    const renameCalls: Array<{ name: string; title: string; description?: string }> = [];
    const inviteCalls: Array<{ name: string; title: string; description: string }> = [];
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({ connectors: [] }),
        listActivity: () => ({ items: [] }),
        getStatus: () => ({
          version: '0.5.0.2',
          engine: 'native',
          engines: ['native'],
          nodes: [
            {
              id: '11111111-1111-4111-8111-111111111111',
              name: 'laptop',
              title: 'Ноутбук',
              description: 'В кабинете',
              connected: true,
              voice: true,
              version: '0.5.0.2',
            },
          ],
        }),
        renameNode: (req) => {
          renameCalls.push({ name: req.name, title: req.title, description: req.description });
          return {
            node: {
              id: '11111111-1111-4111-8111-111111111111',
              name: req.name,
              title: req.title,
              description: req.description ?? '',
              connected: true,
              voice: true,
              version: '0.5.0.2',
            },
          };
        },
        createNodeInvite: (req) => {
          inviteCalls.push({ name: req.name, title: req.title, description: req.description });
          return {
            id: '22222222-2222-4222-8222-222222222222',
            name: 'pc',
            title: req.title,
            description: req.description,
            installCommand: 'curl -fsSL https://duq.example/node-install/tok | sh',
            windowsInstallCommand: 'irm https://duq.example/node-install/tok/install.ps1 | iex',
            androidInstallUrl: 'https://duq.example/node-install/tok/android',
            androidPairUrl: 'duq://pair?origin=https%3A%2F%2Fduq.example&token=tok',
            expiresAt: '2026-12-25T23:00:00Z',
          };
        },
      });
    });

    const { getByLabelText, getByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('Nodes')).toBeTruthy());
    fireEvent.click(getByText('Nodes'));
    await waitFor(() => expect(getByText('В кабинете')).toBeTruthy());

    // Open node detail: UUID is displayed and description is editable.
    fireEvent.click(getByText('Ноутбук'));
    await waitFor(() => expect(getByText(/11111111-1111-4111-8111-111111111111/)).toBeTruthy());
    const descInput = getByLabelText('Description for Duq') as HTMLInputElement;
    expect(descInput.value).toBe('В кабинете');
    fireEvent.input(descInput, { target: { value: 'На рабочем столе' } });
    fireEvent.click(getByText('Save'));
    await waitFor(() =>
      expect(renameCalls).toEqual([{ name: 'laptop', title: 'Ноутбук', description: 'На рабочем столе' }]),
    );

    // Add node screen accepts description.
    window.location.hash = '#/nodes/add';
    fireEvent(window, new HashChangeEvent('hashchange'));
    await waitFor(() => expect(getByLabelText('Description for Duq')).toBeTruthy());
    fireEvent.input(getByLabelText('Display name'), { target: { value: 'ПК' } });
    fireEvent.input(getByLabelText('Description for Duq'), { target: { value: 'В гостиной у ТВ' } });
    fireEvent.click(getByText('Create invite'));
    await waitFor(() =>
      expect(inviteCalls).toEqual([{ name: '', title: 'ПК', description: 'В гостиной у ТВ' }]),
    );
    const copied: string[] = [];
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: (text: string) => Promise.resolve(copied.push(text)) },
      configurable: true,
    });
    // Pipeline: AddNodeScreen renders and copies Android install link
    await waitFor(() => expect(getByText('irm https://duq.example/node-install/tok/install.ps1 | iex')).toBeTruthy());
    fireEvent.click(getByLabelText('Copy Windows command'));
    expect(copied).toEqual(['irm https://duq.example/node-install/tok/install.ps1 | iex']);
    await waitFor(() => expect(getByText('https://duq.example/node-install/tok/android')).toBeTruthy());
    fireEvent.click(getByLabelText('Copy Android link'));
    expect(copied).toEqual([
      'irm https://duq.example/node-install/tok/install.ps1 | iex',
      'https://duq.example/node-install/tok/android',
    ]);
    expect(formatNodeVersion('android-1234567890abcdef')).toBe('android-12345678');
    expect(formatNodeVersion('android-0.1.0')).toBe('android-0.1.0');
  });

  // Pipeline: Mini App renders TelemetryScreen metrics, failures, spans, and switches windows
  it('renders TelemetryScreen metrics, failures, spans, and switches windows', async () => {
    setupTelegram();
    const windowsRequested: string[] = [];
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({ connectors: [] }),
        getStatus: () => ({ version: '0.3.8.0', engine: 'native', engines: ['native'], models: [], channels: ['telegram'], nodes: [] }),
        listActivity: () => ({ items: [] }),
        getTelemetry: (req) => {
          windowsRequested.push(req.window);
          return {
            window: req.window || '24h',
            generatedAt: '2026-12-28T03:00:00Z',
            uptimeSeconds: 3660n,
            turns: {
              total: req.window === '1h' ? 2n : 8n,
              answered: 7n,
              silent: 0n,
              failed: 1n,
              compactions: 1n,
              avgDurationMs: 240n,
              p95DurationMs: 900n,
              maxDurationMs: 900n,
            },
            tokens: { inputTokens: 2000n, outputTokens: 500n, cacheReadTokens: 1000n },
            engines: [
              {
                engine: 'native',
                level: 'default',
                calls: 8n,
                errors: 1n,
                inputTokens: 2000n,
                outputTokens: 500n,
                cacheReadTokens: 1000n,
                avgDurationMs: 210n,
              },
            ],
            tools: [{ name: 'telemetry', calls: 3n, errors: 0n, avgDurationMs: 14n, maxDurationMs: 22n }],
            failures: [
              { turn: 42n, at: '2026-12-28T02:55:00Z', kind: 'message', category: 'engine', message: 'provider timeout' },
            ],
            spans: [
              {
                traceId: 'aaaa1111bbbb2222cccc3333dddd4444',
                spanId: '1111222233334444',
                name: 'duq.engine.step',
                startedAt: '2026-12-28T02:55:00Z',
                durationMs: 900n,
                status: 'error',
                error: 'provider timeout',
                attributes: { 'gen_ai.system': 'native' },
              },
              {
                traceId: 'eeee1111ffff2222aaaa3333bbbb4444',
                spanId: '5555666677778888',
                name: 'duq.tool.call',
                startedAt: '2026-12-28T02:56:00Z',
                durationMs: 14n,
                status: 'ok',
                attributes: { 'gen_ai.tool.name': 'telemetry' },
              },
            ],
          };
        },
      });
    });

    const { getByText, queryByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('8 turns · 2.5k tok (24h)')).toBeTruthy());
    fireEvent.click(getByText('Telemetry'));

    await waitFor(() => expect(getByText('provider timeout')).toBeTruthy());
    expect(getByText('50% cached')).toBeTruthy();
    expect(getByText('1h 1m')).toBeTruthy();
    expect(getByText('duq.engine.step')).toBeTruthy();
    expect(getByText('duq.tool.call')).toBeTruthy();

    fireEvent.click(getByText('1h'));
    await waitFor(() => expect(windowsRequested).toContain('1h'));

    fireEvent.click(getByText('Errors'));
    await waitFor(() => expect(queryByText('duq.tool.call')).toBeNull());
    expect(getByText('duq.engine.step')).toBeTruthy();
  });

  // Pipeline: Mini App renders SkillsScreen creates edits and deletes skills
  it('renders SkillsScreen creates edits and deletes skills', async () => {
    const mock = setupTelegram();
    const store = new Map<
      string,
      { name: string; description: string; content: string; references: Record<string, string> }
    >([
      [
        'daily-brief',
        {
          name: 'daily-brief',
          description: 'Morning brief template',
          content: '---\nname: daily-brief\ndescription: Morning brief template\n---\n\nSend digest.',
          references: {
            'references/zeta.md': 'Zeta ref',
            'references/alpha.md': 'Alpha ref',
          },
        },
      ],
    ]);
    const saveCalls: Array<{
      name: string;
      description: string;
      content: string;
      references: Record<string, string>;
    }> = [];
    const getCalls: string[] = [];
    const deleteCalls: string[] = [];

    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({ connectors: [] }),
        getStatus: () => ({ version: '0.5.0.2', engine: 'native', engines: ['native'], models: [], channels: ['telegram'], nodes: [] }),
        listActivity: () => ({ items: [] }),
        listSkills: () => ({
          skills: Array.from(store.values()).map((s) => ({
            name: s.name,
            description: s.description,
            references: Object.keys(s.references),
            createdAt: '2026-12-30T00:00:00Z',
            updatedAt: '2026-12-30T00:00:00Z',
          })),
        }),
        getSkill: (req) => {
          getCalls.push(req.name);
          const found = store.get(req.name);
          if (!found) throw new ConnectError('skill not found', Code.NotFound);
          return {
            skill: {
              ...found,
              createdAt: '2026-12-30T00:00:00Z',
              updatedAt: '2026-12-30T00:00:00Z',
            },
          };
        },
        saveSkill: (req) => {
          const entry = {
            name: req.name,
            description: req.description,
            content: req.content,
            references: { ...req.references },
          };
          saveCalls.push(entry);
          store.set(req.name, entry);
          return {
            skill: {
              ...entry,
              createdAt: '2026-12-30T00:00:00Z',
              updatedAt: '2026-12-30T00:01:00Z',
            },
          };
        },
        deleteSkill: (req) => {
          deleteCalls.push(req.name);
          const existed = store.delete(req.name);
          return { deleted: existed };
        },
      });
    });

    const { container, getByLabelText, getByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('1 saved · SKILL.md')).toBeTruthy());

    // Navigate to #/skills and verify multi-ref badge ("2 refs") + clicking an existing skill row
    fireEvent.click(getByText('Skills'));
    await waitFor(() => expect(window.location.hash).toBe('#/skills'));
    await waitFor(() => expect(getByText('daily-brief')).toBeTruthy());
    expect(getByText('2 refs')).toBeTruthy();
    expect(container.querySelector('.breadcrumbs')?.textContent).toBe('Home/Skills');

    // Open existing daily-brief -> frontmatter is stripped in SKILL.md textarea and references are sorted [alpha, zeta]
    fireEvent.click(getByText('daily-brief'));
    await waitFor(() => expect(window.location.hash).toBe('#/skills/daily-brief'));
    await waitFor(() => expect((getByLabelText('SKILL.md content') as HTMLTextAreaElement).value).toBe('Send digest.'));
    const refPaths = Array.from(container.querySelectorAll('input[aria-label="Reference path"]')).map(
      (el) => (el as HTMLInputElement).value,
    );
    expect(refPaths).toEqual(['references/alpha.md', 'references/zeta.md']);
    // Remove first reference -> preserves remaining second row's DOM element and value
    const pathInputs = container.querySelectorAll('input[aria-label="Reference path"]');
    const secondPathEl = pathInputs[1];
    const removeBtns = Array.from(container.querySelectorAll('button')).filter((b) => b.textContent === 'Remove reference');
    fireEvent.click(removeBtns[0]);
    const remainingPaths = Array.from(container.querySelectorAll('input[aria-label="Reference path"]'));
    expect(remainingPaths).toHaveLength(1);
    expect(remainingPaths[0]).toBe(secondPathEl);
    expect((remainingPaths[0] as HTMLInputElement).value).toBe('references/zeta.md');
    fireEvent.click(getByText('Save skill'));
    await waitFor(() => expect(saveCalls).toHaveLength(1));
    expect(saveCalls[0].references).toEqual({ 'references/zeta.md': 'Zeta ref' });
    await waitFor(() => expect(getByText('Saved')).toBeTruthy());

    // Pop back to #/skills via back button and verify "1 ref" badge
    fireEvent.click(container.querySelector('.back-btn')!);
    await waitFor(() => expect(window.location.hash).toBe('#/skills'));
    await waitFor(() => expect(getByText('1 ref')).toBeTruthy());

    // Create a new skill with validation guards (empty path + duplicate path) then valid save
    fireEvent.click(getByText('+ New'));
    await waitFor(() => expect(window.location.hash).toBe('#/skills/new'));
    fireEvent.input(getByLabelText('Skill name'), { target: { value: 'weekly-review' } });
    fireEvent.input(getByLabelText('Skill description'), { target: { value: 'Summarize the week' } });
    fireEvent.input(getByLabelText('SKILL.md content'), { target: { value: 'Collect highlights.' } });
    fireEvent.click(getByText('+ Add reference'));
    fireEvent.input(getByLabelText('Reference content'), { target: { value: '# Missing path' } });
    fireEvent.click(getByText('Save skill'));
    expect(mock.tg.showAlert).toHaveBeenCalledWith('Reference path is required.');

    fireEvent.input(getByLabelText('Reference path'), { target: { value: 'references/format.md' } });
    fireEvent.input(getByLabelText('Reference content'), { target: { value: '# Format\n- Bullet' } });
    fireEvent.click(getByText('+ Add reference'));
    const dupInputs = container.querySelectorAll('input[aria-label="Reference path"]');
    fireEvent.input(dupInputs[1], { target: { value: 'format.md' } });
    fireEvent.click(getByText('Save skill'));
    expect(mock.tg.showAlert).toHaveBeenCalledWith('Duplicate reference path: format.md');

    // Clear the extra row so it is ignored as blank, then save
    fireEvent.input(dupInputs[1], { target: { value: '   ' } });
    fireEvent.click(getByText('Save skill'));

    await waitFor(() => expect(saveCalls).toHaveLength(2));
    expect(saveCalls[1]).toEqual({
      name: 'weekly-review',
      description: 'Summarize the week',
      content: 'Collect highlights.',
      references: { 'references/format.md': '# Format\n- Bullet' },
    });

    // Navigates to #/skills/weekly-review and calls GetSkill
    await waitFor(() => expect(window.location.hash).toBe('#/skills/weekly-review'));
    await waitFor(() => expect(getCalls).toContain('weekly-review'));
    await waitFor(() => expect((getByLabelText('Reference path') as HTMLInputElement).value).toBe('references/format.md'));

    // Edit SKILL.md and SaveSkill again
    fireEvent.input(getByLabelText('SKILL.md content'), { target: { value: 'Collect highlights and risks.' } });
    fireEvent.click(getByText('Save skill'));
    await waitFor(() => expect(saveCalls).toHaveLength(3));
    expect(saveCalls[2].content).toBe('Collect highlights and risks.');
    await waitFor(() => expect(getByText('Saved')).toBeTruthy());

    // Editing description, content, adding/editing/removing references each clear the "Saved" notice
    fireEvent.input(getByLabelText('Skill description'), { target: { value: 'Summarize the week thoroughly' } });
    await waitFor(() => expect(container.querySelector('.notice')).toBeNull());

    fireEvent.click(getByText('Save skill'));
    await waitFor(() => expect(saveCalls).toHaveLength(4));
    await waitFor(() => expect(getByText('Saved')).toBeTruthy());
    fireEvent.input(getByLabelText('SKILL.md content'), { target: { value: 'Collect highlights and action items.' } });
    await waitFor(() => expect(container.querySelector('.notice')).toBeNull());

    fireEvent.click(getByText('Save skill'));
    await waitFor(() => expect(saveCalls).toHaveLength(5));
    await waitFor(() => expect(getByText('Saved')).toBeTruthy());
    fireEvent.click(getByText('+ Add reference'));
    await waitFor(() => expect(container.querySelector('.notice')).toBeNull());

    const addedPathInputs = container.querySelectorAll('input[aria-label="Reference path"]');
    fireEvent.input(addedPathInputs[1], { target: { value: 'references/extra.md' } });
    fireEvent.click(getByText('Save skill'));
    await waitFor(() => expect(saveCalls).toHaveLength(6));
    await waitFor(() => expect(getByText('Saved')).toBeTruthy());
    fireEvent.input(container.querySelectorAll('input[aria-label="Reference path"]')[1], {
      target: { value: 'references/notes.md' },
    });
    await waitFor(() => expect(container.querySelector('.notice')).toBeNull());

    fireEvent.click(getByText('Save skill'));
    await waitFor(() => expect(saveCalls).toHaveLength(7));
    await waitFor(() => expect(getByText('Saved')).toBeTruthy());
    const extraRemoveBtns = Array.from(container.querySelectorAll('button')).filter(
      (b) => b.textContent === 'Remove reference',
    );
    fireEvent.click(extraRemoveBtns[1]);
    await waitFor(() => expect(container.querySelector('.notice')).toBeNull());

    // Decline delete confirmation -> 0 DeleteSkill calls; accept -> 1 DeleteSkill call and pop to #/skills
    mock.pushConfirm(false, true);
    fireEvent.click(getByText('Delete skill'));
    expect(deleteCalls).toEqual([]);

    fireEvent.click(getByText('Delete skill'));
    await waitFor(() => expect(deleteCalls).toEqual(['weekly-review']));
    await waitFor(() => expect(window.location.hash).toBe('#/skills'));

    // Delete remaining daily-brief without Telegram WebApp wrapper (!tg fallback) -> verify empty state "No skills saved."
    await waitFor(() => expect(getByText('daily-brief')).toBeTruthy());
    fireEvent.click(getByText('daily-brief'));
    await waitFor(() => expect(window.location.hash).toBe('#/skills/daily-brief'));
    await waitFor(() => expect(getByText('Delete skill')).toBeTruthy());
    delete (window as { Telegram?: unknown }).Telegram;
    fireEvent.click(getByText('Delete skill'));
    await waitFor(() => expect(deleteCalls).toEqual(['weekly-review', 'daily-brief']));
    await waitFor(() => expect(getByText('No skills saved.')).toBeTruthy());
  });

  it('shows retryable error state when GetSkill fails in edit mode', async () => {
    const mock = setupTelegram();
    window.location.hash = '#/skills/daily-brief';
    let attempt = 0;
    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        getSkill: () => {
          attempt += 1;
          if (attempt === 1) {
            throw new ConnectError('boom loading skill', Code.Unavailable);
          }
          if (attempt === 2) {
            return {};
          }
          return {
            skill: {
              name: 'daily-brief',
              description: 'Morning brief template',
              content: 'Send digest.',
              references: { 'references/alpha.md': 'Alpha ref' },
              createdAt: '2026-12-30T00:00:00Z',
              updatedAt: '2026-12-30T00:01:00Z',
            },
          };
        },
      });
    });

    const { getByLabelText, getByText, queryByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText(/boom loading skill/)).toBeTruthy());
    expect(mock.tg.showAlert).toHaveBeenCalledWith(expect.stringContaining('boom loading skill'));
    expect(getByText('Retry')).toBeTruthy();
    expect(queryByText('Save skill')).toBeNull();
    expect(queryByText('Delete skill')).toBeNull();

    // Missing res.skill is also treated as a retryable load error.
    fireEvent.click(getByText('Retry'));
    await waitFor(() => expect(getByText('Skill not found.')).toBeTruthy());
    expect(mock.tg.showAlert).toHaveBeenCalledWith('Skill not found.');
    expect(queryByText('Save skill')).toBeNull();
    expect(queryByText('Delete skill')).toBeNull();

    // Next retry succeeds and populates the editor.
    fireEvent.click(getByText('Retry'));
    await waitFor(() =>
      expect((getByLabelText('Skill description') as HTMLInputElement).value).toBe('Morning brief template'),
    );
    expect((getByLabelText('SKILL.md content') as HTMLTextAreaElement).value).toBe('Send digest.');
    expect((getByLabelText('Reference path') as HTMLInputElement).value).toBe('references/alpha.md');
    expect(getByText('Save skill')).toBeTruthy();
    expect(getByText('Delete skill')).toBeTruthy();
    expect(attempt).toBe(3);
  });

  // Pipeline: Mini App renders active running and waiting transfers with progress and cancels transfers
  it('renders active running and waiting transfers with progress and cancels transfers', async () => {
    vi.useFakeTimers();
    try {
      const mock = setupTelegram();
      window.location.hash = '#/nodes';
      const canceledIds: string[] = [];
      let listCalls = 0;
      const items = [
        {
          id: 'tr-run',
          sourceNode: 'laptop',
          sourcePath: '/home/danny/Videos',
          destNode: 'pc',
          destPath: 'D:\\Videos',
          isDir: true,
          filesDone: 3,
          filesTotal: 10,
          currentFile: 'clip4.mp4',
          state: 'running',
          waitingFor: '',
          bytesTransferred: 2147483648n,
          totalBytes: 4294967296n,
          via: 'lan',
          rateBytesPerSec: 10485760n,
          etaSeconds: 3725n,
          error: '',
          startedAt: '2026-12-30T05:00:00Z',
          finishedAt: '',
        },
        {
          id: 'tr-wait',
          sourceNode: 'phone',
          sourcePath: 'photos/2026',
          destNode: 'nest',
          destPath: '/srv/photos/2026',
          isDir: false,
          filesDone: 0,
          filesTotal: 0,
          currentFile: '',
          state: 'waiting',
          waitingFor: 'phone',
          bytesTransferred: 0n,
          totalBytes: 0n,
          via: 'relay',
          rateBytesPerSec: 0n,
          etaSeconds: 0n,
          error: '',
          startedAt: '2026-12-30T05:01:00Z',
          finishedAt: '',
        },
        {
          id: 'tr-done',
          sourceNode: 'nest',
          sourcePath: '/srv/report.pdf',
          destNode: 'phone',
          destPath: 'docs/report.pdf',
          isDir: false,
          filesDone: 0,
          filesTotal: 0,
          currentFile: '',
          state: 'completed',
          waitingFor: '',
          bytesTransferred: 2048n,
          totalBytes: 2048n,
          via: 'relay',
          rateBytesPerSec: 0n,
          etaSeconds: 0n,
          error: '',
          startedAt: '2026-12-30T04:50:00Z',
          finishedAt: '2026-12-30T04:51:00Z',
        },
        {
          id: 'tr-fail',
          sourceNode: 'laptop',
          sourcePath: '/missing.bin',
          destNode: 'nest',
          destPath: '/srv/missing.bin',
          isDir: false,
          filesDone: 0,
          filesTotal: 0,
          currentFile: '',
          state: 'failed',
          waitingFor: '',
          bytesTransferred: 512n,
          totalBytes: 1024n,
          via: 'relay',
          rateBytesPerSec: 0n,
          etaSeconds: 0n,
          error: 'permission denied',
          startedAt: '2026-12-30T04:40:00Z',
          finishedAt: '2026-12-30T04:41:00Z',
        },
      ];

      const transport = createRouterTransport(({ service }) => {
        service(ClientService, {
          getStatus: () => ({
            version: '0.6.1.0',
            engine: 'native',
            engines: ['native'],
            nodes: [{ name: 'laptop', title: 'Ноутбук', connected: true, voice: true, version: 'rev1' }],
          }),
          listNodeTransfers: () => {
            listCalls += 1;
            return { transfers: items.map((item) => ({ ...item })) };
          },
          cancelNodeTransfer: (req) => {
            canceledIds.push(req.id);
            const found = items.find((item) => item.id === req.id);
            if (!found) {
              throw new ConnectError('not found', Code.NotFound);
            }
            found.state = 'canceled';
            found.waitingFor = '';
            found.error = 'canceled';
            return { transfer: { ...found } };
          },
        });
      });

      const { container, getByLabelText, getByText, queryByLabelText } = render(<App transport={transport} />);
      await waitFor(() => expect(getByText('Transfers')).toBeTruthy());

      // Endpoints resolve display title for paired laptop and keep slugs for pc, phone, and nest.
      expect(getByText('Ноутбук → pc')).toBeTruthy();
      expect(getByText('phone → nest')).toBeTruthy();
      expect(getByText('nest → phone')).toBeTruthy();
      expect(getByText('/home/danny/Videos → D:\\Videos')).toBeTruthy();
      expect(getByText('photos/2026 → /srv/photos/2026')).toBeTruthy();

      // Byte/file progress, speed, ETA, route, waiting_for, and error details render accurately.
      expect(
        getByText('2.0 GiB / 4.0 GiB (50%) · 3/10 files · clip4.mp4 · 10.0 MiB/s · ETA 1h 2m · lan'),
      ).toBeTruthy();
      expect(getByText('0 B · relay · waiting for phone')).toBeTruthy();
      expect(getByText('2.0 KiB / 2.0 KiB (100%) · relay')).toBeTruthy();
      expect(getByText('permission denied')).toBeTruthy();
      expect(container.querySelector('.progress-bar.done')).toBeTruthy();
      expect(container.querySelector('.progress-bar.err')).toBeTruthy();
      expect(container.querySelector('.progress-bar.indeterminate')).toBeTruthy();

      // Completed and failed rows do not show Cancel buttons.
      expect(queryByLabelText('Cancel transfer tr-done')).toBeNull();
      expect(queryByLabelText('Cancel transfer tr-fail')).toBeNull();

      // Live polling updates active transfers (e.g. sub-hour and sub-minute ETAs).
      items[0].etaSeconds = 95n;
      await vi.advanceTimersByTimeAsync(2100);
      await waitFor(() => expect(listCalls).toBeGreaterThanOrEqual(2));
      await waitFor(() => expect(getByText(/ETA 1m 35s/)).toBeTruthy());

      items[0].etaSeconds = 12n;
      await vi.advanceTimersByTimeAsync(2100);
      await waitFor(() => expect(getByText(/ETA 12s/)).toBeTruthy());

      // Dismissing confirmation leaves transfer active; confirming cancels running and waiting transfers.
      mock.pushConfirm(false, true, true);
      fireEvent.click(getByLabelText('Cancel transfer tr-run'));
      expect(canceledIds).toEqual([]);

      fireEvent.click(getByLabelText('Cancel transfer tr-run'));
      await waitFor(() => expect(canceledIds).toEqual(['tr-run']));
      await waitFor(() => expect(queryByLabelText('Cancel transfer tr-run')).toBeNull());

      fireEvent.click(getByLabelText('Cancel transfer tr-wait'));
      await waitFor(() => expect(canceledIds).toEqual(['tr-run', 'tr-wait']));
      await waitFor(() => expect(queryByLabelText('Cancel transfer tr-wait')).toBeNull());
    } finally {
      vi.useRealTimers();
    }
  });

  // Pipeline: ClientService and Mini App list, add, and remove OAuth provider accounts
  it('Pipeline_ClientService_and_Mini_App_list_add_and_remove_OAuth_provider_accounts', async () => {
    const mock = setupTelegram();
    window.location.hash = '#/connectors/gmail';

    let accounts = ['owner@example.com', 'duq@example.com'];
    let defaultAccount = 'owner@example.com';
    let supportsAccounts = true;
    let pendingAsks = '';
    let nextAddAsks = 'https://accounts.example.com/o/oauth2/auth?prompt=select_account';
    const connectCalls: Array<{ server: string; addAccount: boolean }> = [];
    const removeCalls: Array<{ connector: string; account: string }> = [];

    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({
          connectors: [
            {
              name: 'gmail',
              title: 'Gmail',
              place: 'https://gmail.mcp.test',
              state: 'connected',
              asks: pendingAsks,
              accounts,
              defaultAccount,
              supportsAccounts,
              tools: [{ name: 'search_threads', state: 'asks' }],
            },
          ],
        }),
        connect: (req) => {
          connectCalls.push({ server: req.server, addAccount: req.addAccount });
          pendingAsks = nextAddAsks;
          return {
            outcome: {
              connector: { name: req.server, title: 'Gmail' },
              state: 'connected',
              asks: nextAddAsks,
            },
          };
        },
        removeConnector: (req) => {
          removeCalls.push({ connector: req.connector, account: req.account });
          if (req.account) {
            accounts = accounts.filter((a) => a !== req.account);
            if (defaultAccount === req.account) {
              defaultAccount = accounts[0] ?? '';
            }
          }
          return { connector: { name: req.connector, title: 'Gmail' } };
        },
        refreshConnector: (req) => ({
          outcome: { connector: { name: req.connector, title: 'Gmail' }, state: 'connected' },
        }),
      });
    });

    const { getByLabelText, getByText, queryAllByText, queryByText } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('Accounts')).toBeTruthy());
    expect(getByText('owner@example.com')).toBeTruthy();
    expect(getByText('duq@example.com')).toBeTruthy();
    expect(queryAllByText('default')).toHaveLength(1);
    expect(getByText('owner@example.com').closest('.row')?.textContent).toContain('default');
    expect(getByText('duq@example.com').closest('.row')?.textContent).not.toContain('default');
    expect(queryByText('Sign in')).toBeNull();

    // Clicking "+ Add account" calls Connect with addAccount: true, opens the sign-in URL, and shows the Sign in banner while asks is pending.
    fireEvent.click(getByText('+ Add account'));
    await waitFor(() => expect(connectCalls).toEqual([{ server: 'gmail', addAccount: true }]));
    expect(mock.tg.openLink).toHaveBeenCalledTimes(1);
    expect(mock.tg.openLink).toHaveBeenCalledWith('https://accounts.example.com/o/oauth2/auth?prompt=select_account');
    await waitFor(() => expect(getByText('Sign in')).toBeTruthy());
    await waitFor(() => expect(mock.tg.MainButton.setText).toHaveBeenCalledWith('Sign in'));

    // Both the inline Sign in button and MainButton open the pending sign-in link on a connected connector.
    fireEvent.click(getByText('Sign in'));
    expect(mock.tg.openLink).toHaveBeenCalledTimes(2);
    mock.pressMain();
    expect(mock.tg.openLink).toHaveBeenCalledTimes(3);

    // Returning from browser OAuth refreshes accounts and clears the Sign in banner.
    pendingAsks = '';
    accounts = ['owner@example.com', 'duq@example.com', 'work@example.com'];
    mock.emit('activated');
    await waitFor(() => expect(getByText('work@example.com')).toBeTruthy());
    await waitFor(() => expect(queryByText('Sign in')).toBeNull());

    // When outcome.asks is empty, "+ Add account" does not call openLink.
    nextAddAsks = '';
    fireEvent.click(getByText('+ Add account'));
    await waitFor(() => expect(connectCalls).toHaveLength(2));
    expect(mock.tg.openLink).toHaveBeenCalledTimes(3);

    // Disconnecting an individual account confirms first, then calls RemoveConnector with account and stays on the connector screen.
    mock.pushConfirm(false, true);
    fireEvent.click(getByLabelText('Disconnect duq@example.com'));
    expect(removeCalls).toEqual([]);
    expect(getByText('duq@example.com')).toBeTruthy();

    fireEvent.click(getByLabelText('Disconnect duq@example.com'));
    await waitFor(() => expect(removeCalls).toEqual([{ connector: 'gmail', account: 'duq@example.com' }]));
    await waitFor(() => expect(queryByText('duq@example.com')).toBeNull());
    expect(window.location.hash).toBe('#/connectors/gmail');
    expect(getByText('owner@example.com')).toBeTruthy();

    // Without Telegram WebApp (!tg fallback), disconnecting removes remaining accounts cleanly down to empty state.
    delete (window as { Telegram?: unknown }).Telegram;
    fireEvent.click(getByLabelText('Disconnect work@example.com'));
    await waitFor(() =>
      expect(removeCalls).toEqual([
        { connector: 'gmail', account: 'duq@example.com' },
        { connector: 'gmail', account: 'work@example.com' },
      ]),
    );
    fireEvent.click(getByLabelText('Disconnect owner@example.com'));
    await waitFor(() => expect(getByText('No accounts connected.')).toBeTruthy());

    // Non-provider connector (supportsAccounts: false) hides the Accounts section.
    const mock2 = setupTelegram();
    supportsAccounts = false;
    mock2.emit('activated');
    fireEvent.click(getByText('Refresh'));
    await waitFor(() => expect(queryByText('Accounts')).toBeNull());
    expect(queryByText('+ Add account')).toBeNull();

    // Removing the whole connector sends account: ''.
    mock2.pushConfirm(true);
    fireEvent.click(getByText('Remove'));
    await waitFor(() =>
      expect(removeCalls[removeCalls.length - 1]).toEqual({ connector: 'gmail', account: '' }),
    );
  });

  // Pipeline: Mini App renders engine subscription quota on Home and Engine screens and refreshes it
  it('renders engine subscription quota on Home and Engine screens and refreshes it', async () => {
    setupTelegram();
    const refreshCalls: boolean[] = [];
    let fiveHourFraction = 0.8;
    const nowPlus2h = new Date(Date.now() + 2 * 3600 * 1000 + 35 * 60 * 1000).toISOString();
    const nowPlus3d = new Date(Date.now() + 3 * 86400 * 1000 + 6 * 3600 * 1000).toISOString();

    const transport = createRouterTransport(({ service }) => {
      service(ClientService, {
        listConnectors: () => ({ connectors: [] }),
        listActivity: () => ({ items: [] }),
        getEngine: () => ({ current: 'antigravity', names: ['antigravity', 'claude', 'native'] }),
        getStatus: () => ({
          version: '0.6.0.0',
          engine: 'antigravity',
          engines: ['antigravity', 'claude', 'native'],
          models: [{ level: 'default', model: 'gemini-4-neon-high' }],
          channels: ['telegram'],
          nest: { connected: true, version: '07a64161' },
        }),
        getEngineQuota: (req) => {
          refreshCalls.push(req.refresh);
          return {
            engine: 'antigravity',
            supported: true,
            groups: [
              {
                name: 'Gemini Models',
                description: 'Gemini Neon, Carbon, Helium, Orchestrator',
                buckets: [
                  {
                    id: 'gemini-weekly',
                    name: 'Weekly Limit Remaining',
                    window: 'weekly',
                    remainingFraction: 0.86,
                    resetTime: nowPlus3d,
                  },
                  {
                    id: 'gemini-5h',
                    name: 'Five Hour Limit Remaining',
                    window: '5h',
                    remainingFraction: fiveHourFraction,
                    resetTime: nowPlus2h,
                  },
                ],
              },
              {
                name: 'Claude and GPT models',
                buckets: [
                  {
                    id: '3p-5h',
                    name: 'Five Hour Limit Remaining',
                    window: '5h',
                    remainingFraction: 0.18,
                  },
                ],
              },
            ],
          };
        },
      });
    });

    const { getByText, getByRole } = render(<App transport={transport} />);
    await waitFor(() => expect(getByText('Wk')).toBeTruthy());
    expect(getByText('86%')).toBeTruthy();
    expect(getByText('5h')).toBeTruthy();
    expect(getByText('80%')).toBeTruthy();

    fireEvent.click(getByText('antigravity'));
    await waitFor(() => expect(getByText('Subscription quota')).toBeTruthy());
    expect(getByText('Gemini Models')).toBeTruthy();
    expect(getByText('Claude and GPT models')).toBeTruthy();
    expect(getByText('86% left')).toBeTruthy();
    expect(getByText('80% left')).toBeTruthy();
    expect(getByText('18% left')).toBeTruthy();
    expect(getByRole('progressbar', { name: 'Gemini Models Five Hour Limit Remaining' }).getAttribute('aria-valuenow')).toBe('80');

    fiveHourFraction = 0.07;
    fireEvent.click(getByText('Refresh'));
    await waitFor(() => expect(getByText('7% left')).toBeTruthy());
    expect(refreshCalls).toContain(true);
    expect(clampQuotaPercent(Number.NaN)).toBe(0);
    expect(formatQuotaReset('2020-01-01T00:00:00Z', Date.parse('2020-01-02T00:00:00Z'))).toBe('resetting soon');
    expect(formatQuotaReset('2020-01-01T00:25:00Z', Date.parse('2020-01-01T00:00:00Z'))).toBe('resets in 25m');
  });
});
