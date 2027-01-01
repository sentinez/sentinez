// A sample shell, run in the browser: with NEXT_PUBLIC_USE_SAMPLE=true it is
// the one of the sample edges (SAMPLE_NODES), which no szshell reaches. It
// answers a few commands the way the image of the sandboxes (deploy/shell)
// does.
import { sleep } from '@/lib/delays';
import type { Shell, ShellHandlers } from '@/lib/edge-shell';
import { SAMPLE_NODES } from '@/lib/faker/edges';

const CONNECT_MILLIS = 600;

const SETTINGS = [
  ['RESOURCE', 'TENANT', 'NAMESPACE', 'DOMAIN', 'SOURCE', 'STATE', 'REVISION', 'ERROR'],
  ['res_shop', 'ten_acme', 'shop', 'shop.example', 'database', 'loaded', '12', ''],
  ['res_api', 'ten_acme', 'api', 'api.shop.example', 'database', 'loaded', '4', ''],
  ['res_blog', 'ten_globex', 'blog', 'blog.example', 'file', 'loaded', '', ''],
];
const DOMAINS = SETTINGS.slice(1).map((row) => row[3]);

const HELP = `  szctl status                 the edge
  szctl get settings           what it serves
  edge-curl <domain> [path]    a request to this edge, whatever the DNS says
`;

// A key: an escape sequence, as an arrow, or one character
const ESC = '\x1b';
const KEYS = new RegExp(`${ESC}(\\[|O)[\\d;]*[A-Za-z~]|[^]`, 'gu');

export class SampleShell implements Shell {
  private readonly utf8 = new TextDecoder();
  private readonly history: string[] = [];
  // the place in the history the arrows are at
  private at = 0;
  private line = '';
  private open = false;

  constructor(
    private readonly node: string,
    private readonly handlers: ShellHandlers,
  ) {}

  async connect(signal: AbortSignal): Promise<void> {
    await sleep(CONNECT_MILLIS, signal);
    if (signal.aborted) return;
    signal.addEventListener('abort', () => (this.open = false), { once: true });
    this.open = true;
    this.handlers.onReady();
    this.print(
      `\x1b[1mSentinez shell\x1b[0m on the edge \x1b[1;36m${this.node}\x1b[0m, zone ${this.zone()}\n` +
        `\x1b[33mSample data: no edge is behind this shell.\x1b[0m\n\n${HELP}\n`,
    );
    this.prompt();
  }

  input(data: Uint8Array) {
    const keys = this.utf8.decode(data, { stream: true }).match(KEYS);
    for (const key of keys ?? []) {
      if (!this.open) return;
      this.press(key);
    }
  }

  // nothing here is laid out on the size
  resize() {}

  private press(key: string) {
    switch (key) {
      case '\r':
      case '\n':
        this.print('\n');
        this.enter();
        break;
      case '\x7f':
        if (this.line) {
          this.line = [...this.line].slice(0, -1).join('');
          this.print('\b \b');
        }
        break;
      case '\x03':
        this.print('^C\n');
        this.line = '';
        this.prompt();
        break;
      case '\x04':
        if (!this.line) this.exit();
        break;
      case '\x0c':
        this.print('\x1b[H\x1b[2J');
        this.prompt();
        break;
      case '\x1b[A':
      case '\x1bOA':
        this.recall(-1);
        break;
      case '\x1b[B':
      case '\x1bOB':
        this.recall(1);
        break;
      default:
        // neither another control character nor another sequence
        if (key >= ' ') {
          this.line += key;
          this.print(key);
        }
    }
  }

  private recall(step: number) {
    this.at = Math.min(Math.max(this.at + step, 0), this.history.length);
    this.line = this.history[this.at] ?? '';
    this.print('\r\x1b[K');
    this.prompt();
  }

  private enter() {
    const line = this.line.trim();
    this.line = '';
    if (line) this.history.push(line);
    this.at = this.history.length;
    // one after the other, as `clear; szctl status`
    for (const command of line.split(';')) {
      const [name = '', ...args] = command.trim().split(/\s+/);
      if (name === 'exit') {
        this.exit();
        return;
      }
      if (name) this.print(this.run(name, args));
    }
    this.prompt();
  }

  private run(name: string, args: string[]): string {
    switch (name) {
      case 'help':
        return HELP;
      case 'clear':
        return '\x1b[H\x1b[2J';
      case 'echo':
        return `${args.join(' ')}\n`;
      case 'pwd':
        return '/home/shell\n';
      case 'whoami':
        return 'shell\n';
      case 'ls':
        return '';
      case 'szctl':
        return this.szctl(args);
      case 'edge-curl':
        return this.curl(args);
      default:
        return `bash: ${name}: command not found\n`;
    }
  }

  private szctl(args: string[]): string {
    const command = args.join(' ');
    if (command === 'status') {
      const ready = SAMPLE_NODES.some((n) => n.name === this.node && n.ready);
      return tableOf([
        ['ENDPOINT', 'NODE', 'ZONE', 'CLUSTERED', 'READY', 'ERROR'],
        ['edge:8443', this.node, this.zone(), 'true', String(ready), ''],
      ]);
    }
    if (command === 'get settings') return tableOf(SETTINGS);
    if (/^(apply|edit|delete|set|enable|disable)\b/.test(command)) {
      return 'Error: a shell only reads the edge\n';
    }
    return `The sample shell only knows:\n  szctl status\n  szctl get settings\n`;
  }

  private curl([domain, path = '/']: string[]): string {
    if (!domain) return 'Usage: edge-curl <domain> [/path] [curl options]\n';
    if (!DOMAINS.includes(domain)) {
      return 'curl: (35) TLS connect error: tlsv1 unrecognized name\n';
    }
    return `<!doctype html><title>${domain}</title><p>${path} served by ${this.node}</p>\n`;
  }

  private zone(): string {
    return SAMPLE_NODES.find((n) => n.name === this.node)?.zone ?? '?';
  }

  private prompt() {
    this.print(`\x1b[1;36m${this.node}\x1b[0m:~$ ${this.line}`);
  }

  private exit() {
    this.open = false;
    this.print('exit\n');
    this.handlers.onEnd('exited');
  }

  private print(text: string) {
    this.handlers.onOutput(new TextEncoder().encode(text.replaceAll('\n', '\r\n')));
  }
}

// The columns aligned, as those of szctl
function tableOf(rows: string[][]): string {
  const widths = rows[0]!.map((_, i) => Math.max(...rows.map((row) => row[i]!.length)));
  return rows
    .map(
      (row) =>
        `${row
          .map((cell, i) => cell.padEnd(widths[i]! + 2))
          .join('')
          .trimEnd()}\n`,
    )
    .join('');
}
