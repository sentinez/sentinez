// The WebSocket of a shell on an edge, served by szshell: binary frames are
// what is typed and printed, text frames the JSON messages below.

import axios from 'axios';

import { openEdgeShell } from '@/lib/api/edges';
import { USE_SAMPLE } from '@/lib/api/fallback';
import { SAMPLE_NODES } from '@/lib/faker/edges';

/** Why a shell ended, or did not start */
export type ShellEnd =
  // told by szshell
  | 'exited'
  | 'idle'
  | 'expired'
  | 'stopping'
  | 'ticket'
  | 'failed'
  // the user closed it
  | 'closed'
  // the connection broke
  | 'lost'
  // refused by the API
  | 'forbidden'
  | 'notFound'
  | 'tooMany'
  | 'unavailable';

const SERVER_ENDS: ReadonlySet<string> = new Set<ShellEnd>([
  'exited',
  'idle',
  'expired',
  'stopping',
  'ticket',
  'failed',
]);

// szshell refuses a message of more than 64 KiB: a large paste is cut
const MAX_INPUT_BYTES = 32 * 1024;

export type ShellHandlers = {
  onReady: () => void;
  onOutput: (data: Uint8Array) => void;
  /** Called once, unless the signal of connect aborted first */
  onEnd: (why: ShellEnd) => void;
};

/** A shell on an edge, from connect() to onEnd or the abort of its signal */
export interface Shell {
  connect(node: string, signal: AbortSignal): Promise<void>;
  /** What the user typed or pasted */
  input(data: Uint8Array<ArrayBuffer>): void;
  resize(cols: number, rows: number): void;
}

/** The shell to connect to the edge: a sample one for a sample edge */
export async function newShell(node: string, handlers: ShellHandlers): Promise<Shell> {
  if (USE_SAMPLE && SAMPLE_NODES.some((n) => n.name === node)) {
    const { SampleShell } = await import('@/lib/faker/edge-shell');
    return new SampleShell(handlers);
  }
  return new EdgeShell(handlers);
}

class EdgeShell implements Shell {
  private socket?: WebSocket;
  private ready = false;
  private ended = false;

  constructor(private readonly handlers: ShellHandlers) {}

  async connect(node: string, signal: AbortSignal): Promise<void> {
    signal.addEventListener('abort', () => this.leave(), { once: true });
    try {
      const { url, ticket } = await openEdgeShell({ node }, { signal });
      if (signal.aborted) return;
      this.listen(new WebSocket(url), ticket);
    } catch (err: unknown) {
      this.end(endOf(err));
    }
  }

  input(data: Uint8Array<ArrayBuffer>) {
    if (!this.ready) return;
    for (let at = 0; at < data.length; at += MAX_INPUT_BYTES) {
      this.socket?.send(data.subarray(at, at + MAX_INPUT_BYTES));
    }
  }

  resize(cols: number, rows: number) {
    if (this.ready) this.send({ type: 'resize', cols, rows });
  }

  private listen(socket: WebSocket, ticket: string) {
    this.socket = socket;
    socket.binaryType = 'arraybuffer';
    // in a message, not in the url, which the proxies log
    socket.onopen = () => this.send({ type: 'auth', ticket });
    socket.onclose = () => this.end('lost');
    socket.onmessage = ({ data }: MessageEvent<ArrayBuffer | string>) => {
      if (this.ended) return;
      if (typeof data !== 'string') {
        this.handlers.onOutput(new Uint8Array(data));
        return;
      }
      const message = JSON.parse(data) as { type?: string; reason?: string };
      if (message.type === 'ready') {
        this.ready = true;
        this.handlers.onReady();
      } else if (message.type === 'exit') {
        const reason = message.reason ?? '';
        this.end(SERVER_ENDS.has(reason) ? (reason as ShellEnd) : 'failed');
      }
    };
  }

  private send(message: object) {
    this.socket?.send(JSON.stringify(message));
  }

  private end(why: ShellEnd) {
    if (this.ended) return;
    this.leave();
    this.handlers.onEnd(why);
  }

  private leave() {
    this.ended = true;
    this.ready = false;
    this.socket?.close();
  }
}

// Why the API did not open the shell
function endOf(err: unknown): ShellEnd {
  switch (axios.isAxiosError(err) ? err.response?.status : undefined) {
    case 403:
      return 'forbidden';
    case 404:
      return 'notFound';
    case 429:
      return 'tooMany';
    case 503:
      return 'unavailable';
    default:
      return 'failed';
  }
}
