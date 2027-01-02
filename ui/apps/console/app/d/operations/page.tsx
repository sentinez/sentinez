import { redirect } from '@/lib/navigation-server';

export default async function Page() {
  redirect('/d/operations/shell');
}
