import { HomePage } from '@/components/home/home-page';
import { homeMetadata } from '@/lib/metadata';

export const metadata = homeMetadata('vi');

export default function Page() {
  return <HomePage lang="vi" />;
}
