import { FeatureCards } from '@/components/home/feature-cards';
import { HomeHeader } from '@/components/home/home-header';
import { LearnMore } from '@/components/home/learn-more';
import { Footer } from '@/components/footer';
import { Prologue } from '@/components/prologue/prologue';
import type { Lang } from '@/lib/lang';

const TEXT: Record<Lang, { lead: string; rest: string }> = {
  en: {
    lead: 'Intelligent security for the modern web.',
    rest: 'Sentinéz is an open-source proxy that stands in front of your origin and checks each request before it gets there.',
  },
  vi: {
    lead: 'Bảo mật thông minh cho web hiện đại.',
    rest: 'Sentinéz là proxy mã nguồn mở đứng trước origin của bạn và kiểm tra từng request trước khi nó đến nơi.',
  },
};

/** The home page in a language */
export function HomePage({ lang }: { lang: Lang }) {
  const t = TEXT[lang];
  return (
    // the margin every section keeps to, the film until it widens
    <div lang={lang} className="[--page-margin:1rem] md:[--page-margin:5rem]">
      <HomeHeader lang={lang} />
      <main>
        <h1 className="max-w-7xl px-(--page-margin) pt-8 pb-10 text-[clamp(1.625rem,3.2vw,2.875rem)] leading-[1.2] tracking-tight text-pretty md:pt-12 md:pb-12">
          <span className="font-['Phudu',sans-serif] font-semibold text-(--brand)">{t.lead}</span>{' '}
          {t.rest}
        </h1>
        <Prologue lang={lang} />
        <FeatureCards lang={lang} />
        <LearnMore lang={lang} />
      </main>
      <Footer lang={lang} contentClassName="px-(--page-margin) md:px-(--page-margin)" />
    </div>
  );
}
