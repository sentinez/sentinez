'use client';

import { useMemo } from 'react';
import { DownloadIcon } from 'lucide-react';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@sentinez/ui/components/dialog';
import { Dashboard } from '@sentinez/proto/sentinez/apps/analytic/v1/model';
import { CodeBlock } from '@/components/code-block';
import { CopyTextButton } from '@/components/copy-button';
import { downloadText, fileNameOf } from '@/lib/download';

// The JSON of a dashboard, in the form the API takes it: its name,
// description and charts, not their data. What ties it to a domain (its id
// and owner) is left out, so that it can be used for another one.
function jsonOf({ name, description, layout }: Dashboard): string {
  const dashboard = Dashboard.toJSON(Dashboard.fromPartial({ name, description, layout }));
  return JSON.stringify(dashboard, null, 2);
}

interface Props {
  dashboard: Dashboard;
  onClose: () => void;
}

/** The JSON of a dashboard: to review, then copy or download */
export function ExportDialog({ dashboard, onClose }: Props) {
  const t = useTranslations('Dashboard');
  const json = useMemo(() => jsonOf(dashboard), [dashboard]);
  const fileName = `${fileNameOf(dashboard.name) || 'dashboard'}.json`;

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      {/* The JSON scrolls, the header and the actions stay in sight */}
      <DialogContent className="flex max-h-[90dvh] flex-col sm:max-w-2xl">
        <DialogHeader className="min-w-0 pr-8">
          <DialogTitle>{t('exportTitle')}</DialogTitle>
          <DialogDescription className="wrap-break-word">
            {t('exportDescription', { file: fileName })}
          </DialogDescription>
        </DialogHeader>
        <CodeBlock
          value={json}
          tabIndex={0}
          aria-label={fileName}
          className="max-h-none min-h-0 flex-1"
        />
        <DialogFooter className="shrink-0">
          <CopyTextButton text={json} variant="outline" />
          <Button onClick={() => downloadText(fileName, `${json}\n`, 'application/json')}>
            <DownloadIcon />
            {t('download')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
