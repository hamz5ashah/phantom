const $ = (s) => document.querySelector(s);
const esc = (s) =>
  s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
const P = new URLSearchParams(location.search);
const store = {
  get: (k, d) => {
    try {
      const v = localStorage.getItem('phantom.' + k);
      return v == null ? d : JSON.parse(v);
    } catch {
      return d;
    }
  },
  set: (k, v) => {
    try {
      localStorage.setItem('phantom.' + k, JSON.stringify(v));
    } catch {}
  },
};
let newChatPending = false;
let convs = store.get('convs', []),
  cur = null,
  attachments = [],
  busy = false,
  ctrl = null;
const cfg = Object.assign(
  {
    cpuOnly: false,
    tuning: {},
    workspace: '',
    instructions: '',
    web: false,
    skills: true,
    agents: true,
    disabledSkills: [],
    auto: false,
    shell: false,
    model: '',
  },
  store.get('cfg', {}),
);
if (P.get('dir')) cfg.workspace = P.get('dir');

// ---------- markdown (small, safe: everything is escaped first) ----------
function md(src) {
  const blocks = [];
  src = src.replace(/```(\w*)\n?([\s\S]*?)(```|$)/g, (_, l, c) => {
    blocks.push(`<pre><code>${esc(c.replace(/\n$/, ''))}</code></pre>`);
    return `\u0000${blocks.length - 1}\u0000`;
  });
  let h = esc(src);
  h = h
    .replace(/`([^`\n]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*\n]+)\*\*/g, '<b>$1</b>')
    .replace(/(^|[\s(])\*([^*\n]+)\*/g, '$1<i>$2</i>');
  h = h.replace(
    /\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)/g,
    '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>',
  );
  h = h.replace(/^### (.+)$/gm, '<h4>$1</h4>').replace(/^##? (.+)$/gm, '<h3>$1</h3>');
  h = h.replace(
    /(?:^|\n)((?:[-*] .+(?:\n|$))+)/g,
    (_, l) =>
      '<ul>' +
      l
        .trim()
        .split('\n')
        .map((x) => '<li>' + x.replace(/^[-*] /, '') + '</li>')
        .join('') +
      '</ul>',
  );
  h = h
    .split(/\n{2,}/)
    .map((p) =>
      /^\s*<(ul|h3|h4|\u0000)/.test(p) || /^\u0000/.test(p)
        ? p
        : '<p>' + p.replace(/\n/g, '<br>') + '</p>',
    )
    .join('');
  return h.replace(/\u0000(\d+)\u0000/g, (_, i) => blocks[i]);
}

// ---------- state ----------
function save() {
  store.set('convs', convs.slice(0, 100));
  store.set('cfg', cfg);
}
function displayName(name) {
  const imported = /^local\/model-(.+):([a-f0-9]{12})$/.exec(name);
  return imported ? imported[1] + '.gguf · ' + imported[2].slice(0, 6) : name;
}
const icon = (name) => `<svg aria-hidden="true"><use href="#${name}"/></svg>`;
function newConv() {
  closeSide();
  if (busy) {
    newChatPending = true;
    ctrl?.abort();
    return;
  }
  convs = convs.filter((c) => c.view.length);
  cur = { id: Date.now().toString(36), title: 'New chat', history: [], view: [] };
  convs.unshift(cur);
  $('#filter').value = '';
  $('#filter').hidden = true;
  attachments = [];
  renderFiles();
  $('#input').value = '';
  save();
  renderList();
  renderThread();
  $('main').scrollTop = 0;
  $('#input').focus();
}
function renderList() {
  const list = $('#list'),
    query = $('#filter').value.trim().toLowerCase();
  list.replaceChildren();
  for (const c of convs) {
    if (!c.view.length || !c.title.toLowerCase().includes(query)) continue;
    const row = document.createElement('div');
    row.className = 'conv' + (c === cur ? ' on' : '');
    const open = document.createElement('button');
    open.textContent = open.title = c.title;
    open.onclick = () => {
      if (cur !== c) {
        attachments = [];
        renderFiles();
        $('#input').value = '';
      }
      cur = c;
      renderList();
      renderThread();
      closeSide();
    };
    const rename = document.createElement('button');
    rename.title = 'Rename chat';
    rename.setAttribute('aria-label', 'Rename ' + c.title);
    rename.innerHTML = icon('edit');
    rename.onclick = () => editChat(c);
    const del = document.createElement('button');
    del.title = 'Delete chat';
    del.setAttribute('aria-label', 'Delete ' + c.title);
    del.innerHTML = icon('close');
    del.onclick = () => {
      if (!confirm('Delete “' + c.title + '” from this device?')) return;
      convs = convs.filter((x) => x !== c);
      if (cur === c) cur = convs[0] || null;
      if (!cur) newConv();
      save();
      renderList();
      renderThread();
    };
    row.append(open, rename, del);
    list.append(row);
  }
  if (!list.children.length) {
    const empty = document.createElement('p');
    empty.textContent = query ? 'No matching chats.' : 'Your conversations will appear here.';
    list.append(empty);
  }
}
function renderThread() {
  monitor.showTokens(cur.view.at(-1)?.usage);
  const t = $('#thread');
  t.replaceChildren();
  $('main').classList.toggle('start', !cur.view.length);
  grow();
  if (!cur.view.length) return;
  cur.view.forEach((v) => {
    if (v.role === 'user') addUser(v);
    else {
      const a = addAsst(v.model);
      (v.parts || []).forEach((p) => replay(a, p));
    }
  });
  bottom();
}
const bottom = () => {
  const s = $('#scroll');
  s.scrollTop = s.scrollHeight;
};
// Each user turn corresponds to one history record even when an agent
// used several tools between turns. Keep the original conversation intact.
function editChat(chat, turn) {
  if (busy) return;
  const dialog = $('#editor'), name = $('#chatName'), message = $('#editText');
  name.hidden = !!turn;
  message.hidden = !turn;
  const field = turn ? message : name;
  field.value = turn ? turn.text : chat.title;
  $('#editorTitle').textContent = turn ? 'Edit message' : 'Rename chat';
  $('#applyEdit').textContent = turn ? 'Send as new chat' : 'Save';
  const hint = $('#editHint');
  hint.hidden = !turn;
  hint.textContent = turn
    ? 'Keeps earlier messages and attachments in a new chat. The original stays unchanged.' +
      (agent ? ' Agent will run again. Previous file changes stay in place.' : '')
    : '';
  const validate = () => {
    $('#applyEdit').disabled = !field.value.trim() && !turn?.files?.length;
  };
  field.oninput = validate;
  validate();
  dialog.querySelector('form').onsubmit = (event) => {
    event.preventDefault();
    if (busy || $('#applyEdit').disabled) return;
    const text = field.value.trim();
    if (!turn) {
      chat.title = text;
      dialog.close();
      save();
      renderList();
      return;
    }
    const index = chat.view.indexOf(turn);
    const ordinal = chat.view.slice(0, index).filter((v) => v.role === 'user').length;
    let seen = 0;
    const at = chat.history.findIndex((m) => m.role === 'user' && seen++ === ordinal);
    const content = chat.history[at]?.content;
    if (!$('#model').value || at < 0 || typeof content !== 'string' || !content.startsWith(turn.text)) {
      hint.textContent = 'Check the selected model and the saved message before retrying.';
      return;
    }
    const suffix = turn.files?.length ? content.slice(turn.text.length) : '';
    dialog.close();
    const draft = $('#input').value, pendingFiles = attachments;
    newConv();
    cur.view = chat.view.slice(0, index);
    cur.history = chat.history.slice(0, at);
    cur.title = (text || turn.files[0]).slice(0, 40) + ' · Edited';
    $('#input').value = draft;
    attachments = pendingFiles;
    renderFiles();
    renderThread();
    submitTurn(text, turn.files || [], text + suffix);
  };
  dialog.showModal();
  field.focus();
  field.select();
}
$('#cancelEdit').onclick = () => $('#editor').close();

function addUser(turn) {
  const { text, files } = turn;
  const d = document.createElement('div');
  d.className = 'msg user';
  d.innerHTML = `<div class="bubble">${esc(text)}${files && files.length ? '\n\nAttached · ' + files.map(esc).join(', ') : ''}</div>`;
  const edit = document.createElement('button');
  edit.className = 'editMessage';
  edit.innerHTML = icon('edit') + 'Edit';
  edit.setAttribute('aria-label', 'Edit message');
  edit.onclick = () => editChat(cur, turn);
  d.append(edit);
  $('#thread').appendChild(d);
}
function addAsst(model) {
  const d = document.createElement('div');
  d.className = 'msg asst';
  d.innerHTML = `<div class="byline"><svg class="logo"><use href="#ghost"/></svg>${esc(displayName(model || 'Phantom'))}</div>`;
  $('#thread').appendChild(d);
  return { el: d, text: null, think: null, raw: '', tools: {} };
}

// parts: [{k:'text',v},{k:'think',v},{k:'tool',id,tool,args,res,err,state}]
function replay(a, p) {
  if (p.k === 'text') textInto(a, p.v, true);
  else if (p.k === 'think') thinkInto(a, p.v);
  else if (p.k === 'error') errLine(a, p.v);
  else if (p.k === 'tool') {
    toolCard(a, p);
    if (p.res !== undefined) toolDone(a, p);
  }
}
function textInto(a, t, fresh) {
  if (!a.text) {
    a.text = document.createElement('div');
    a.text.className = 'bubble';
    a.el.appendChild(a.text);
    a.raw = '';
  }
  a.raw += t;
  a.text.innerHTML = md(a.raw);
}
function thinkInto(a, t) {
  if (!a.think) {
    a.think = document.createElement('div');
    a.think.className = 'think';
    a.el.appendChild(a.think);
  }
  a.think.textContent += t;
}
function toolCard(a, p) {
  a.text = null;
  a.think = null;
  const c = document.createElement('div');
  c.className = 'tool';
  const arg = Object.values(p.args || {})
    .map((v) => (typeof v === 'string' ? v : JSON.stringify(v)))
    .join('  ');
  c.innerHTML = `<div class="hd">${icon('agent')}<span class="nm">${esc(p.tool)}</span><span class="ar">${esc(arg.slice(0, 160))}</span><span class="st">running…</span></div><div class="bd"></div>`;
  c.querySelector('.bd').textContent = JSON.stringify(p.args || {}, null, 2);
  c.querySelector('.hd').onclick = () => c.classList.toggle('open');
  a.el.appendChild(c);
  a.tools[p.id] = c;
}
function toolDone(a, p) {
  const c = a.tools[p.id];
  if (!c) return;
  const st = c.querySelector('.st');
  st.textContent = p.err ? 'failed' : 'done';
  st.className = 'st ' + (p.err ? 'err' : 'ok');
  c.querySelector('.bd').textContent = JSON.stringify(p.args || {}, null, 2) + '\n\n→ ' + p.res;
  c.querySelector('.approve')?.remove();
}
function askApproval(a, p, ev) {
  const c = a.tools[ev.id];
  if (!c) return;
  const d = document.createElement('div');
  d.className = 'approve';
  d.innerHTML = `<span class="q">Allow <b>${esc(ev.tool)}</b>?</span><button class="btn small">Deny</button><button class="btn small primary">Allow</button>`;
  const [no, yes] = d.querySelectorAll('button');
  const answer = (allow) =>
    fetch('/api/agent/approve', { method: 'POST', body: JSON.stringify({ id: ev.id, allow }) }).then(
      () => d.remove(),
    );
  no.onclick = () => answer(false);
  yes.onclick = () => answer(true);
  c.classList.add('open');
  c.appendChild(d);
  bottom();
}

// ---------- sending ----------
async function send() {
  if (busy) {
    ctrl && ctrl.abort();
    return;
  }
  const input = $('#input');
  let text = input.value.trim();
  if (!text && !attachments.length) return;
  if (!$('#model').value) {
    $('#models').click();
    return;
  }
  let body = text;
  attachments.forEach((f) => {
    body += `\n\n[Attached file: ${f.name}]\n\`\`\`\n${f.text}\n\`\`\``;
  });
  const names = attachments.map((f) => f.name);
  attachments = [];
  renderFiles();
  input.value = '';
  grow();
  return submitTurn(text, names, body);
}

async function submitTurn(text, names, body) {
  if (!cur.view.length && cur.title === 'New chat') {
    cur.title = (text || names[0]).slice(0, 40);
  }
  const turn = { role: 'user', text, files: names };
  cur.view.push(turn);
  renderList();
  cur.history.push({ role: 'user', content: body });
  if (cur.view.length === 1) renderThread();
  else addUser(turn);
  const model = $('#model').value;
  const a = addAsst(model),
    parts = [];
  const reply = { role: 'asst', model, parts };
  cur.view.push(reply);
  monitor.showTokens(null, true);
  const waiting = document.createElement('div');
  waiting.className = 'waiting';
  waiting.textContent = 'Preparing reply…';
  a.el.append(waiting);
  setBusy(true);
  bottom();
  ctrl = new AbortController();
  try {
    const request = {
      model,
      messages: cur.history,
      monitor: true,
      options: { ...cfg.tuning[model], cpu_only: cfg.cpuOnly },
    };
    if (agent)
      Object.assign(request, {
        workspace: cfg.workspace,
        auto: cfg.auto,
        shell: cfg.shell,
        web: cfg.web,
        no_skills: !cfg.skills,
        disabled_skills: cfg.disabledSkills,
        no_agents: !cfg.agents,
        instructions: cfg.instructions,
      });
    else {
      request.think = false;
      request.messages = cur.history
        .filter((m) => ['user', 'assistant'].includes(m.role) && m.content)
        .map(({ role, content }) => ({ role, content }));
      if (cfg.instructions) request.messages.unshift({ role: 'system', content: cfg.instructions });
    }
    let answer = '';
    await stream(agent ? '/api/agent' : '/api/chat', request, ctrl.signal, (ev) => {
      if (ev.prompt_eval_count || ev.eval_count) {
        reply.usage = {
          input: ev.prompt_eval_count || 0,
          output: ev.eval_count || 0,
          ns: ev.eval_duration || 0,
          steps: ev.steps || 1,
          cpuOnly: !!ev.cpu_only,
          execution: ev.execution,
        };
        monitor.showTokens(reply.usage);
      }
      if (ev.type === 'usage') return;
      waiting.remove();
      if (agent) return handle(a, parts, ev);
      if (ev.message?.content) {
        answer += ev.message.content;
        handle(a, parts, { type: 'text', text: ev.message.content });
      }
      if (ev.done && answer) cur.history.push({ role: 'assistant', content: answer });
    });
    if (!agent && !answer)
      throw new Error('The model returned an empty reply. Try another model or shorten the message.');
  } catch (e) {
    const message = e.name === 'AbortError' ? 'Reply stopped.' : e.message;
    parts.push({ k: 'error', v: message });
    errLine(a, message);
  } finally {
    waiting.remove();
    monitor.showTokens(reply.usage);
    setBusy(false);
    save();
    if (newChatPending) {
      newChatPending = false;
      newConv();
    }
  }
}
function handle(a, parts, ev) {
  const last = parts[parts.length - 1];
  if (ev.type === 'text') {
    if (last && last.k === 'text') last.v += ev.text;
    else parts.push({ k: 'text', v: ev.text });
    textInto(a, ev.text);
  } else if (ev.type === 'thinking') {
    if (last && last.k === 'think') last.v += ev.text;
    else parts.push({ k: 'think', v: ev.text });
    thinkInto(a, ev.text);
  } else if (ev.type === 'tool_call') {
    const p = { k: 'tool', id: ev.id, tool: ev.tool, args: ev.args };
    parts.push(p);
    toolCard(a, p);
  } else if (ev.type === 'approval') {
    askApproval(a, null, ev);
  } else if (ev.type === 'tool_result') {
    const p = parts.find((x) => x.id === ev.id);
    if (p) {
      p.res = ev.text;
      p.err = ev.is_error;
      toolDone(a, p);
    }
  } else if (ev.type === 'done' || ev.type === 'error') {
    if (ev.messages)
      cur.history = ev.messages.map((m) => ({
        role: m.role,
        content: m.content,
        tool_calls: m.tool_calls,
        tool_name: m.tool_name,
      }));
    if (ev.type === 'error') {
      parts.push({ k: 'error', v: ev.text });
      errLine(a, ev.text);
    }
  }
  bottom();
}
function errLine(a, m) {
  const d = document.createElement('div');
  d.className = 'err-line';
  d.textContent = m;
  a.el.appendChild(d);
}
function setBusy(b) {
  busy = b;
  $('#list').inert = b;
  document.querySelectorAll('.editMessage').forEach((el) => (el.disabled = b));
  if (b) $('#side').classList.remove('open');
  for (const id of [
    'model',
    'chatMode',
    'agentMode',
    'models',
    'find',
    'filter',
    'openSettings',
    'attach',
    'tWeb',
    'tSkills',
  ])
    $('#' + id).disabled = b;
  $('#input').disabled = b;
  if (!b) $('#input').focus();
  $('#send').innerHTML = icon(b ? 'stop' : 'up');
  $('#send').title = b ? 'Stop' : 'Send';
  $('#send').setAttribute('aria-label', $('#send').title);
}

// ---------- ui plumbing ----------
function grow() {
  const i = $('#input');
  i.style.height = 'auto';
  i.style.height = Math.min(i.scrollHeight, 220) + 'px';
}
function renderFiles() {
  const f = $('#files');
  f.innerHTML = '';
  attachments.forEach((a, i) => {
    const s = document.createElement('span');
    s.className = 'file';
    s.innerHTML = `${esc(a.name)}<b>✕</b>`;
    s.querySelector('b').onclick = () => {
      attachments.splice(i, 1);
      renderFiles();
    };
    f.appendChild(s);
  });
}
let agent = P.has('dir');
function modeLabel() {
  $('#chatMode').setAttribute('aria-pressed', String(!agent));
  $('#agentMode').setAttribute('aria-pressed', String(agent));
  $('#tWeb').hidden = $('#tSkills').hidden = !agent;
  $('#heading').textContent = agent ? 'New task' : 'New chat';
  $('#input').placeholder = agent ? 'Describe the task for your workspace…' : 'Write a message…';
  $('#modeLabel').textContent = agent
    ? (cfg.auto ? 'Auto-approve · ' : 'Ask before editing · ') +
      (cfg.workspace ? cfg.workspace.split(/[\\/]/).pop() : 'default workspace')
    : '';
  $('#location span').textContent = agent && cfg.web ? 'Web search enabled' : cfg.cpuOnly ? 'CPU only' : 'On this device';
}
$('#chatMode').onclick = () => {
  agent = false;
  modeLabel();
  $('#input').focus();
};
$('#agentMode').onclick = () => {
  agent = true;
  modeLabel();
  $('#input').focus();
};

async function stream(url, body, signal, receive) {
  const r = await fetch(url, {
    method: 'POST',
    signal,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
  const reader = r.body.pipeThrough(new TextDecoderStream()).getReader();
  let buf = '';
  for (;;) {
    const { done, value } = await reader.read();
    buf += value || '';
    const lines = buf.split('\n');
    buf = done ? '' : lines.pop();
    for (const line of lines) {
      if (!line.trim()) continue;
      const ev = JSON.parse(line);
      if (ev.error) throw new Error(ev.error);
      receive(ev);
    }
    if (done) return;
  }
}
async function loadSkills() {
  try {
    const r = await (await fetch('/api/skills?workspace=' + encodeURIComponent(cfg.workspace))).json();
    $('#skillDir').textContent = 'Add your own as folders with a SKILL.md in ' + r.dir;
    $('#skills').innerHTML = r.skills
      .map(
        (s) =>
          `<label class="skill inl"><input type="checkbox" data-skill="${esc(s.name)}" ${cfg.disabledSkills.includes(s.name) ? '' : 'checked'}><span><b>${esc(s.name)}</b> <small>· ${esc(s.source)}</small><small>${esc(s.description)}</small></span></label>`,
      )
      .join('');
  } catch {}
}
$('#cpuOnly').onchange = () => {
  const layers = $('#gpuLayers');
  if (!layers.validity.valid) layers.value = '';
  layers.disabled = $('#cpuOnly').checked;
};
$('#resetTuning').onclick = () => {
  $('#threads').value = $('#gpuLayers').value = '';
};
function openSettings() {
  const model = $('#model').value;
  $('#tuningModel').textContent = displayName(model);
  $('#tuningModel').closest('.tuning').hidden = !model;
  $('#tuningModel').dataset.model = model;
  $('#threads').value = cfg.tuning[model]?.num_thread || '';
  $('#gpuLayers').value = cfg.tuning[model]?.gpu_layers || '';
  $('#gpuLayers').disabled = cfg.cpuOnly;
  $('#cpuOnly').checked = cfg.cpuOnly;
  $('#workspace').value = cfg.workspace;
  $('#instructions').value = cfg.instructions;
  $('#web').checked = cfg.web;
  $('#skillsOn').checked = cfg.skills;
  $('#agents').checked = cfg.agents;
  $('#auto').checked = cfg.auto;
  $('#shell').checked = cfg.shell;
  loadSkills();
  $('#settings').showModal();
}
function closeSettings() {
  const model = $('#tuningModel').dataset.model;
  if (model) {
    const threads = $('#threads'), layers = $('#gpuLayers');
    if (!threads.reportValidity() || !layers.reportValidity()) return;
    cfg.tuning[model] = {
      num_thread: threads.valueAsNumber || 0,
      gpu_layers: layers.valueAsNumber || 0,
    };
  }
  Object.assign(cfg, {
    cpuOnly: $('#cpuOnly').checked,
    workspace: $('#workspace').value.trim(),
    instructions: $('#instructions').value,
    web: $('#web').checked,
    skills: $('#skillsOn').checked,
    agents: $('#agents').checked,
    auto: $('#auto').checked,
    shell: $('#shell').checked,
  });
  const boxes = [...document.querySelectorAll('#skills input[data-skill]')];
  if (boxes.length) cfg.disabledSkills = boxes.filter((b) => !b.checked).map((b) => b.dataset.skill);
  save();
  toggles();
  $('#settings').close();
}
function toggles() {
  modeLabel();
  $('#tWeb').classList.toggle('on', cfg.web);
  $('#tSkills').classList.toggle('on', cfg.skills);
}
$('#tWeb').onclick = () => {
  cfg.web = !cfg.web;
  save();
  toggles();
};
$('#tSkills').onclick = () => {
  cfg.skills = !cfg.skills;
  save();
  toggles();
};

$('#startChat').onclick = $('#newchat').onclick = newConv;
$('#send').onclick = send;
$('#input').addEventListener('input', grow);
$('#input').addEventListener('keydown', (e) => {
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault();
    send();
  }
});
$('#attach').onclick = () => $('#picker').click();
$('#picker').onchange = async (e) => {
  const target = cur;
  for (const f of e.target.files) {
    if (f.size > 200 * 1024) {
      alert(f.name + ' is over 200 KB. Put big files in the workspace folder instead.');
      continue;
    }
    const text = await f.text();
    if (target !== cur || busy) break;
    if (text.includes('\u0000')) {
      alert(f.name + ' looks like a binary file.');
      continue;
    }
    attachments.push({ name: f.name, text });
  }
  e.target.value = '';
  renderFiles();
};
function closeSide() {
  $('#side').classList.remove('open');
}
$('#openSettings').onclick = () => {
  closeSide();
  openSettings();
};
$('#closeSettings').onclick = closeSettings;
$('#menu').onclick = () => {
  if (matchMedia('(max-width:820px)').matches) $('#side').classList.toggle('open');
  else document.body.classList.toggle('collapsed');
};
$('#shade').onclick = closeSide;
$('#filter').oninput = renderList;
$('#find').onclick = () => {
  const field = $('#filter');
  field.hidden = !field.hidden;
  field.value = '';
  renderList();
  if (!field.hidden) field.focus();
};
document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') closeSide();
  if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key.toLowerCase() === 'o' && !$('dialog[open]')) {
    e.preventDefault();
    $('#newchat').click();
  }
});
fetch('/api/version')
  .then((r) => r.json())
  .then((data) => {
    $('#version').textContent = 'v' + data.version;
  })
  .catch(() => {});
monitor.init();
toggles();
newConv();
if (P.get('prompt')) {
  $('#input').value = P.get('prompt');
  grow();
}
