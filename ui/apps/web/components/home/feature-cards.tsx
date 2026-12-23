import Link from 'next/link';
import { ArrowRight, ArrowUpRight } from 'lucide-react';

import { docHref, type Lang } from '@/lib/lang';
import { CONSOLE_URL, MIRROR_URL, SOURCE_URL } from '@/lib/links';

type Target = { label: string; href: string };
type Feature = {
  title: string;
  text: string;
  /** What to read further, each a row of the card */
  links: Target[];
  action: Target;
};

const FEATURES: Record<Lang, Feature[]> = {
  en: [
    {
      title: 'Watch your traffic in the console',
      text: 'See what reaches your origin and what was stopped on the way. Write the rules and rate limits that decide it.',
      links: [{ label: 'How the console is built', href: docHref('en', '10-ui') }],
      action: { label: 'Open the console', href: CONSOLE_URL },
    },
    {
      title: 'Filter requests at the edge',
      text: 'The edge takes HTTPS from the internet, over HTTP/3 too, and passes on only the requests that clear every check.',
      links: [
        { label: 'Edge proxy', href: docHref('en', '03-edge') },
        { label: 'Rules and WAF', href: docHref('en', '04-rule-engine') },
      ],
      action: { label: 'Get started', href: docHref('en', '02-getting-started') },
    },
    {
      title: 'Run it yourself, read all of it',
      text: 'Sentinéz is written in Go under the Apache 2.0 license. It is still in beta: expect changes before version 1.0.',
      links: [
        { label: 'GitLab mirror', href: MIRROR_URL },
        { label: 'Known issues', href: docHref('en', '12-known-issues') },
      ],
      action: { label: 'View on GitHub', href: SOURCE_URL },
    },
  ],
  vi: [
    {
      title: 'Theo dõi lưu lượng trong console',
      text: 'Xem những gì đến được origin và những gì bị chặn trên đường. Viết các rule và rate limit quyết định điều đó.',
      links: [{ label: 'Console được xây dựng thế nào', href: docHref('vi', '10-ui') }],
      action: { label: 'Mở console', href: CONSOLE_URL },
    },
    {
      title: 'Lọc request ngay tại edge',
      text: 'Edge nhận HTTPS từ internet, cả qua HTTP/3, và chỉ chuyển tiếp những request vượt qua mọi bước kiểm tra.',
      links: [
        { label: 'Edge proxy', href: docHref('vi', '03-edge') },
        { label: 'Rule và WAF', href: docHref('vi', '04-rule-engine') },
      ],
      action: { label: 'Bắt đầu', href: docHref('vi', '02-getting-started') },
    },
    {
      title: 'Tự vận hành, đọc toàn bộ mã nguồn',
      text: 'Sentinéz viết bằng Go, theo giấy phép Apache 2.0. Dự án vẫn ở bản beta: sẽ còn thay đổi trước phiên bản 1.0.',
      links: [
        { label: 'Bản sao trên GitLab', href: MIRROR_URL },
        { label: 'Vấn đề đã biết', href: docHref('vi', '12-known-issues') },
      ],
      action: { label: 'Xem trên GitHub', href: SOURCE_URL },
    },
  ],
};

const LABEL: Record<Lang, string> = {
  en: 'What Sentinéz does',
  vi: 'Sentinéz làm được gì',
};

/** A link within the site, or out of it, with the arrow that says which */
function TargetLink({ target, className }: { target: Target; className: string }) {
  const outside = target.href.startsWith('http');
  const Arrow = outside ? ArrowUpRight : ArrowRight;
  const Anchor = outside ? 'a' : Link;
  return (
    <Anchor href={target.href} className={className}>
      {target.label}
      <Arrow className="size-4 shrink-0" aria-hidden />
    </Anchor>
  );
}

/** What Sentinéz does, in three cards */
export function FeatureCards({ lang }: { lang: Lang }) {
  return (
    <section aria-label={LABEL[lang]} className="grid gap-4 px-(--page-margin) lg:grid-cols-3">
      {FEATURES[lang].map(({ title, text, links, action }) => (
        <article key={title} className="flex flex-col rounded-2xl bg-muted p-6 md:p-8">
          <h2 className="font-['Phudu',sans-serif] text-2xl leading-tight font-semibold text-balance">
            {title}
          </h2>
          <p className="mt-4 mb-12 max-w-prose leading-relaxed lg:mb-24">{text}</p>
          <ul className="mt-auto">
            {links.map((link) => (
              <li key={link.href} className="border-t border-foreground/15">
                <TargetLink
                  target={link}
                  className="flex min-h-12 items-center justify-between gap-4 text-sm hover:text-(--brand)"
                />
              </li>
            ))}
          </ul>
          <TargetLink
            target={action}
            className="mt-2 flex h-11 items-center justify-center gap-2 rounded-lg bg-foreground/10 font-medium transition-colors hover:bg-(--brand) hover:text-background"
          />
        </article>
      ))}
    </section>
  );
}
