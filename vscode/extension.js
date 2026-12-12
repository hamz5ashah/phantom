// Phantom for VS Code. A thin client: the chat and agent live in the Phantom
// server (the same UI you get from `phantom ui`); this extension hosts that UI
// in the sidebar, points it at the open folder, and adds editor commands.
const vscode = require('vscode');
const http = require('http');

let view;

const cfg = () => vscode.workspace.getConfiguration('phantom');
const baseUrl = () => 'http://' + cfg().get('host', '127.0.0.1:11435');

function workspaceDir() {
  const f = vscode.workspace.workspaceFolders;
  return f && f.length ? f[0].uri.fsPath : '';
}

function reachable() {
  return new Promise((resolve) => {
    const req = http.get(baseUrl() + '/api/version', { timeout: 800 }, (res) => { res.resume(); resolve(res.statusCode === 200); });
    req.on('error', () => resolve(false));
    req.on('timeout', () => { req.destroy(); resolve(false); });
  });
}

function startServer() {
  const t = vscode.window.createTerminal({ name: 'Phantom server' });
  t.sendText(`${cfg().get('executable', 'phantom')} serve`);
  t.show(true);
}

async function html(prompt) {
  if (!(await reachable())) {
    return `<body style="font:13px var(--vscode-font-family);color:var(--vscode-foreground);padding:12px">
      <p>The Phantom server is not running at <code>${baseUrl()}</code>.</p>
      <p><a href="command:phantom.startServer">Start server</a> &nbsp;·&nbsp; <a href="command:phantom.openChat">Retry</a></p>
      <p style="opacity:.7">Install Phantom and pull a model first: <code>phantom pull qwen3:4b</code></p></body>`;
  }
  const q = new URLSearchParams();
  const dir = workspaceDir();
  if (dir) q.set('dir', dir);
  if (prompt) q.set('prompt', prompt);
  const src = `${baseUrl()}/ui?${q}`;
  return `<!doctype html><html><head><meta http-equiv="Content-Security-Policy" content="default-src 'none'; frame-src ${baseUrl()}; style-src 'unsafe-inline';">
    <style>html,body,iframe{margin:0;padding:0;border:0;width:100%;height:100%;overflow:hidden}</style></head>
    <body><iframe src="${src}"></iframe></body></html>`;
}

async function render(prompt) {
  if (!view) return;
  view.webview.options = { enableScripts: true, enableCommandUris: ['phantom.startServer', 'phantom.openChat'] };
  view.webview.html = await html(prompt);
}

function activate(context) {
  context.subscriptions.push(
    vscode.window.registerWebviewViewProvider('phantom.chat', {
      resolveWebviewView(v) { view = v; render(); },
    }, { webviewOptions: { retainContextWhenHidden: true } }),

    vscode.commands.registerCommand('phantom.openChat', async () => {
      await vscode.commands.executeCommand('phantom.chat.focus');
      await render();
    }),

    vscode.commands.registerCommand('phantom.startServer', startServer),

    vscode.commands.registerCommand('phantom.askSelection', async () => {
      const ed = vscode.window.activeTextEditor;
      if (!ed || ed.selection.isEmpty) return;
      const rel = vscode.workspace.asRelativePath(ed.document.uri);
      const sel = ed.selection;
      const code = ed.document.getText(sel);
      const question = await vscode.window.showInputBox({
        prompt: `Ask Phantom about ${rel}:${sel.start.line + 1}-${sel.end.line + 1}`,
        placeHolder: 'e.g. explain this, find the bug, add error handling',
      });
      if (!question) return;
      const prompt = `${question}\n\nFile: ${rel} (lines ${sel.start.line + 1}-${sel.end.line + 1})\n\`\`\`${ed.document.languageId}\n${code}\n\`\`\``;
      await vscode.commands.executeCommand('phantom.chat.focus');
      await render(prompt);
    }),
  );
}

function deactivate() {}
module.exports = { activate, deactivate };
