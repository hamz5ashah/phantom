// One selection drives the native picker, both model lists and outgoing requests.
const selector = $('#model'),
  library = $('#library'),
  statusLine = $('#status');
let models = [],
  refreshId = 0,
  download = null,
  selectionId = 0;
const sizeLabel = (n) => (n >= 1e9 ? (n / 1e9).toFixed(1) + ' GB' : Math.ceil(n / 1e6) + ' MB');

function showStatus(text, error = false) {
  statusLine.textContent = text;
  statusLine.classList.toggle('error', error);
}
function selectModel(name) {
  if (busy || !models.some((m) => m.name === name)) return;
  selectionId++;
  cfg.model = selector.value = name;
  save();
  renderModels();
  if (library.open) library.close();
  $('#input').focus();
}
function modelRow(m) {
  const row = document.createElement('button');
  row.type = 'button';
  row.className = 'modelRow';
  const active = selector.value === m.name;
  row.setAttribute('aria-pressed', String(active));
  row.setAttribute('aria-label', 'Use ' + m.name);
  row.innerHTML =
    icon('stack') + '<span><strong></strong><small></small></span><span class="choice"></span>';
  row.title = m.name;
  row.querySelector('strong').textContent = displayName(m.name);
  row.querySelector('small').textContent = [
    m.bundled ? 'Built in' : 'Installed',
    sizeLabel(m.size),
    m.details?.quantization_level,
  ]
    .filter(Boolean)
    .join(' · ');
  row.querySelector('.choice').innerHTML = active ? icon('check') + 'Selected' : 'Use model';
  row.onclick = () => selectModel(m.name);
  return row;
}
function renderModels() {
  const quick = $('#quickModels'),
    list = $('#modelList'),
    search = $('#modelSearch');
  quick.replaceChildren();
  list.replaceChildren();
  $('#count').textContent = models.length;
  const sorted = [...models].sort(
    (a, b) => Number(b.name === selector.value) - Number(a.name === selector.value),
  );
  for (const m of sorted.slice(0, 3)) quick.append(modelRow(m));
  if (sorted.length > 3) {
    const more = document.createElement('button');
    more.className = 'more';
    more.textContent = 'View all ' + sorted.length + ' models';
    more.onclick = () => openLibrary();
    quick.append(more);
  }
  search.hidden = models.length < 5;
  if (search.hidden) search.value = '';
  for (const m of models) {
    if (m.name.toLowerCase().includes(search.value.trim().toLowerCase())) list.append(modelRow(m));
  }
  if (!models.length) quick.innerHTML = '<div class="placeholder">Add a model to start chatting.</div>';
  if (!list.children.length)
    list.innerHTML =
      '<div class="placeholder">' +
      (models.length ? 'No matching models.' : 'No models found on this device.') +
      '</div>';
}
async function loadModels(preferred, revision = selectionId) {
  const id = ++refreshId;
  try {
    const r = await fetch('/api/tags', { cache: 'no-store' });
    if (!r.ok) throw new Error('Could not read the model library.');
    const result = await r.json();
    if (id !== refreshId) return;
    models = result.models || [];
    const wanted = preferred && revision === selectionId && !busy ? preferred : cfg.model;
    const current = models.find((m) => m.name === wanted) || models[0];
    selector.replaceChildren(...models.map((m) => new Option(displayName(m.name), m.name)));
    if (current) {
      selector.value = cfg.model = current.name;
      save();
    } else selector.add(new Option('Add a model', ''));
    renderModels();
    if (!download) showStatus('');
    if (preferred && !models.some((m) => m.name === preferred))
      throw new Error('The new model is missing from the library. Refresh to retry.');
  } catch (err) {
    if (id !== refreshId) return;
    showStatus(err.message, true);
    if (!models.length) {
      selector.replaceChildren(new Option('Models unavailable', ''));
      $('#quickModels').innerHTML = '<button class="more">Could not read models. Retry</button>';
      $('#quickModels button').onclick = () => loadModels();
    }
  }
}
function openLibrary(add = false) {
  closeSide();
  $('#modelSearch').value = '';
  renderModels();
  library.showModal();
  loadModels();
  if (add && !download) $('#modelName').focus();
}
$('#refreshModels').onclick = () => loadModels();
$('#modelSearch').oninput = renderModels;
$('#models').onclick = () => openLibrary();
$('#addModel').onclick = () => openLibrary(true);
$('#closeLibrary').onclick = () => library.close();
selector.onchange = () => selectModel(selector.value);

// Reload on return from another app so models pulled from the CLI appear too.
window.addEventListener('focus', () => {
  if (!busy && !download && !library.open) loadModels();
});

async function addModel(file) {
  if (download) {
    download.abort();
    return;
  }
  const field = $('#modelName'),
    name = field.value.trim(),
    bar = $('#progress'),
    button = $('#install');
  if (!file) {
    if (!name) return;
    const known = models.find((m) => m.name === name || m.name === name + ':latest');
    if (known) {
      selectModel(known.name);
      field.value = '';
      return;
    }
  }
  download = new AbortController();
  const revision = selectionId;
  field.disabled = $('#importFile').disabled = $('#refreshModels').disabled = true;
  bar.hidden = false;
  bar.removeAttribute('value');
  button.textContent = 'Cancel';
  $('#count').textContent = file ? 'Importing…' : 'Downloading…';
  showStatus(file ? 'Copying ' + file.name + '…' : 'Connecting…');
  try {
    let installed;
    if (file) {
      const r = await fetch('/api/import?name=' + encodeURIComponent(file.name), {
        method: 'POST',
        headers: { 'Content-Type': 'application/octet-stream' },
        body: file,
        signal: download.signal,
      });
      const result = await r.json();
      if (!r.ok) throw new Error(result.error || 'Could not import this file.');
      installed = result.model;
    } else {
      await stream('/api/pull', { model: name }, download.signal, (p) => {
        if (p.status === 'success') installed = p.model;
        if (p.total) {
          bar.max = p.total;
          bar.value = p.completed || 0;
          showStatus(
            sizeLabel(bar.value) +
              ' of ' +
              sizeLabel(p.total) +
              ' · ' +
              Math.floor(100 * bar.position) +
              '%',
          );
        } else {
          bar.removeAttribute('value');
          showStatus(p.status === 'verifying sha256 digest' ? 'Checking file integrity…' : p.status);
        }
      });
    }
    if (!installed) throw new Error('Transfer interrupted. Try again to resume.');
    showStatus('Added ' + displayName(installed) + '.');
    await loadModels(installed, revision);
    if (!file) field.value = '';
  } catch (e) {
    showStatus(e.name === 'AbortError' ? 'Cancelled.' : e.message, true);
  } finally {
    download = null;
    bar.hidden = true;
    field.disabled = $('#importFile').disabled = $('#refreshModels').disabled = false;
    button.textContent = 'Download';
    $('#count').textContent = models.length;
  }
}
$('#pull').onsubmit = (e) => {
  e.preventDefault();
  addModel();
};
$('#importFile').onclick = () => $('#gguf').click();
$('#gguf').onchange = (e) => {
  const file = e.target.files[0];
  e.target.value = '';
  if (file) addModel(file);
};
loadModels();
