import { redirect } from '@/lib/navigation-server';

export default function Page() {
  redirect('/auth');
}
