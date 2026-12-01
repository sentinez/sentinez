import { asciiOf } from '@/lib/ascii';

/** Saves text as a file, in the browser */
export function downloadText(name: string, text: string, type: string) {
  const url = URL.createObjectURL(new Blob([text], { type }));
  const link = document.createElement('a');
  link.href = url;
  link.download = name;
  link.click();
  URL.revokeObjectURL(url);
}

/** text made a file name: lower case ASCII, its words joined by dashes */
export const fileNameOf = (text: string) =>
  asciiOf(text)
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
