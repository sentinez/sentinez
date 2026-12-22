'use client';

import { useState } from 'react';
import { useTranslations } from 'next-intl';

import type { Bot } from '@sentinez/proto/sentinez/types/observe/v1/bot';
import { Button } from '@sentinez/ui/components/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@sentinez/ui/components/dialog';
import type { UpdateMask } from '@/lib/api/mask';
import { updateBot } from '@/lib/api/security';
import { toast } from '@/lib/toast';
import { BotFields, botFormOf, botOf, validateBotForm, type BotFormValue } from './bot-fields';

// the fields the form edits, in lowerCamelCase as the JSON of the mask
// names them
const UPDATE_MASK: UpdateMask = [
  'name',
  'provider',
  'description',
  'url',
  'tags',
  'userAgents',
  'ips',
];

interface Props {
  bot: Bot;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The fields are shown, not edited: who is not a super admin */
  readOnly: boolean;
  onSaved: () => void;
}

/** The fields of a known bot, in a popup */
export function BotDialog({ open, onOpenChange, ...props }: Props) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[90dvh] flex-col sm:max-w-2xl sm:p-6">
        {/* Mounted as it opens: the form starts from the bot again */}
        <BotForm {...props} onClose={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  );
}

function BotForm({
  bot,
  readOnly,
  onSaved,
  onClose,
}: Pick<Props, 'bot' | 'readOnly' | 'onSaved'> & { onClose: () => void }) {
  const t = useTranslations('BotDirectory');
  const tc = useTranslations('Common');
  const [form, setForm] = useState<BotFormValue>(() => botFormOf(bot));
  const [saving, setSaving] = useState(false);
  const patchForm = (patch: Partial<BotFormValue>) => setForm((f) => ({ ...f, ...patch }));

  const handleSave = async () => {
    const error = validateBotForm(form, t);
    if (error) {
      toast.error(error);
      return;
    }

    setSaving(true);
    try {
      await updateBot({ id: bot.id, bot: botOf(form, bot.id), updateMask: UPDATE_MASK });
      toast.success(t('updated'));
      onSaved();
      onClose();
    } catch {
      toast.error(t('saveFailed'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <DialogHeader>
        <DialogTitle>{readOnly ? bot.name : t('editTitle')}</DialogTitle>
        <DialogDescription>{t('detailSubtitle')}</DialogDescription>
      </DialogHeader>
      {/* padded: the focus ring of a field is not cut by the scroll */}
      <div className="-mx-1 min-h-0 flex-1 overflow-y-auto p-1">
        <BotFields value={form} onChange={patchForm} readOnly={readOnly} />
      </div>
      {!readOnly && (
        <DialogFooter className="sm:-mx-6 sm:-mb-6">
          <Button variant="secondary" onClick={onClose}>
            {tc('cancel')}
          </Button>
          <Button disabled={saving} onClick={handleSave}>
            {saving ? tc('saving') : tc('save')}
          </Button>
        </DialogFooter>
      )}
    </>
  );
}
