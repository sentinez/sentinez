import type { LucideIcon } from 'lucide-react';

/** The content of a page whose data the API does not serve yet */
export function ComingSoon({ icon: Icon, text }: { icon: LucideIcon; text: string }) {
  return (
    <div className="flex flex-col items-center gap-3 rounded-xl border border-dashed px-4 py-16 text-center text-sm text-muted-foreground">
      <Icon className="size-6" aria-hidden />
      {text}
    </div>
  );
}
