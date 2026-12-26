(() => {
  const pill = document.getElementById('pill');
  const nodeTitle = document.getElementById('nodeTitle');
  const phaseLabel = document.getElementById('phaseLabel');
  const subtitle = document.getElementById('subtitle');
  const bars = Array.from(document.querySelectorAll('#wave span'));
  const historyList = document.getElementById('historyList');
  const phaseNames = {
    idle: 'Готов',
    listening: 'Слушаю',
    thinking: 'Думаю',
    speaking: 'Говорю',
  };
  let curPhase = 'idle';

  function renderState(s) {
    if (!s) return;
    curPhase = s.phase || 'idle';
    pill.dataset.phase = curPhase;
    pill.dataset.muted = String(Boolean(s.muted));
    pill.dataset.expanded = String(Boolean(s.expanded));
    nodeTitle.textContent = s.nodeTitle || s.nodeName || 'Duq';
    phaseLabel.textContent = s.muted ? 'Без звука' : (phaseNames[curPhase] || 'Готов');

    const line = s.agentText || s.statusText || s.userText || 'Скажите «Эй, Дак» или нажмите микрофон';
    subtitle.textContent = line;

    const lvl = Math.max(0.08, Math.min(1, Number(s.level) || 0));
    bars.forEach((bar, i) => {
      const k = 0.55 + ((i % 3) * 0.22);
      const h = (curPhase === 'listening' || curPhase === 'speaking') ? Math.round(4 + lvl * 10 * k) : 4;
      bar.style.height = h + 'px';
    });
  }

  async function postAction(action) {
    const res = await fetch('action', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action }),
    });
    if (!res.ok) return null;
    const st = await res.json();
    renderState(st);
    return st;
  }

  function shortTime(at) {
    if (!at) return '';
    const d = new Date(at);
    if (Number.isNaN(d.getTime())) return '';
    return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  }

  function formatInput(kind, input) {
    const raw = (input || '').trim();
    if (kind !== 'signal' || !raw.startsWith('{')) return raw;
    try {
      const parsed = JSON.parse(raw);
      if (!Array.isArray(parsed.items)) return raw;
      if (parsed.items.length === 0) return 'Нет обновлений';
      const first = parsed.items[0] || {};
      const head = [first.project, first.author].filter(Boolean).join(' · ');
      if (first.body) return head ? `${head}: ${first.body}` : first.body;
      return `${parsed.items.length} событий`;
    } catch (_) {
      return raw;
    }
  }

  function renderHistoryItem(item) {
    const card = document.createElement('div');
    card.className = 'history-item';

    const meta = document.createElement('div');
    meta.className = 'history-meta';
    meta.textContent = [
      item.kind || item.channel || 'turn',
      item.outcome || item.role || '',
      shortTime(item.at),
    ].filter(Boolean).join(' · ');
    card.appendChild(meta);

    const inputText = formatInput(item.kind, item.input || item.text || item.summary || '');
    if (inputText) {
      const req = document.createElement('div');
      req.className = 'history-input';
      req.textContent = inputText;
      card.appendChild(req);
    }

    if (item.answer) {
      const ans = document.createElement('div');
      ans.className = 'history-answer';
      ans.textContent = item.answer;
      card.appendChild(ans);
    }
    if (item.error) {
      const err = document.createElement('div');
      err.className = 'history-error';
      err.textContent = item.error;
      card.appendChild(err);
    }
    return card;
  }

  async function loadHistory() {
    try {
      const res = await fetch('history');
      const data = await res.json();
      const items = Array.isArray(data.items) ? data.items : [];
      historyList.innerHTML = '';
      if (items.length === 0) {
        const empty = document.createElement('div');
        empty.className = 'history-item';
        empty.textContent = 'История пока пуста';
        historyList.appendChild(empty);
        return;
      }
      items.slice(0, 25).forEach((item) => {
        historyList.appendChild(renderHistoryItem(item));
      });
    } catch (_) {
      // Keep UI responsive offline.
    }
  }

  function onToggleExpand() {
    void postAction('toggle_expand').then((st) => {
      if (st && st.expanded) void loadHistory();
    }).catch(() => {});
  }

  document.getElementById('duckBtn').addEventListener('click', onToggleExpand);
  document.getElementById('expandBtn').addEventListener('click', onToggleExpand);
  document.getElementById('pttBtn').addEventListener('click', () => {
    void postAction(curPhase === 'listening' ? 'stop_listen' : 'push_to_talk').catch(() => {});
  });
  document.getElementById('muteBtn').addEventListener('click', () => { void postAction('toggle_mute').catch(() => {}); });
  document.getElementById('hideBtn').addEventListener('click', () => { void postAction('hide').catch(() => {}); });
  document.getElementById('refreshBtn').addEventListener('click', () => { void loadHistory(); });

  void fetch('state').then((r) => r.json()).then(renderState).catch(() => {});
  const es = new EventSource('events');
  es.onmessage = (ev) => {
    try { renderState(JSON.parse(ev.data)); } catch (_) {}
  };
})();
