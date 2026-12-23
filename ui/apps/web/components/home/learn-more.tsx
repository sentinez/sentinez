import Image, { type StaticImageData } from 'next/image';
import Link from 'next/link';

import { docHref } from '@/lib/docs';

import cityOrbit from './photos/city-orbit.webp';
import eniac from './photos/eniac.webp';
import circuit from './photos/circuit.webp';
import vault from './photos/vault.webp';

const TOPICS: { title: string; text: string; slug: string; photo: StaticImageData }[] = [
  {
    title: 'Architecture',
    text: 'The services, and the path of a request through them.',
    slug: '01-architecture',
    photo: eniac,
  },
  {
    title: 'Edge proxy',
    text: 'Where traffic arrives, and the order of the checks it meets.',
    slug: '03-edge',
    photo: cityOrbit,
  },
  {
    title: 'Rule engine',
    text: 'Your own expressions, beside the OWASP Core Rule Set.',
    slug: '04-rule-engine',
    photo: vault,
  },
  {
    title: 'eBPF dataplane',
    text: 'Blocking addresses in the kernel, before the proxy sees them.',
    slug: '05-dataplane-ebpf',
    photo: circuit,
  },
];

/** The engineering pages to start with, each under a photo */
export function LearnMore() {
  return (
    <section aria-labelledby="learn-more" className="px-(--page-margin) pt-20 md:pt-28">
      <h2 id="learn-more" className="border-y py-4 text-sm font-semibold">
        Learn more
      </h2>
      <ul className="grid gap-x-4 gap-y-10 pt-8 sm:grid-cols-2 lg:grid-cols-4">
        {TOPICS.map(({ title, text, slug, photo }) => (
          <li key={slug}>
            <Link href={docHref('en', slug)} className="group block">
              <div className="aspect-[4/3] overflow-hidden rounded-sm sm:aspect-[4/5]">
                <Image
                  src={photo}
                  alt=""
                  sizes="(min-width: 1024px) 25vw, (min-width: 640px) 50vw, 100vw"
                  className="size-full object-cover transition-transform duration-500 group-hover:scale-[1.03] motion-reduce:transition-none"
                />
              </div>
              <h3 className="mt-5 font-['Phudu',sans-serif] text-xl font-semibold group-hover:text-(--brand)">
                {title}
              </h3>
              <p className="mt-1.5 text-sm leading-relaxed text-muted-foreground">{text}</p>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
