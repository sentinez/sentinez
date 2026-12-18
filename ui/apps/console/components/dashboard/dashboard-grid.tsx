'use client';

import { useId } from 'react';
import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
} from '@dnd-kit/core';
import {
  SortableContext,
  arrayMove,
  rectSortingStrategy,
  sortableKeyboardCoordinates,
  useSortable,
} from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { GripVerticalIcon, MoreHorizontal } from 'lucide-react';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@sentinez/ui/components/dropdown-menu';
import { cn } from '@sentinez/ui/lib/utils';
import type { ChartPanel as Panel } from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { ChartPanel } from './chart-panel';
import { widthClassOf } from './chart-model';
import type { ChartRange } from './use-chart';

interface Props {
  panels: Panel[];
  resourceId: string;
  range: ChartRange;
  /** A drag over a chart over time: the range it went over */
  onSelectRange: (from: number, to: number) => void;
  /** The panels can be moved, edited and removed */
  editing: boolean;
  onChange: (panels: Panel[]) => void;
  onEdit: (panel: Panel) => void;
}

/** The panels of a dashboard, on rows of 12 columns; stacked on a phone */
export function DashboardGrid(props: Props) {
  const { panels, editing, onChange } = props;
  const dndId = useId();
  // The tooltips of the charts of the dashboard show at the same time
  const syncId = useId();
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  return (
    <DndContext
      id={dndId}
      sensors={sensors}
      collisionDetection={closestCenter}
      onDragEnd={({ active, over }) => {
        const from = panels.findIndex((p) => p.id === active.id);
        const to = panels.findIndex((p) => p.id === over?.id);
        if (from >= 0 && to >= 0 && from !== to) onChange(arrayMove(panels, from, to));
      }}
    >
      <SortableContext
        items={panels.map((p) => p.id)}
        strategy={rectSortingStrategy}
        disabled={!editing}
      >
        <div className="grid grid-cols-1 gap-4 md:grid-cols-12">
          {panels.map((panel) => (
            <GridItem key={panel.id} panel={panel} syncId={syncId} {...props} />
          ))}
        </div>
      </SortableContext>
    </DndContext>
  );
}

function GridItem({
  panel,
  panels,
  resourceId,
  range,
  onSelectRange,
  editing,
  onChange,
  onEdit,
  syncId,
}: Props & { panel: Panel; syncId: string }) {
  const t = useTranslations('Dashboard');
  const tc = useTranslations('Common');
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: panel.id });

  return (
    <div
      ref={setNodeRef}
      // moved, not scaled to the size of the panel it goes over
      style={{ transform: CSS.Translate.toString(transform), transition }}
      className={cn('min-w-0', widthClassOf(panel.width), isDragging && 'z-10 opacity-80')}
    >
      <ChartPanel
        panel={panel}
        resourceId={resourceId}
        range={range}
        onSelectRange={onSelectRange}
        className="h-full"
        fitBars
        syncId={syncId}
        handle={
          editing && (
            <Button
              ref={setActivatorNodeRef}
              variant="ghost"
              size="icon"
              className="-ml-2 size-8 cursor-grab touch-none"
              aria-label={t('move')}
              {...attributes}
              {...listeners}
            >
              <GripVerticalIcon />
            </Button>
          )
        }
        actions={
          editing && (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="icon" className="size-8" aria-label={t('editChart')}>
                  <MoreHorizontal />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onClick={() => onEdit(panel)}>{t('edit')}</DropdownMenuItem>
                <DropdownMenuItem
                  variant="destructive"
                  onClick={() => onChange(panels.filter((p) => p.id !== panel.id))}
                >
                  {tc('delete')}
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          )
        }
      />
    </div>
  );
}
