import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
  InputGroupText,
} from '@sentinez/ui/components/input-group';

import { CopyButton } from '@/components/copy-button';

/** A read-only `$ text` field of the shared InputGroup, with its copy button */
export function CopyField({ text, label }: { text: string; label: string }) {
  return (
    <InputGroup className="h-11 max-w-xl bg-muted/40">
      <InputGroupAddon>
        <InputGroupText className="font-mono">$</InputGroupText>
      </InputGroupAddon>
      <InputGroupInput readOnly value={text} aria-label={label} className="font-mono md:text-sm" />
      <InputGroupAddon align="inline-end">
        <CopyButton text={text} label={label} />
      </InputGroupAddon>
    </InputGroup>
  );
}
