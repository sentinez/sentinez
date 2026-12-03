export { cn } from 'cn';

/** The items of a list typed one per line or comma separated */
export const splitList = (text: string) => text.split(/[\s,]+/).filter(Boolean);
