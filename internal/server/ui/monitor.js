// The panel is independent of the streaming request. Closing it stops all
// hardware polling without interrupting the reply or losing its final usage.
const monitor = (() => {
  const panel = document.getElementById('monitor');
  const toggle = document.getElementById('monitorToggle');
  const count = document.getElementById('tokenCount');
  const speed = document.getElementById('tokenSpeed');
  const detail = document.getElementById('tokenDetail');
  const execution = document.getElementById('execution');
  const format = new Intl.NumberFormat();
  let timer, request;

  function showTokens(usage, pending = false) {
    execution.textContent = usage?.execution || (usage?.cpuOnly ? 'CPU only' : '');
    execution.hidden = !execution.textContent;
    count.textContent = usage ? format.format(usage.input + usage.output) : '—';
    detail.textContent = usage
      ? format.format(usage.input) + ' in · ' + format.format(usage.output) + ' out'
      : pending
        ? 'Preparing reply…'
        : 'No token data';
    // llama.cpp times generation after the first decoded token. Avoid
    // reporting a rate on the first token's near-zero interval.
    speed.textContent =
      usage?.ns > 0 && usage.output > usage.steps
        ? (((usage.output - usage.steps) * 1e9) / usage.ns).toFixed(1) + ' tok/s'
        : '';
  }
  function resource(id, value, label) {
    const el = document.getElementById(id);
    const valid = Number.isFinite(value);
    el.querySelector('strong').textContent = valid ? label || Math.round(value) + '%' : 'N/A';
    el.querySelector('i').style.width = (valid ? Math.min(100, Math.max(0, value)) : 0) + '%';
    el.classList.toggle('unavailable', !valid);
  }
  function hardware(data) {
    resource('cpu', data.cpu_percent);
    resource('gpu', data.gpu_percent);
    const used = data.ram_used_bytes,
      total = data.ram_total_bytes;
    const gib = (n) => (n / 1073741824).toFixed(1);
    resource(
      'ram',
      total ? (used * 100) / total : null,
      total ? gib(used) + ' / ' + gib(total) + ' GiB' : '',
    );
  }
  async function sample() {
    const controller = new AbortController();
    request = controller;
    const timeout = setTimeout(() => controller.abort(), 4500);
    try {
      const result = await fetch('/api/monitor', { cache: 'no-store', signal: controller.signal });
      if (!result.ok) throw new Error(result.status);
      const data = await result.json();
      if (request === controller) hardware(data);
    } catch {
      if (request === controller) hardware({});
    } finally {
      clearTimeout(timeout);
      if (request === controller) timer = setTimeout(sample, 2000);
    }
  }
  function reschedule() {
    clearTimeout(timer);
    request?.abort();
    request = null;
    if (!panel.hidden && !document.hidden) sample();
  }
  function init() {
    panel.hidden = !store.get('monitor', true);
    toggle.setAttribute('aria-expanded', String(!panel.hidden));
    toggle.onclick = () => {
      panel.hidden = !panel.hidden;
      toggle.setAttribute('aria-expanded', String(!panel.hidden));
      store.set('monitor', !panel.hidden);
      reschedule();
    };
    document.addEventListener('visibilitychange', reschedule);
    reschedule();
  }
  return { init, showTokens };
})();
