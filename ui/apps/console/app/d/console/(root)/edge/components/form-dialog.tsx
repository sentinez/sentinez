'use client';

import { useState } from 'react';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@sentinez/ui/components/dialog';
import { handleStatusError } from '@/lib/error-handler';
import { toast } from '@/lib/toast';

/**
 * Runs the call of a form: saving while it runs, its success toasted, its
 * error toasted as its status; resolves whether it succeeded
 */
export function useSubmit() {
  const te = useTranslations('Errors');
  const [saving, setSaving] = useState(false);

  async function submit(call: () => Promise<unknown>, success: string): Promise<boolean> {
    try {
      setSaving(true);
      await call();
      toast.success(success);
      return true;
    } catch (err) {
      handleStatusError(err, te);
      return false;
    } finally {
      setSaving(false);
    }
  }

  return { saving, submit };
}

/**
 * A form in a dialog wider than the stock one (its fields side by side need
 * the room): its title, description and fields, then its footer (extra
 * buttons, Cancel, the submit button). The submit is refused with a toast of
 * validate()'s error, if any.
 */
export function FormDialog({
  open,
  onOpenChange,
  trigger,
  title,
  description,
  submitLabel,
  saving,
  validate,
  onSubmit,
  footer,
  children,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The button that opens it, if any */
  trigger?: React.ReactNode;
  title: string;
  description: string;
  /** Save by default */
  submitLabel?: string;
  saving: boolean;
  validate: () => string | null;
  onSubmit: () => void;
  /** Before Cancel, at the start of the footer */
  footer?: React.ReactNode;
  children: React.ReactNode;
}) {
  const tc = useTranslations('Common');

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const error = validate();
    if (error) toast.error(error);
    else onSubmit();
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      {trigger && <DialogTrigger asChild>{trigger}</DialogTrigger>}
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-xl sm:p-6">
        <form onSubmit={handleSubmit} className="grid gap-5">
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>{description}</DialogDescription>
          </DialogHeader>
          {children}
          <DialogFooter>
            {footer}
            <Button
              type="button"
              variant="outline"
              className="cursor-pointer"
              onClick={() => onOpenChange(false)}
            >
              {tc('cancel')}
            </Button>
            <Button type="submit" className="cursor-pointer" disabled={saving}>
              {saving ? tc('saving') : (submitLabel ?? tc('save'))}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
