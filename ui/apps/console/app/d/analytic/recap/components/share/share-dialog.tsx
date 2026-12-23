'use client';

import { type ReactNode, useEffect, useState } from 'react';
import { Copy, Download, LoaderCircle, Share2 } from 'lucide-react';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@sentinez/ui/components/dialog';
import { Skeleton } from '@sentinez/ui/components/skeleton';
import { cn } from '@sentinez/ui/lib/utils';
import { CARD_ACTION_CLASS } from '@/components/card-grid';
import { DIALOG_OPEN_MILLIS, sleep } from '@/lib/delays';
import { downloadBlob, fileNameOf } from '@/lib/download';
import { toast } from '@/lib/toast';
import { drawPosters } from './poster';
import { SLIDE_KINDS, type Slide, type SlidesSource, textOf, useSlides } from './slides';

interface Props {
  /** An icon only, over the link of a card */
  compact?: boolean;
  /** The SharePanel, mounted once the dialog is open */
  children: ReactNode;
}

/** The button sharing a recap as images, and its dialog */
export function ShareDialog({ compact, children }: Props) {
  const t = useTranslations('Recap.share');

  return (
    <Dialog>
      <DialogTrigger asChild>
        {compact ? (
          <Button
            variant="ghost"
            size="icon"
            className={CARD_ACTION_CLASS}
            aria-label={t('title')}
            title={t('title')}
          >
            <Share2 />
          </Button>
        ) : (
          <Button variant="outline" size="sm">
            <Share2 aria-hidden />
            {t('open')}
          </Button>
        )}
      </DialogTrigger>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t('title')}</DialogTitle>
          <DialogDescription>{t('description')}</DialogDescription>
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  );
}

const PREVIEW_CLASS = 'aspect-9/16 h-[min(60dvh,36rem)] shrink-0 rounded-lg';

const PANEL_CLASS = 'flex flex-col items-center gap-4 sm:flex-row sm:items-stretch sm:gap-6';
const THUMBNAILS_CLASS = 'grid w-full grid-cols-5 content-start gap-2 sm:grid-cols-3';

/** The place of the large image while there is none yet */
function PreviewLoading() {
  const t = useTranslations('Recap.share');
  return (
    <div
      role="status"
      className={cn(
        PREVIEW_CLASS,
        'flex flex-col items-center justify-center gap-3 bg-muted text-sm text-muted-foreground',
      )}
    >
      <LoaderCircle className="size-7 animate-spin" aria-hidden />
      {t('drawing')}
    </div>
  );
}

/** A SharePanel whose recap is being fetched */
export function SharePanelLoading() {
  return (
    <div className={PANEL_CLASS}>
      <PreviewLoading />
      <div className={THUMBNAILS_CLASS}>
        {SLIDE_KINDS.map((kind) => (
          <Skeleton key={kind} className="aspect-9/16 w-full" />
        ))}
      </div>
    </div>
  );
}

interface Poster {
  slide: Slide;
  file: File;
  url: string;
}

/** The images of slides, each added once drawn; made anew with the slides */
function usePosters(slides: Slide[]) {
  const [posters, setPosters] = useState<Poster[]>([]);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let stale = false;
    const drawn: Poster[] = [];
    const draw = async () => {
      // not during the opening of the dialog, which it would make stutter
      await sleep(DIALOG_OPEN_MILLIS);
      if (stale) return;
      for await (const blob of drawPosters(slides)) {
        if (stale) return;
        const slide = slides[drawn.length];
        if (!slide) return;
        const name = `${fileNameOf(`recap ${slide.period} ${slide.kind}`)}.png`;
        const file = new File([blob], name, { type: blob.type });
        drawn.push({ slide, file, url: URL.createObjectURL(file) });
        setPosters([...drawn]);
        setFailed(false);
      }
    };
    draw().catch(() => {
      if (!stale) setFailed(true);
    });
    return () => {
      stale = true;
      drawn.forEach((p) => URL.revokeObjectURL(p.url));
    };
  }, [slides]);

  return { posters, failed };
}

const canShare = (file: File) => !!navigator.canShare?.({ files: [file] });
const canCopy = () => typeof ClipboardItem !== 'undefined' && !!navigator.clipboard?.write;

/** The images of a recap, one of them large, and what to do with it */
export function SharePanel(source: SlidesSource) {
  const t = useTranslations('Recap.share');
  const slides = useSlides(source);
  const { posters, failed } = usePosters(slides);
  const [index, setIndex] = useState(0);
  const poster = posters[index];

  const share = async (file: File) => {
    try {
      await navigator.share({ files: [file] });
    } catch (err) {
      // closed without sharing
      if (err instanceof DOMException && err.name === 'AbortError') return;
      toast.error(t('shareFailed'));
    }
  };
  const copy = async (file: File) => {
    try {
      await navigator.clipboard.write([new ClipboardItem({ [file.type]: file })]);
      toast.success(t('imageCopied'));
    } catch {
      toast.error(t('copyFailed'));
    }
  };

  return (
    <div className={PANEL_CLASS}>
      {poster ? (
        // eslint-disable-next-line @next/next/no-img-element -- drawn here, nothing to optimize
        <img
          src={poster.url}
          alt={textOf(poster.slide)}
          decoding="async"
          className={PREVIEW_CLASS}
        />
      ) : failed ? (
        <p
          role="alert"
          className={cn(
            PREVIEW_CLASS,
            'flex items-center justify-center bg-muted p-4 text-center text-sm text-muted-foreground',
          )}
        >
          {t('drawFailed')}
        </p>
      ) : (
        <PreviewLoading />
      )}
      <div className="flex w-full min-w-0 flex-1 flex-col justify-between gap-4">
        <div className={THUMBNAILS_CLASS}>
          {slides.map((slide, i) => (
            <button
              key={slide.kind}
              type="button"
              aria-pressed={i === index}
              onClick={() => setIndex(i)}
              className="group flex min-w-0 flex-col gap-1 text-xs outline-none"
            >
              <span
                className={cn(
                  'block aspect-9/16 w-full overflow-hidden rounded-md ring-offset-2 ring-offset-popover group-focus-visible:ring-2 group-focus-visible:ring-ring',
                  i === index && 'ring-2 ring-primary',
                )}
              >
                {posters[i] ? (
                  // eslint-disable-next-line @next/next/no-img-element -- as above
                  <img src={posters[i].url} alt="" decoding="async" className="size-full" />
                ) : (
                  <Skeleton className="size-full" />
                )}
              </span>
              <span className="w-full truncate text-center text-muted-foreground">
                {t(`slide.${slide.kind}`)}
              </span>
            </button>
          ))}
        </div>
        <div className="flex flex-col gap-2">
          {poster && canShare(poster.file) && (
            <Button onClick={() => void share(poster.file)}>
              <Share2 aria-hidden />
              {t('send')}
            </Button>
          )}
          <Button
            variant={poster && canShare(poster.file) ? 'outline' : 'default'}
            disabled={!poster}
            onClick={() => poster && downloadBlob(poster.file.name, poster.file)}
          >
            <Download aria-hidden />
            {t('download')}
          </Button>
          {poster && canCopy() && (
            <Button variant="outline" onClick={() => void copy(poster.file)}>
              <Copy aria-hidden />
              {t('copyImage')}
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}
