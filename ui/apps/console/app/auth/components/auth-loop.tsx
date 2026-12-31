'use client';

import { useSyncExternalStore } from 'react';
import { Pause, Play } from 'lucide-react';
import { useTranslations } from 'next-intl';

import { useHlsVideo } from '@sentinez/ui/hooks/use-hls-video';

// The HLS files are static, in public/videos: a CDN can serve them from its own
// origin. A new cut goes to a new version folder, as these are cached for good.
// The folder holds master.m3u8 and the first frame, poster.webp.
const FILM = `${process.env.NEXT_PUBLIC_CDN_URL ?? ''}/videos/auth/v1/starry`;

// md, from which the page shows the film (view.tsx): a browser loads the poster
// of a hidden video too
const SHOWN = '(min-width: 48rem)';

function subscribe(onChange: () => void) {
  const media = window.matchMedia(SHOWN);
  media.addEventListener('change', onChange);
  return () => media.removeEventListener('change', onChange);
}

/**
 * The silent, abstract film beside the auth forms, on a loop. The server cannot
 * know the width of the window, so it renders none.
 */
export function AuthLoop() {
  const t = useTranslations('Auth');
  const shown = useSyncExternalStore(
    subscribe,
    () => window.matchMedia(SHOWN).matches,
    () => false,
  );
  const { playing, toggle, videoProps } = useHlsVideo(shown ? `${FILM}/master.m3u8` : undefined);

  return (
    <div className="relative size-full overflow-hidden rounded-2xl bg-[#0a0c1c]">
      {shown && (
        <video
          {...videoProps}
          // decoration: it says nothing the form does not
          aria-hidden="true"
          tabIndex={-1}
          className="size-full object-cover"
          poster={`${FILM}/poster.webp`}
          loop
          muted
        />
      )}
      <button
        type="button"
        aria-label={playing ? t('pauseVideo') : t('playVideo')}
        onClick={toggle}
        className="absolute right-4 bottom-4 flex size-8 cursor-pointer items-center justify-center rounded-lg bg-black/70 text-white transition-colors hover:bg-black focus-visible:outline-2 focus-visible:outline-white"
      >
        {playing ? <Pause className="size-4" /> : <Play className="size-4" />}
      </button>
    </div>
  );
}
