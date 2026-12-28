import { Metadata } from 'next';
import { getTranslations } from 'next-intl/server';

import { RouteGuard } from '@/components/session-redirect';

import View from './components/view';

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations('Metadata');
  return { title: t('authTitle'), description: t('authDescription') };
}

export default function Layout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <RouteGuard>
      <View>{children}</View>
    </RouteGuard>
  );
}
