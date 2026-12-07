export type LeadViewMode = 'table' | 'cards';

export interface LeadViewOption {
  mode: LeadViewMode;
  label: string;
  description: string;
}

/**
 * Strategy metadata registry for switching between Podio presentation layouts.
 */
export class LeadViewStrategyRegistry {
  static readonly options: readonly LeadViewOption[] = [
    { mode: 'table', label: 'Table', description: 'Podio structured table view' },
    { mode: 'cards', label: 'Cards', description: 'Podio compact card grid view' },
  ];
}
