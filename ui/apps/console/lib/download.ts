import { asciiOf } from '@/lib/ascii';

/** Saves blob as a file, in the browser */
export function downloadBlob(name: string, blob: Blob) {
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = name;
  link.click();
  URL.revokeObjectURL(url);
}

/** Saves text as a file, in the browser */
export function downloadText(name: string, text: string, type: string) {
  downloadBlob(name, new Blob([text], { type }));
}

/** text made a file name: lower case ASCII, its words joined by dashes */
export const fileNameOf = (text: string) =>
  asciiOf(text)
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
