import { FeatureCards } from '@/components/home/feature-cards';
import { HomeHeader } from '@/components/home/home-header';
import { LearnMore } from '@/components/home/learn-more';
import { Footer } from '@/components/footer';
import { Prologue } from '@/components/prologue/prologue';

export default function Page() {
  return (
    // the margin every section keeps to, the film until it widens
    <div className="[--page-margin:1rem] md:[--page-margin:5rem]">
      <HomeHeader />
      <main>
        <h1 className="max-w-7xl px-(--page-margin) pt-8 pb-10 text-[clamp(1.625rem,3.2vw,2.875rem)] leading-[1.2] tracking-tight text-pretty md:pt-12 md:pb-12">
          <span className="font-['Phudu',sans-serif] font-semibold text-(--brand)">
            Intelligent security for the modern web.
          </span>{' '}
          Sentinéz is an open-source proxy that stands in front of your origin and checks each
          request before it gets there.
        </h1>
        <Prologue />
        <FeatureCards />
        <LearnMore />
      </main>
      <Footer contentClassName="px-(--page-margin) md:px-(--page-margin)" />
    </div>
  );
}
