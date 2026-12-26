// Renders the package docs. They come from files written by others and are
// inserted as HTML: only the markup of markdown goes through.
import { Marked } from 'marked';

const ESCAPES: Record<string, string> = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
};

const escapeHtml = (s: string) => s.replace(/[&<>"']/g, (c) => ESCAPES[c]);

// What a url may start with. A list of what is allowed: a scheme can be
// spelled with entities (`javascript&#58;`), which only the browser decodes
const SAFE_URL = /^(https?:\/\/|mailto:|[/#.])/i;

const markdown = new Marked({
  renderer: {
    // raw HTML, a block or inline: shown as it is written
    html: ({ text }) => escapeHtml(text),
    // false: the default renderer
    link({ href, tokens }) {
      return SAFE_URL.test(href) ? false : this.parser.parseInline(tokens);
    },
    image: ({ href, text }) => (SAFE_URL.test(href) ? false : escapeHtml(text)),
  },
});

/** The HTML of a markdown text, safe to insert in a page */
export const renderMarkdown = (text: string): string =>
  markdown.parse(text, { async: false }) as string;
