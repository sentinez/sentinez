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
