(() => {
  const pill = document.getElementById('pill');
  const nodeTitle = document.getElementById('nodeTitle');
  const phaseLabel = document.getElementById('phaseLabel');
  const subtitle = document.getElementById('subtitle');
  const bars = Array.from(document.querySelectorAll('#wave span'));
  const historyList = document.getElementById('historyList');
  const phaseNames = {
    idle: 'Ready',
    listening: 'Listening',
    thinking: 'Thinking',
    speaking: 'Speaking',
  };
  let curPhase = 'idle';
  let curExpanded = false;
  let curState = null;
  let historyItems = [];
  let loadedOnce = false;

  function shortTime(at) {
    if (!at) return '';
    const d = new Date(at);
    if (Number.isNaN(d.getTime())) return '';
    return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  }

  function isChatItem(item) {
    if (!item) return false;
    if (item.outcome === 'joined') return false;
    if (item.kind === 'message' || item.kind === 'talk' || item.kind === 'command') {
      return Boolean(item.input || item.answer || item.error);
    }
    return item.outcome === 'answered' && Boolean(item.answer);
  }

  function extractAttachments(raw) {
    let text = (raw || '').trim();
    const files = [];
    const tagRe = /^\[(file|audio|image|document|video):\s*([^\]]+)\]\s*/i;
    while (true) {
      const m = text.match(tagRe);
      if (!m) break;
      files.push({ kind: m[1].toLowerCase(), name: m[2].trim() });
      text = text.slice(m[0].length);
    }
    return { files, text };
  }

  function appendInline(parent, text) {
    const tokenRe = /(`[^`\n]+`|\*\*[^*\n]+\*\*)/g;
    let last = 0;
    let m;
    while ((m = tokenRe.exec(text)) !== null) {
      if (m.index > last) {
        parent.appendChild(document.createTextNode(text.slice(last, m.index)));
      }
      const tok = m[0];
      if (tok.startsWith('`')) {
        const code = document.createElement('code');
        code.className = 'chat-code';
        code.textContent = tok.slice(1, -1);
        parent.appendChild(code);
      } else {
        const strong = document.createElement('strong');
        strong.textContent = tok.slice(2, -2);
        parent.appendChild(strong);
      }
      last = tokenRe.lastIndex;
    }
    if (last < text.length) {
      parent.appendChild(document.createTextNode(text.slice(last)));
    }
  }

  function appendFormattedText(container, raw) {
    const parts = raw.split(/(```[\s\S]*?```)/g);
    parts.forEach((part) => {
      if (!part) return;
      if (part.startsWith('```') && part.endsWith('```')) {
        const pre = document.createElement('pre');
        pre.className = 'chat-pre';
        const inner = part.slice(3, -3).replace(/^[a-zA-Z0-9_-]+\n/, '');
        pre.textContent = inner.trim();
        container.appendChild(pre);
        return;
      }
      const lines = part.split('\n');
      lines.forEach((line, idx) => {
        if (idx > 0) container.appendChild(document.createElement('br'));
        appendInline(container, line);
      });
    });
  }

  function makeMicIcon() {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('width', '10');
    svg.setAttribute('height', '10');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('fill', 'none');
    svg.setAttribute('stroke', 'currentColor');
    svg.setAttribute('stroke-width', '2');
    svg.setAttribute('stroke-linecap', 'round');
    svg.setAttribute('stroke-linejoin', 'round');
    const rect = document.createElementNS('http://www.w3.org/2000/svg', 'rect');
    rect.setAttribute('x', '9');
    rect.setAttribute('y', '2');
    rect.setAttribute('width', '6');
    rect.setAttribute('height', '12');
    rect.setAttribute('rx', '3');
    const path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    path.setAttribute('d', 'M5 10a7 7 0 0 0 14 0');
    svg.appendChild(rect);
    svg.appendChild(path);
    return svg;
  }

  function makeBubbleRow(role, text, metaText, opts = {}) {
    const row = document.createElement('div');
    row.className = `msg-row msg-${role}${opts.isError ? ' msg-err' : ''}${opts.isLive ? ' msg-live' : ''}`;

    const bubble = document.createElement('div');
    bubble.className = 'msg-bubble';

    if (opts.files && opts.files.length > 0) {
      const chips = document.createElement('div');
      chips.className = 'file-chips';
      opts.files.forEach((f) => {
        const chip = document.createElement('span');
        chip.className = 'file-chip';
        chip.textContent = `${f.kind}: ${f.name}`;
        chips.appendChild(chip);
      });
      bubble.appendChild(chips);
    }

    if (opts.thinking) {
      const wrap = document.createElement('div');
      wrap.className = 'typing-row';
      const dots = document.createElement('span');
      dots.className = 'typing-dots';
      dots.appendChild(document.createElement('span'));
      dots.appendChild(document.createElement('span'));
      dots.appendChild(document.createElement('span'));
      wrap.appendChild(dots);
      if (text) {
        const label = document.createElement('span');
        label.textContent = text;
        wrap.appendChild(label);
      }
      bubble.appendChild(wrap);
    } else if (text) {
      appendFormattedText(bubble, text);
    }

    row.appendChild(bubble);

    if (metaText || opts.isVoice) {
      const meta = document.createElement('div');
      meta.className = 'msg-meta';
      if (opts.isVoice) meta.appendChild(makeMicIcon());
      if (metaText) {
        const span = document.createElement('span');
        span.textContent = metaText;
        meta.appendChild(span);
      }
      row.appendChild(meta);
    }
    return row;
  }

  function renderChat() {
    if (!curExpanded) return;
    historyList.innerHTML = '';
    const chrono = [...historyItems].filter(isChatItem).reverse();
    const hasLive = curPhase !== 'idle' && curState && (curState.userText || curState.agentText || curState.statusText || curPhase === 'thinking');

    if (chrono.length === 0 && !hasLive) {
      const empty = document.createElement('div');
      empty.className = 'chat-empty';
      empty.textContent = 'No messages yet. Say "Hey Duq" or send a message in Telegram.';
      historyList.appendChild(empty);
      return;
    }

    chrono.forEach((item) => {
      const time = shortTime(item.at);
      const isVoice = item.modality === 'voice' || item.kind === 'talk';
      const rawInput = (item.kind === 'message' || item.kind === 'talk' || item.kind === 'command') ? (item.input || '') : '';
      if (rawInput) {
        const parsed = extractAttachments(rawInput);
        const channel = item.channel || (isVoice ? 'Voice' : '');
        const meta = [channel, time].filter(Boolean).join(' · ');
        historyList.appendChild(makeBubbleRow('user', parsed.text, meta, { files: parsed.files, isVoice }));
      }
      if (item.answer) {
        const meta = ['Duq', time].filter(Boolean).join(' · ');
        historyList.appendChild(makeBubbleRow('duq', item.answer, meta));
      } else if (item.error) {
        const meta = ['Duq', time].filter(Boolean).join(' · ');
        historyList.appendChild(makeBubbleRow('duq', item.error, meta, { isError: true }));
      }
    });

    if (hasLive) {
      if (curState.userText) {
        const liveMeta = [curState.nodeTitle || curState.nodeName || 'Voice', 'now'].filter(Boolean).join(' · ');
        historyList.appendChild(makeBubbleRow('user', curState.userText, liveMeta, { isVoice: true, isLive: true }));
      }
      if (curPhase === 'thinking') {
        historyList.appendChild(makeBubbleRow('duq', curState.statusText || 'Thinking…', 'Duq', { thinking: true, isLive: true }));
      } else if (curPhase === 'speaking' && curState.agentText) {
        historyList.appendChild(makeBubbleRow('duq', curState.agentText, 'Duq · speaking', { isLive: true }));
      }
    }

    historyList.scrollTop = historyList.scrollHeight;
  }

  function renderState(s) {
    if (!s) return;
    const prevPhase = curPhase;
    const wasExpanded = curExpanded;
    curState = s;
    curPhase = s.phase || 'idle';
    curExpanded = Boolean(s.expanded);

    pill.dataset.phase = curPhase;
    pill.dataset.muted = String(Boolean(s.muted));
    pill.dataset.expanded = String(curExpanded);
    nodeTitle.textContent = s.nodeTitle || s.nodeName || 'Duq';
    phaseLabel.textContent = s.muted ? 'Muted' : (phaseNames[curPhase] || 'Ready');

    const line = s.agentText || s.statusText || s.userText || 'Say "Hey Duq" or click Talk';
    subtitle.textContent = line;

    const lvl = Math.max(0.08, Math.min(1, Number(s.level) || 0));
    bars.forEach((bar, i) => {
      const k = 0.55 + ((i % 3) * 0.22);
      const h = (curPhase === 'listening' || curPhase === 'speaking') ? Math.round(3 + lvl * 9 * k) : 3;
      bar.style.height = h + 'px';
    });

    if (curExpanded && (!loadedOnce || (!wasExpanded && curExpanded) || (prevPhase !== 'idle' && curPhase === 'idle'))) {
      void loadHistory();
      return;
    }
    if (curExpanded) {
      renderChat();
    }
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

  async function loadHistory() {
    try {
      const res = await fetch('history');
      const data = await res.json();
      historyItems = Array.isArray(data.items) ? data.items : [];
      loadedOnce = true;
      renderChat();
    } catch (_) {
      // Keep UI responsive offline.
    }
  }

  function onToggleExpand() {
    void postAction('toggle_expand').then((st) => {
      if (st && st.expanded) void loadHistory();
    }).catch(() => {});
  }

  const hudBar = document.querySelector('.hud-bar');
  let dragState = null;
  let suppressClick = false;
  let dragRAF = 0;
  let dragInFlight = false;
  let pendingDrag = null;

  function sendDrag(action, x, y) {
    return fetch('action', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action, x: Math.round(x), y: Math.round(y) }),
    });
  }

  function flushDrag() {
    dragRAF = 0;
    if (dragInFlight || !pendingDrag) return;
    const pt = pendingDrag;
    pendingDrag = null;
    dragInFlight = true;
    void sendDrag('drag_move', pt.x, pt.y)
      .catch(() => {})
      .finally(() => {
        dragInFlight = false;
        if (pendingDrag && !dragRAF) {
          dragRAF = window.requestAnimationFrame(flushDrag);
        }
      });
  }

  hudBar.addEventListener('pointerdown', (e) => {
    if (e.button !== 0 || e.target.closest('.hud-actions')) return;
    dragState = {
      id: e.pointerId,
      sx: e.screenX,
      sy: e.screenY,
      active: false,
    };
  });

  hudBar.addEventListener('pointermove', (e) => {
    if (!dragState || e.pointerId !== dragState.id) return;
    const dx = e.screenX - dragState.sx;
    const dy = e.screenY - dragState.sy;
    if (!dragState.active) {
      if (Math.hypot(dx, dy) < 4) return;
      dragState.active = true;
      suppressClick = true;
      pill.dataset.dragging = 'true';
      hudBar.setPointerCapture(e.pointerId);
      void sendDrag('drag_start', dragState.sx, dragState.sy).catch(() => {});
    }
    pendingDrag = { x: e.screenX, y: e.screenY };
    if (!dragRAF) {
      dragRAF = window.requestAnimationFrame(flushDrag);
    }
  });

  function endDrag(e) {
    if (!dragState || e.pointerId !== dragState.id) return;
    const wasActive = dragState.active;
    dragState = null;
    pendingDrag = null;
    pill.dataset.dragging = 'false';
    if (wasActive && hudBar.hasPointerCapture(e.pointerId)) {
      hudBar.releasePointerCapture(e.pointerId);
    }
  }

  hudBar.addEventListener('pointerup', endDrag);
  hudBar.addEventListener('pointercancel', endDrag);

  document.getElementById('duckBtn').addEventListener('click', () => {
    if (suppressClick) {
      suppressClick = false;
      return;
    }
    onToggleExpand();
  });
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
