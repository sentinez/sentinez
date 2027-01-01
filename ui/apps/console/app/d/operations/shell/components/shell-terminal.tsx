'use client';

import { useEffect, useRef } from 'react';
import type { ITheme, Terminal } from '@xterm/xterm';
import '@xterm/xterm/css/xterm.css';

import { newShell, type ShellEnd } from '@/lib/edge-shell';

const FONT_SIZE = 13;
// Dragging the edge of the window resizes at each frame: the shell follows
// once it stops
const RESIZE_MILLIS = 100;

interface Props {
  /** The name of the edge */
  node: string;
  /** Closes the shell; its output stays */
  signal: AbortSignal;
  label: string;
  onReady: () => void;
  onEnd: (why: ShellEnd) => void;
}

/**
 * A terminal on a new shell of the edge, for the life of the component: give
 * it another key for another shell.
 */
export function ShellTerminal({ node, signal, label, onReady, onEnd }: Props) {
  const box = useRef<HTMLDivElement>(null);

  // the last ones given, without a new shell for a new function
  const handlers = useRef({ onReady, onEnd });
  useEffect(() => {
    handlers.current = { onReady, onEnd };
  });

  useEffect(() => {
    const unmounted = new AbortController();
    void start(box.current!, node, {
      closed: AbortSignal.any([signal, unmounted.signal]),
      unmounted: unmounted.signal,
      onReady: () => handlers.current.onReady(),
      onEnd: (why) => handlers.current.onEnd(why),
    });
    return () => unmounted.abort();
  }, [node, signal]);

  return <div ref={box} role="group" aria-label={label} className="size-full" />;
}

type Session = {
  /** The shell is to close */
  closed: AbortSignal;
  /** The terminal is to go */
  unmounted: AbortSignal;
  onReady: () => void;
  onEnd: (why: ShellEnd) => void;
};

async function start(box: HTMLElement, node: string, session: Session) {
  const family = getComputedStyle(box).getPropertyValue('--font-mono') || 'monospace';
  // in the browser only, with the page; the cells are measured on the font
  const [{ Terminal }, { FitAddon }] = await Promise.all([
    import('@xterm/xterm'),
    import('@xterm/addon-fit'),
    document.fonts.load(`${FONT_SIZE}px ${family}`).catch(() => undefined),
  ]);
  if (session.unmounted.aborted) return;

  const term = new Terminal({
    fontFamily: family,
    fontSize: FONT_SIZE,
    cursorBlink: true,
    // the colors of the programs are made for a dark background
    minimumContrastRatio: 4.5,
    theme: themeOf(),
  });
  session.unmounted.addEventListener('abort', () => term.dispose());
  const fit = new FitAddon();
  term.loadAddon(fit);
  term.open(box);
  fit.fit();

  const shell = await newShell(node, {
    onReady: () => {
      shell.resize(term.cols, term.rows);
      term.focus();
      session.onReady();
    },
    onOutput: (data) => term.write(data),
    onEnd: (why) => {
      freeze(term);
      session.onEnd(why);
    },
  });
  if (session.unmounted.aborted) return;
  session.closed.addEventListener('abort', () => freeze(term), { once: true });

  const utf8 = new TextEncoder();
  term.onData((data) => shell.input(utf8.encode(data)));
  term.onBinary((data) => shell.input(Uint8Array.from(data, (c) => c.charCodeAt(0))));
  term.onResize(({ cols, rows }) => shell.resize(cols, rows));

  let timer: ReturnType<typeof setTimeout> | undefined;
  const observer = new ResizeObserver(() => {
    clearTimeout(timer);
    timer = setTimeout(() => fit.fit(), RESIZE_MILLIS);
  });
  observer.observe(box);
  // next-themes puts .dark on <html> after the effects of this component ran:
  // the class is watched, not useTheme
  const themes = new MutationObserver(() => {
    term.options.theme = themeOf();
  });
  themes.observe(document.documentElement, { attributeFilter: ['class'] });
  session.unmounted.addEventListener('abort', () => {
    clearTimeout(timer);
    themes.disconnect();
    observer.disconnect();
  });

  if (!session.closed.aborted) await shell.connect(node, session.closed);
}

// Nobody reads what is typed anymore
function freeze(term: Terminal) {
  term.options.disableStdin = true;
  term.options.cursorBlink = false;
}

// The colors of the console; the 16 of the programs stay those of xterm
function themeOf(): ITheme {
  const style = getComputedStyle(document.documentElement);
  const color = (name: string) => style.getPropertyValue(name).trim();
  return {
    background: color('--background'),
    foreground: color('--foreground'),
    cursor: color('--foreground'),
    cursorAccent: color('--background'),
    selectionBackground: color('--chart-1'),
    selectionForeground: 'black',
  };
}
