'use client';

import type { ComponentProps } from 'react';
import Link from 'next/link';
import { SiteFooter } from '@sentinez/ui/core/site-footer';

import { docHref, type Lang } from '@/lib/lang';
import { CONSOLE_URL } from '@/lib/links';

type FooterText = { product: string; engineering: string } & Pick<
  ComponentProps<typeof SiteFooter>,
  'tagline' | 'description' | 'sourceTitle' | 'rights' | 'gophersCredit'
>;

const TEXT: Record<Lang, FooterText> = {
  // the shared footer is in English by default
  en: { product: 'Product', engineering: 'Engineering' },
  // the words of the console's footer
  vi: {
    product: 'Sản phẩm',
    engineering: 'Kỹ thuật',
    tagline: ['Luôn cảnh giác.', 'Thấy rõ những gì chạm tới origin.'],
    description: 'Một phòng thí nghiệm nhỏ cho một edge an toàn hơn.',
    sourceTitle: 'Mã nguồn',
    rights: 'Bảo lưu mọi quyền',
    gophersCredit: 'Gophers của Egon Elbre · CC0',
  },
};

/**
 * The shared footer, with the site's links: a client component for next/link;
 * contentClassName overrides the classes of its content, e.g. its margins.
 */
export function Footer({ lang, contentClassName }: { lang: Lang; contentClassName?: string }) {
  const { product, engineering, ...texts } = TEXT[lang];
  const columns = [
    {
      title: product,
      links: [
        { href: CONSOLE_URL, label: 'Console' },
        { href: docHref(lang, ''), label: engineering },
      ],
    },
  ];
  return (
    <SiteFooter
      {...texts}
      columns={columns}
      linkComponent={Link}
      contentClassName={contentClassName}
    />
  );
}
