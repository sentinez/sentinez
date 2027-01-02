import { Suspense } from 'react';

import Loading from './loading';
import View from './view';

export default function Page() {
  return (
    // the view reads the query of the url, unknown while building the page
    <Suspense fallback={<Loading />}>
      <View />
    </Suspense>
  );
}
