import EventRepeatRounded from '@mui/icons-material/EventRepeatRounded';
import { plural } from '../../shared/lib/format';
import { Tag } from '../../shared/ui/basics';
import { daysUntil, renewSoon } from './logic';

/** Avisa cuando un secreto se acerca a su fecha de renovación o la ha pasado. */
export function RenewTag({ date }: { date: string }) {
  const days = daysUntil(date);
  if (days === null || days > renewSoon) return null;
  return <Tag icon={EventRepeatRounded} tone="warning">{days < 0 ? 'Renovación vencida' : days === 0 ? 'Renovar hoy' : `Renovar en ${plural(days, 'día')}`}</Tag>;
}
