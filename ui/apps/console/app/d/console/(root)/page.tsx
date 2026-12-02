import { redirect } from 'next/navigation';

import { CONSOLE_HOME_PATH } from '@/lib/session';

export default async function Page() {
  redirect(CONSOLE_HOME_PATH);
}
