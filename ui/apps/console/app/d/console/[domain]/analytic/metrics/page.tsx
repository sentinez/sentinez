import { redirect } from '@/lib/navigation-server';

export default async function Page({ params }: { params: Promise<{ domain: string }> }) {
  const { domain } = await params;
  redirect(`/d/console/${domain}/analytic/metrics/ingress`);
}
