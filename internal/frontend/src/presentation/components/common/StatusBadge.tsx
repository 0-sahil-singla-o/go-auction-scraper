import { StatusThemeRegistry } from '../../../application/strategies/StatusThemeRegistry';
import type { LeadStatus } from '../../../domain/Lead';

interface StatusBadgeProps {
  status: LeadStatus;
}

export function StatusBadge({ status }: StatusBadgeProps) {
  const theme = StatusThemeRegistry.get(status);
  return <span className={`status-badge ${theme.badgeClass}`}>{theme.label}</span>;
}
