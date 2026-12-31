(() => {
  const pill = document.getElementById('pill');
  const nodeTitle = document.getElementById('nodeTitle');
  const phaseLabel = document.getElementById('phaseLabel');
  const subtitle = document.getElementById('subtitle');
  const bars = Array.from(document.querySelectorAll('#wave span'));
  const historyList = document.getElementById('historyList');
  const drawer = document.getElementById('drawer');
  const composeForm = document.getElementById('composeForm');
  const chatInput = document.getElementById('chatInput');
  const attachBtn = document.getElementById('attachBtn');
  const fileInput = document.getElementById('fileInput');
  const sendBtn = document.getElementById('sendBtn');
  const composeFiles = document.getElementById('composeFiles');
  const composeErr = document.getElementById('composeErr');
  const actBar = document.getElementById('actBar');
  const actDomainTag = document.getElementById('actDomainTag');
  const actStepLabel = document.getElementById('actStepLabel');
  const actTargetBadge = document.getElementById('actTargetBadge');
  const stopActBtn = document.getElementById('stopActBtn');
  const phaseNames = {
    idle: 'Ready',
    ringing: 'Incoming call',
    listening: 'Listening',
    thinking: 'Thinking',
    speaking: 'Speaking',
  };
  let curPhase = 'idle';
  let curCallActive = false;
  let callStartedAt = 0;
  let callTimer = 0;
  let curExpanded = false;
  let curState = null;
  let historyItems = [];
  let ws = null;
  let wsConnected = false;
  let stagedFiles = [];
  let sending = false;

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
      return Boolean(item.input || item.answer || item.error || (Array.isArray(item.media) && item.media.length > 0));
    }
    return item.outcome === 'answered' && Boolean(item.answer || (Array.isArray(item.media) && item.media.length > 0));
  }

  const MEDIA_TAG_KINDS = new Set(['file', 'audio', 'image', 'document', 'video']);

  function parseLeadingMediaTag(text) {
    if (!text.startsWith('[')) return null;
    const end = text.indexOf(']');
    if (end < 0) return null;
    const inner = text.slice(1, end).trim();
    if (inner.toLowerCase() === 'photo') {
      return { kind: 'photo', name: 'photo.jpg', rest: text.slice(end + 1).trimStart() };
    }
    const colon = inner.indexOf(':');
    if (colon <= 0) return null;
    const kind = inner.slice(0, colon).trim().toLowerCase();
    const name = inner.slice(colon + 1).trim();
    if (!MEDIA_TAG_KINDS.has(kind) || !name) return null;
    return { kind, name, rest: text.slice(end + 1).trimStart() };
  }

  function extractAttachments(raw, hasMedia) {
    let text = (raw || '').trim();
    const files = [];
    while (true) {
      const parsed = parseLeadingMediaTag(text);
      if (!parsed) break;
      if (!hasMedia) files.push({ kind: parsed.kind, name: parsed.name });
      text = parsed.rest;
    }
    return { files, text };
  }

  function appendInlineCodeNodes(parent, text) {
    const codeRe = /`([^`\n]+)`/g;
    let last = 0;
    let m;
    while ((m = codeRe.exec(text)) !== null) {
      if (m.index > last) {
        parent.appendChild(document.createTextNode(text.slice(last, m.index)));
      }
      const code = document.createElement('code');
      code.className = 'chat-code';
      code.textContent = m[1];
      parent.appendChild(code);
      last = codeRe.lastIndex;
    }
    if (last < text.length) {
      parent.appendChild(document.createTextNode(text.slice(last)));
    }
  }

  function appendInline(parent, text) {
    const tokenRe = /(\*\*`([^`\n]+)`\*\*|`([^`\n]+)`|\*\*((?:`[^`\n]+`|[^*\n])+)\*\*)/g;
    let last = 0;
    let m;
    while ((m = tokenRe.exec(text)) !== null) {
      if (m.index > last) {
        parent.appendChild(document.createTextNode(text.slice(last, m.index)));
      }
      if (m[2] !== undefined) {
        const strong = document.createElement('strong');
        const code = document.createElement('code');
        code.className = 'chat-code';
        code.textContent = m[2];
        strong.appendChild(code);
        parent.appendChild(strong);
      } else if (m[3] !== undefined) {
        const code = document.createElement('code');
        code.className = 'chat-code';
        code.textContent = m[3];
        parent.appendChild(code);
      } else {
        const strong = document.createElement('strong');
        appendInlineCodeNodes(strong, m[4]);
        parent.appendChild(strong);
      }
      last = tokenRe.lastIndex;
    }
    if (last < text.length) {
      parent.appendChild(document.createTextNode(text.slice(last)));
    }
  }

  function appendProseLines(container, chunk) {
    if (!chunk) return;
    const lines = chunk.split('\n');
    lines.forEach((line, idx) => {
      if (idx > 0) container.appendChild(document.createElement('br'));
      appendInline(container, line);
    });
  }

  function appendFormattedText(container, raw) {
    const src = String(raw || '');
    const openRe = /(`{3,})(?:[a-zA-Z0-9_.-]*[ \t]*(?:\r?\n|$))?/g;
    let pos = 0;
    while (pos < src.length) {
      openRe.lastIndex = pos;
      const openMatch = openRe.exec(src);
      if (!openMatch) {
        appendProseLines(container, src.slice(pos));
        break;
      }
      if (openMatch.index > pos) {
        appendProseLines(container, src.slice(pos, openMatch.index));
      }
      const fenceLen = openMatch[1].length;
      const bodyStart = openMatch.index + openMatch[0].length;
      const closeRe = new RegExp('`{' + fenceLen + ',}', 'g');
      closeRe.lastIndex = bodyStart;
      const closeMatch = closeRe.exec(src);
      const bodyEnd = closeMatch ? closeMatch.index : src.length;
      const pre = document.createElement('pre');
      pre.className = 'chat-pre';
      pre.textContent = src.slice(bodyStart, bodyEnd).trim();
      container.appendChild(pre);
      pos = closeMatch ? closeMatch.index + closeMatch[0].length : src.length;
    }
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

    if (opts.media && opts.media.length > 0) {
      const wrap = document.createElement('div');
      wrap.className = 'chat-media-list';
      opts.media.forEach((m) => {
        const src = `media?turn=${encodeURIComponent(opts.turn)}&index=${encodeURIComponent(m.index ?? 0)}`;
        const mime = (m.mimeType || '').toLowerCase();
        if (mime.startsWith('image/')) {
          const img = document.createElement('img');
          img.className = 'chat-media-img';
          img.src = src;
          img.alt = m.name || 'image';
          img.loading = 'lazy';
          img.addEventListener('click', () => window.open(src, '_blank', 'noopener'));
          wrap.appendChild(img);
        } else if (mime.startsWith('video/')) {
          const vid = document.createElement('video');
          vid.className = 'chat-media-video';
          vid.src = src;
          vid.controls = true;
          vid.preload = 'metadata';
          wrap.appendChild(vid);
        } else if (mime.startsWith('audio/')) {
          const aud = document.createElement('audio');
          aud.className = 'chat-media-audio';
          aud.src = src;
          aud.controls = true;
          aud.preload = 'metadata';
          wrap.appendChild(aud);
        } else {
          const link = document.createElement('a');
          link.className = 'file-chip';
          link.href = src;
          link.download = m.name || 'attachment';
          link.textContent = m.name || 'attachment';
          wrap.appendChild(link);
        }
      });
      bubble.appendChild(wrap);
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
      const allMedia = Array.isArray(item.media) ? item.media : [];
      const userMedia = allMedia.filter((m) => m.role !== 'assistant');
      const duqMedia = allMedia.filter((m) => m.role === 'assistant');
      const rawInput = (item.kind === 'message' || item.kind === 'talk' || item.kind === 'command') ? (item.input || '') : '';
      if (rawInput || userMedia.length > 0) {
        const parsed = extractAttachments(rawInput, userMedia.length > 0);
        const channel = item.channel || (isVoice ? 'Voice' : '');
        const meta = [channel, time].filter(Boolean).join(' · ');
        historyList.appendChild(makeBubbleRow('user', parsed.text, meta, {
          turn: item.turn,
          files: parsed.files,
          media: userMedia,
          isVoice,
        }));
      }
      if (item.answer || duqMedia.length > 0) {
        const meta = ['Duq', time].filter(Boolean).join(' · ');
        historyList.appendChild(makeBubbleRow('duq', item.answer || '', meta, { turn: item.turn, media: duqMedia }));
      } else if (item.error) {
        const meta = ['Duq', time].filter(Boolean).join(' · ');
        historyList.appendChild(makeBubbleRow('duq', item.error, meta, { isError: true }));
      }
    });

    const lastItem = chrono[chrono.length - 1];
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
    } else if (lastItem && lastItem.outcome === 'open' && !lastItem.answer && !lastItem.error) {
      historyList.appendChild(makeBubbleRow('duq', '', 'Duq', { thinking: true, isLive: true }));
    }

    historyList.scrollTop = historyList.scrollHeight;
  }

  function formatCallDuration(ms) {
    const totalSec = Math.max(0, Math.floor(ms / 1000));
    const mins = Math.floor(totalSec / 60);
    const secs = totalSec % 60;
    return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`;
  }

  function hasOpenTextTurn() {
    if (sending) return true;
    for (const item of historyItems) {
      if (!item || item.outcome === 'joined') continue;
      return item.outcome === 'open' && !item.answer && !item.error;
    }
    return false;
  }

  function resolveActState(s) {
    const actStep = typeof s?.actStep === 'string' ? s.actStep.trim() : '';
    if (!actStep) return 'idle';
    if (s.actState === 'interrupted' || s.actState === 'done' || s.actState === 'working' || s.actState === 'paused') {
      return s.actState;
    }
    return 'active';
  }

  function renderBadge() {
    const online = wsConnected && (!curState || curState.connected !== false);
    pill.dataset.ws = online ? 'online' : 'offline';
    if (!online) {
      phaseLabel.textContent = 'Offline';
      return;
    }
    const actState = resolveActState(curState);
    if (actState === 'interrupted') {
      phaseLabel.textContent = 'Takeover';
      return;
    }
    if (actState === 'paused') {
      phaseLabel.textContent = 'Paused';
      return;
    }
    if (curPhase === 'ringing') {
      phaseLabel.textContent = phaseNames.ringing;
      return;
    }
    if ((actState === 'active' || actState === 'working') && curPhase !== 'listening' && curPhase !== 'speaking') {
      const label = actState === 'working' ? 'Working' : 'Acting';
      phaseLabel.textContent = curCallActive
        ? `${label} · ${formatCallDuration(Date.now() - callStartedAt)}`
        : label;
      return;
    }
    if (actState === 'done' && curPhase === 'idle' && !curCallActive) {
      phaseLabel.textContent = 'Done';
      return;
    }
    if (curState && curState.muted) {
      phaseLabel.textContent = 'Muted';
      return;
    }
    if (curCallActive && curPhase !== 'ringing') {
      const base = curPhase === 'idle' ? 'In call' : (phaseNames[curPhase] || 'In call');
      phaseLabel.textContent = `${base} · ${formatCallDuration(Date.now() - callStartedAt)}`;
      return;
    }
    if (curPhase === 'idle' && hasOpenTextTurn()) {
      phaseLabel.textContent = 'Thinking';
      return;
    }
    phaseLabel.textContent = phaseNames[curPhase] || 'Ready';
  }

  function formatActTarget(t) {
    if (!t || typeof t !== 'object') return '';
    const x = Math.round(Number(t.x) || 0);
    const y = Math.round(Number(t.y) || 0);
    const w = Math.round(Number(t.w) || 0);
    const h = Math.round(Number(t.h) || 0);
    return (w > 0 && h > 0) ? `${x},${y} · ${w}×${h}` : `${x},${y}`;
  }

  function renderActBar(s) {
    const actStep = typeof s.actStep === 'string' ? s.actStep.trim() : '';
    const acting = actStep.length > 0;
    const actState = resolveActState(s);
    const rawDomain = typeof s.actDomain === 'string' ? s.actDomain.trim().toUpperCase() : '';
    const domain = rawDomain || 'SCREEN';
    pill.dataset.acting = String(acting);
    pill.dataset.actState = actState;
    actBar.hidden = !acting;
    if (actDomainTag) {
      const tagByState = {
        interrupted: `${domain} · PAUSED`,
        paused: `${domain} · PAUSED`,
        working: `${domain} · WORKING`,
        done: `${domain} · DONE`,
      };
      actDomainTag.textContent = tagByState[actState] || `${domain} · ACTIVE`;
    }
    actStepLabel.textContent = actStep;
    const targetText = (acting && actState === 'active' && s.actTarget) ? formatActTarget(s.actTarget) : '';
    actTargetBadge.textContent = targetText;
    actTargetBadge.hidden = !targetText;
    stopActBtn.hidden = !(actState === 'active' || actState === 'working' || actState === 'paused');
  }

  function resolveSubtitle(s) {
    if (curPhase === 'ringing') {
      return s.statusText || s.agentText || 'Incoming call';
    }
    const actStep = typeof s.actStep === 'string' ? s.actStep.trim() : '';
    const actState = resolveActState(s);
    if (actState === 'interrupted') {
      return actStep;
    }
    if (curPhase === 'listening') {
      return s.userText || s.statusText || 'Listening…';
    }
    if (actStep && curPhase !== 'listening' && curPhase !== 'speaking') {
      return actStep;
    }
    if (curPhase === 'idle' && hasOpenTextTurn()) {
      return s.statusText || 'Working on your request…';
    }
    const fallback = (curCallActive && curPhase !== 'ringing') ? 'On a call with Duq' : 'Say "Hey Duq" or click Talk';
    return s.agentText || s.statusText || s.userText || actStep || fallback;
  }

  function syncEffectivePhase() {
    pill.dataset.phase = (curPhase === 'idle' && hasOpenTextTurn()) ? 'thinking' : curPhase;
  }

  function renderState(s) {
    if (!s) return;
    const wasExpanded = curExpanded;
    curState = s;
    curPhase = s.phase || 'idle';
    curExpanded = Boolean(s.expanded);

    const nextCall = Boolean(s.callActive);
    if (nextCall && !curCallActive) {
      callStartedAt = Date.now();
      if (callTimer) window.clearInterval(callTimer);
      callTimer = window.setInterval(renderBadge, 1000);
    } else if (!nextCall && curCallActive) {
      if (callTimer) {
        window.clearInterval(callTimer);
        callTimer = 0;
      }
      callStartedAt = 0;
    }
    curCallActive = nextCall;

    syncEffectivePhase();
    pill.dataset.call = String(curCallActive);
    pill.dataset.muted = String(Boolean(s.muted));
    pill.dataset.expanded = String(curExpanded);
    renderActBar(s);

    nodeTitle.textContent = 'Duq';
    renderBadge();
    subtitle.textContent = resolveSubtitle(s);

    const lvl = Math.max(0.08, Math.min(1, Number(s.level) || 0));
    bars.forEach((bar, i) => {
      const k = 0.55 + ((i % 3) * 0.22);
      const h = (curPhase === 'listening' || curPhase === 'speaking') ? Math.round(3 + lvl * 9 * k) : 3;
      bar.style.height = h + 'px';
    });

    if (curExpanded) {
      renderChat();
      if (!wasExpanded) {
        window.requestAnimationFrame(() => chatInput.focus());
      }
    }
  }

  function sendCommand(payload) {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(payload));
      return;
    }
    void fetch('action', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    }).catch(() => {});
  }

  function stopScreenAct() {
    sendCommand({ action: 'stop_act' });
  }

  function connectWS() {
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const url = `${proto}//${window.location.host}${window.location.pathname}ws`;
    const sock = new WebSocket(url);
    ws = sock;
    sock.onopen = () => {
      wsConnected = true;
      renderBadge();
    };
    sock.onmessage = (ev) => {
      try {
        const msg = JSON.parse(ev.data);
        if (msg.type === 'state' && msg.state) {
          renderState(msg.state);
        } else if (msg.type === 'history') {
          historyItems = Array.isArray(msg.items) ? msg.items : [];
          syncEffectivePhase();
          renderBadge();
          if (curState) subtitle.textContent = resolveSubtitle(curState);
          renderChat();
        }
      } catch (_) {}
    };
    sock.onclose = () => {
      if (ws === sock) {
        wsConnected = false;
        renderBadge();
        window.setTimeout(connectWS, 1500);
      }
    };
    sock.onerror = () => {
      sock.close();
    };
  }

  const hudBar = document.querySelector('.hud-bar');
  let dragState = null;
  let suppressClick = false;
  let dragRAF = 0;
  let pendingDrag = null;

  function flushDrag() {
    dragRAF = 0;
    if (!pendingDrag) return;
    const pt = pendingDrag;
    pendingDrag = null;
    sendCommand({ action: 'drag_move', x: Math.round(pt.x), y: Math.round(pt.y) });
  }

  function startDrag(e) {
    if (e.button !== 0 || e.target.closest('.hud-actions, .stop-act-btn')) return;
    dragState = {
      cx: e.clientX,
      cy: e.clientY,
      sx: e.screenX,
      sy: e.screenY,
      active: false,
    };
  }

  hudBar.addEventListener('mousedown', startDrag);
  actBar.addEventListener('mousedown', startDrag);

  window.addEventListener('mousemove', (e) => {
    if (!dragState) return;
    const dx = e.clientX - dragState.cx;
    const dy = e.clientY - dragState.cy;
    if (!dragState.active) {
      if (Math.hypot(dx, dy) < 4) return;
      dragState.active = true;
      suppressClick = true;
      pill.dataset.dragging = 'true';
      sendCommand({ action: 'drag_start', x: Math.round(dragState.sx), y: Math.round(dragState.sy) });
    }
    pendingDrag = { x: e.screenX, y: e.screenY };
    if (!dragRAF) {
      dragRAF = window.requestAnimationFrame(flushDrag);
    }
  });

  function endDrag() {
    if (!dragState) return;
    dragState = null;
    pendingDrag = null;
    pill.dataset.dragging = 'false';
  }

  window.addEventListener('mouseup', endDrag);
  window.addEventListener('blur', endDrag);

  document.getElementById('duckBtn').addEventListener('click', () => {
    if (suppressClick) {
      suppressClick = false;
      return;
    }
    sendCommand({ action: 'toggle_expand' });
  });
  document.getElementById('expandBtn').addEventListener('click', () => {
    sendCommand({ action: 'toggle_expand' });
  });
  document.getElementById('acceptBtn').addEventListener('click', () => {
    sendCommand({ action: 'accept_call' });
  });
  document.getElementById('declineBtn').addEventListener('click', () => {
    sendCommand({ action: 'decline_call' });
  });
  document.getElementById('hangupBtn').addEventListener('click', () => {
    sendCommand({ action: 'stop_listen' });
  });
  document.getElementById('pttBtn').addEventListener('click', () => {
    sendCommand({ action: (curCallActive || curPhase === 'listening') ? 'stop_listen' : 'push_to_talk' });
  });
  document.getElementById('muteBtn').addEventListener('click', () => {
    sendCommand({ action: 'toggle_mute' });
  });
  function setComposeError(msg) {
    composeErr.textContent = msg || '';
    composeErr.hidden = !msg;
  }

  function updateSendState() {
    const hasContent = Boolean(chatInput.value.trim() || stagedFiles.length > 0);
    sendBtn.disabled = sending || !hasContent;
  }

  function resizeInput() {
    chatInput.style.height = 'auto';
    chatInput.style.height = Math.min(76, Math.max(28, chatInput.scrollHeight)) + 'px';
  }

  function renderStagedFiles() {
    composeFiles.innerHTML = '';
    composeFiles.hidden = stagedFiles.length === 0;
    stagedFiles.forEach((file, idx) => {
      const chip = document.createElement('div');
      chip.className = 'compose-chip';
      if (file.type && file.type.startsWith('image/')) {
        const img = document.createElement('img');
        img.className = 'compose-thumb';
        const url = URL.createObjectURL(file);
        img.src = url;
        img.onload = () => URL.revokeObjectURL(url);
        chip.appendChild(img);
      }
      const name = document.createElement('span');
      name.className = 'compose-name';
      name.textContent = file.name || 'attachment';
      chip.appendChild(name);
      const rm = document.createElement('button');
      rm.type = 'button';
      rm.className = 'compose-rm';
      rm.textContent = '×';
      rm.setAttribute('aria-label', 'Remove attachment');
      rm.addEventListener('click', () => {
        stagedFiles.splice(idx, 1);
        renderStagedFiles();
        updateSendState();
      });
      chip.appendChild(rm);
      composeFiles.appendChild(chip);
    });
    updateSendState();
  }

  function addFiles(list) {
    if (!list || list.length === 0) return;
    setComposeError('');
    for (const f of list) {
      if (stagedFiles.length >= 10) break;
      stagedFiles.push(f);
    }
    renderStagedFiles();
  }

  async function submitCompose(e) {
    if (e) e.preventDefault();
    const text = chatInput.value.trim();
    if (sending || (!text && stagedFiles.length === 0)) return;
    sending = true;
    setComposeError('');
    updateSendState();
    syncEffectivePhase();
    renderBadge();
    if (curState) subtitle.textContent = resolveSubtitle(curState);
    const fd = new FormData();
    fd.append('text', text);
    stagedFiles.forEach((f) => fd.append('file', f, f.name || 'attachment'));
    try {
      const resp = await fetch('send', { method: 'POST', body: fd });
      if (!resp.ok) {
        let msg = `Send failed (${resp.status})`;
        try {
          const data = await resp.json();
          if (data && data.error) msg = data.error;
        } catch (_) {}
        setComposeError(msg);
        return;
      }
      chatInput.value = '';
      resizeInput();
      stagedFiles = [];
      renderStagedFiles();
      chatInput.focus();
    } catch (_) {
      setComposeError('Unable to reach Duq');
    } finally {
      sending = false;
      updateSendState();
      syncEffectivePhase();
      renderBadge();
      if (curState) subtitle.textContent = resolveSubtitle(curState);
    }
  }

  attachBtn.addEventListener('click', () => fileInput.click());
  fileInput.addEventListener('change', () => {
    addFiles(fileInput.files);
    fileInput.value = '';
  });
  chatInput.addEventListener('input', () => {
    setComposeError('');
    resizeInput();
    updateSendState();
  });
  chatInput.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      void submitCompose();
    } else if (e.key === 'Escape') {
      setComposeError('');
      chatInput.blur();
    }
  });
  composeForm.addEventListener('submit', (e) => {
    void submitCompose(e);
  });

  window.addEventListener('paste', (e) => {
    if (!curExpanded || !e.clipboardData) return;
    const files = [];
    for (const item of e.clipboardData.items || []) {
      if (item.kind === 'file') {
        const f = item.getAsFile();
        if (f) files.push(f);
      }
    }
    if (files.length > 0) {
      e.preventDefault();
      addFiles(files);
    }
  });

  drawer.addEventListener('dragover', (e) => {
    if (!curExpanded) return;
    e.preventDefault();
    pill.dataset.drop = 'true';
  });
  drawer.addEventListener('dragleave', (e) => {
    if (e.relatedTarget && drawer.contains(e.relatedTarget)) return;
    pill.dataset.drop = 'false';
  });
  drawer.addEventListener('drop', (e) => {
    pill.dataset.drop = 'false';
    if (!curExpanded || !e.dataTransfer) return;
    e.preventDefault();
    addFiles(e.dataTransfer.files);
  });

  document.getElementById('hideBtn').addEventListener('click', () => {
    sendCommand({ action: 'hide' });
  });
  stopActBtn.addEventListener('click', stopScreenAct);

  let lastEscAt = 0;
  window.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape' || e.repeat) return;
    const now = performance.now();
    if (lastEscAt > 0 && now - lastEscAt <= 450) {
      lastEscAt = 0;
      if (typeof curState?.actStep === 'string' && curState.actStep.trim().length > 0) {
        e.preventDefault();
        stopScreenAct();
      }
      return;
    }
    lastEscAt = now;
  });

  connectWS();
})();
