import type { LeadStatus } from '../../domain/Lead';

export interface StatusTheme {
  label: string;
  badgeClass: string;
  dotClass: string;
}

/**
 * Open/Closed Registry mapping each LeadStatus to its Podio visual theme.
 * Adding a new status requires updating only this registry.
 */
export class StatusThemeRegistry {
  private static readonly themes: Record<LeadStatus, StatusTheme> = {
    New: { label: 'New', badgeClass: 'status-new', dotClass: 'dot-new' },
    Contacted: { label: 'Contacted', badgeClass: 'status-contacted', dotClass: 'dot-contacted' },
    Qualified: { label: 'Qualified', badgeClass: 'status-qualified', dotClass: 'dot-qualified' },
    Archived: { label: 'Archived', badgeClass: 'status-archived', dotClass: 'dot-archived' },
  };

  static get(status: LeadStatus): StatusTheme {
    return StatusThemeRegistry.themes[status] ?? StatusThemeRegistry.themes.New;
  }
}
