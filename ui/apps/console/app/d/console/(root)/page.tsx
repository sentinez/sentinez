import { redirect } from '@/lib/navigation-server';
import { CONSOLE_HOME_PATH } from '@/lib/session';

export default async function Page() {
  redirect(CONSOLE_HOME_PATH);
}
