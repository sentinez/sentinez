import { notFound } from '@/lib/navigation-server';
import View from './view';

export default async function Page({ params }: { params: Promise<{ year: string }> }) {
  const year = Number((await params).year);
  if (!Number.isInteger(year) || year < 1 || year > 9999) notFound();
  return <View year={year} />;
}
