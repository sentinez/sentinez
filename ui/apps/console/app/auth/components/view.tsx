import { ReactNode } from 'react';

import Language from '@/components/language';
import Theme from '@/components/theme';
import { SentinezLogo } from '@sentinez/ui/core/sentinez-logo';

import { AuthLoop } from './auth-loop';

/**
 * The frame of the auth pages: the form on the left, the film on the right,
 * below the form on a tablet, none on a phone. It is in the layout, so the film
 * plays on from one page to another.
 */
export default function View({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-svh flex-col gap-(--gap) p-(--pad) [--bar:--spacing(9)] [--gap:--spacing(8)] [--pad:--spacing(6)] md:[--pad:--spacing(10)] lg:grid lg:grid-cols-2 lg:gap-0 lg:p-0">
      {/* below lg its parts join the one column, where the film comes before
          the last line */}
      <div className="contents lg:flex lg:flex-col lg:gap-4 lg:p-10">
        {/* a @container: Language shows its name when the bar has room */}
        <div className="@container flex h-(--bar) items-center justify-between gap-2">
          <a
            href="#"
            className="sz-logo-trigger flex items-center gap-1 font-bold [font-family:'Phudu',sans-serif]"
          >
            <div className="flex size-6 items-center justify-center rounded-md text-primary-foreground">
              <SentinezLogo size={24} />
            </div>
            <span className="text-(--brand) items-center text-xl">SENTINÉZ</span>
          </a>
          <div className="flex items-center gap-1">
            <Theme />
            <Language />
          </div>
        </div>
        {/* above the film, in the middle of the window: as much is left below it
            as the padding, the bar and the gap take above */}
        <div className="flex flex-1 items-center justify-center md:max-lg:min-h-[calc(100svh-2*(var(--pad)+var(--bar)+var(--gap)))]">
          <div className="w-full max-w-sm">{children}</div>
        </div>
        <p className="text-muted-foreground order-last text-center text-xs lg:order-none lg:text-left">
          © 2025-2026 Sentinéz Labs
        </p>
      </div>
      {/* none on a phone, then below the form, then beside it, as high as the
          window however long the form: the largest 4:5 frame, the shape of the
          film, that fits */}
      <div className="hidden items-center justify-center md:flex lg:sticky lg:top-0 lg:@container-size lg:h-svh lg:p-10">
        <div className="aspect-4/5 w-full max-w-xl lg:w-[min(100cqw,80cqh)] lg:max-w-none">
          <AuthLoop />
        </div>
      </div>
    </div>
  );
}
