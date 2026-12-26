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
    await fetch('action', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action }),
    });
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
        const card = document.createElement('div');
        card.className = 'history-item';
        const meta = document.createElement('div');
        meta.className = 'history-meta';
        meta.textContent = [item.channel || 'duq', item.role || ''].filter(Boolean).join(' · ');
        const body = document.createElement('div');
        body.textContent = item.text || item.summary || '';
        card.appendChild(meta);
        card.appendChild(body);
        historyList.appendChild(card);
      });
    } catch (_) {
      // Keep UI responsive offline.
    }
  }

  document.getElementById('duckBtn').addEventListener('click', () => {
    void postAction('toggle_expand').then(() => {
      if (pill.dataset.expanded === 'true') void loadHistory();
    }).catch(() => {});
  });
  document.getElementById('expandBtn').addEventListener('click', () => {
    void postAction('toggle_expand').then(() => {
      if (pill.dataset.expanded === 'true') void loadHistory();
    }).catch(() => {});
  });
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
