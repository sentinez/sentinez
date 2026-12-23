import Image, { type StaticImageData } from 'next/image';
import Link from 'next/link';

import { docHref, type Lang } from '@/lib/lang';

import cityOrbit from './photos/city-orbit.webp';
import eniac from './photos/eniac.webp';
import circuit from './photos/circuit.webp';
import vault from './photos/vault.webp';

type Topic = { slug: string; photo: StaticImageData } & Record<
  Lang,
  { title: string; text: string }
>;

const TOPICS: Topic[] = [
  {
    slug: '01-architecture',
    photo: eniac,
    en: {
      title: 'Architecture',
      text: 'The services, and the path of a request through them.',
    },
    vi: {
      title: 'Kiến trúc',
      text: 'Các service, và đường đi của một request qua chúng.',
    },
  },
  {
    slug: '03-edge',
    photo: cityOrbit,
    en: {
      title: 'Edge proxy',
      text: 'Where traffic arrives, and the order of the checks it meets.',
    },
    vi: {
      title: 'Edge proxy',
      text: 'Nơi lưu lượng đi vào, và thứ tự các bước kiểm tra nó gặp.',
    },
  },
  {
    slug: '04-rule-engine',
    photo: vault,
    en: {
      title: 'Rule engine',
      text: 'Your own expressions, beside the OWASP Core Rule Set.',
    },
    vi: {
      title: 'Rule engine',
      text: 'Biểu thức của riêng bạn, bên cạnh OWASP Core Rule Set.',
    },
  },
  {
    slug: '05-dataplane-ebpf',
    photo: circuit,
    en: {
      title: 'eBPF dataplane',
      text: 'Blocking addresses in the kernel, before the proxy sees them.',
    },
    vi: {
      title: 'Dataplane eBPF',
      text: 'Chặn địa chỉ ngay trong kernel, trước khi proxy nhìn thấy.',
    },
  },
];

const HEADING: Record<Lang, string> = { en: 'Learn more', vi: 'Tìm hiểu thêm' };

/** The engineering pages to start with, each under a photo */
export function LearnMore({ lang }: { lang: Lang }) {
  return (
    <section aria-labelledby="learn-more" className="px-(--page-margin) pt-20 md:pt-28">
      <h2 id="learn-more" className="border-y py-4 text-sm font-semibold">
        {HEADING[lang]}
      </h2>
      <ul className="grid gap-x-4 gap-y-10 pt-8 sm:grid-cols-2 lg:grid-cols-4">
        {TOPICS.map(({ slug, photo, [lang]: { title, text } }) => (
          <li key={slug}>
            <Link href={docHref(lang, slug)} className="group block">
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
