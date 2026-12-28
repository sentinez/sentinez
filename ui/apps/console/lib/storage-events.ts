/**
 * The subscribe of a useSyncExternalStore over localStorage: `event`, fired
 * on window by this tab when it writes, and `storage`, a write of another tab.
 */
export function storageSubscriber(event: string) {
  return (onChange: () => void) => {
    window.addEventListener(event, onChange);
    window.addEventListener('storage', onChange);
    return () => {
      window.removeEventListener(event, onChange);
      window.removeEventListener('storage', onChange);
    };
  };
}

/** The list of strings stored as JSON; empty when there is none, or no list */
export function parseStringList(raw: string | null): string[] {
  try {
    const values: unknown = JSON.parse(raw ?? '[]');
    return Array.isArray(values) ? values.filter((v) => typeof v === 'string') : [];
  } catch {
    return [];
  }
}
