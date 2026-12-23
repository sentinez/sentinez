'use client';

import { useMemo } from 'react';
import { useTranslations } from 'next-intl';

import IsLoading from '@sentinez/ui/components/common/loading';
import { EmptyBox } from '@/components/empty-box';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { useApi } from '@/hooks/use-api';
import { getRecap } from '@/lib/api/analytic';
import { weekdayMeans } from '@/lib/recap';
import { RecapChart, RecapFigure, RecapSections, ShareMonth, usePeriodLabel } from '../components';

/** The recap of a month, compared with the month before when it has one */
export default function View({ id }: { id: string }) {
  const t = useTranslations('Recap');
  const label = usePeriodLabel();
  const { data, isLoading } = useApi(getRecap, { id });
  const recap = data?.recap;
  const previous = data?.previous;
  const days = recap?.summary?.traffic?.days;
  const daysBefore = previous?.summary?.traffic?.days;
  // The months are laid over each other by the day of the month
  const points = useMemo(
    () =>
      (days ?? []).map((d, i) => ({
        time: d.day,
        value: d.requests,
        previous: daysBefore?.[i]?.requests,
      })),
    [days, daysBefore],
  );
  const weekdays = useMemo(() => weekdayMeans(days ?? []), [days]);

  if (isLoading) return <IsLoading />;
  return (
    <PageLayout>
      <PageLayoutHeader
        title={recap ? t('monthTitle', { month: label.monthYear(recap.periodStart) }) : t('title')}
        subtitle={
          previous
            ? t('comparedWith', { month: label.monthYear(previous.periodStart) })
            : t('monthSubtitle')
        }
      >
        {recap && <ShareMonth recap={recap} />}
      </PageLayoutHeader>
      <PageLayoutContent>
        {recap ? (
          <RecapSections
            summary={recap.summary}
            previous={previous?.summary}
            charts={{
              traffic: <RecapChart points={points} labelOf={label.day} />,
              trafficAside: (
                <RecapFigure title={t('weekdays')}>
                  <RecapChart points={weekdays} labelOf={label.weekday} />
                </RecapFigure>
              ),
            }}
          />
        ) : (
          <EmptyBox>{t('notFound')}</EmptyBox>
        )}
      </PageLayoutContent>
    </PageLayout>
  );
}
