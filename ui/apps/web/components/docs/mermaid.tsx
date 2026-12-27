'use client';

import { useEffect, useId, useState } from 'react';
import { useTheme } from 'next-themes';

/** Draws source as an SVG; mermaid is only loaded by the pages with a diagram */
async function draw(id: string, source: string, dark: boolean) {
  const [{ default: mermaid }] = await Promise.all([
    import('mermaid'),
    // the boxes are sized to their text
    document.fonts.ready,
  ]);
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: 'strict',
    suppressErrorRendering: true,
    theme: dark ? 'dark' : 'neutral',
    fontFamily: getComputedStyle(document.body).fontFamily,
  });
  return (await mermaid.render(id, source)).svg;
}

/** A mermaid diagram of a doc, on the theme; its source until it is drawn */
export function Mermaid({ source }: { source: string }) {
  // an id CSS selectors take
  const id = `mermaid-${useId().replace(/[^\w-]/g, '')}`;
  const { resolvedTheme } = useTheme();
  const [svg, setSvg] = useState('');

  useEffect(() => {
    if (!resolvedTheme) return;
    let stale = false;
    draw(id, source, resolvedTheme === 'dark').then(
      (drawn) => {
        if (!stale) setSvg(drawn);
      },
      (err) => console.error('mermaid:', err),
    );
    return () => {
      stale = true;
    };
  }, [id, source, resolvedTheme]);

  if (!svg) {
    return (
      <pre className="my-6 overflow-x-auto rounded-xl border p-4 font-mono text-[13px] leading-6">
        {source}
      </pre>
    );
  }
  return (
    <div
      className="my-6 overflow-x-auto rounded-xl border p-4 [&>svg]:mx-auto"
      dangerouslySetInnerHTML={{ __html: svg }}
    />
  );
}
