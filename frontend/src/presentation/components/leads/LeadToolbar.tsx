import { LeadViewStrategyRegistry } from '../../../application/strategies/LeadViewStrategy';
import type { LeadViewMode } from '../../../application/strategies/LeadViewStrategy';
import type { LeadFilter } from '../../../domain/Lead';

interface LeadToolbarProps {
  filter: LeadFilter;
  viewMode: LeadViewMode;
  loading: boolean;
  totalLeadsInDb: number;
  selectedCount: number;
  onViewModeChange: (mode: LeadViewMode) => void;
  onLimitChange: (limit: number) => void;
  onClearFilter: (key: 'status' | 'town' | 'query') => void;
  onClearSelection: () => void;
  onBulkDelete: () => void;
  onDeleteAll: () => void;
  onRefresh: () => void;
}

export function LeadToolbar({
  filter,
  viewMode,
  loading,
  totalLeadsInDb,
  selectedCount,
  onViewModeChange,
  onLimitChange,
  onClearFilter,
  onClearSelection,
  onBulkDelete,
  onDeleteAll,
  onRefresh,
}: LeadToolbarProps) {
  const title = filter.status ? `${filter.status} Seller Leads` : 'All Seller Leads';

  return (
    <div className="toolbar">
      <div className="toolbar-left">
        <h1 className="view-heading">{title}</h1>
        <div className="active-filters">
          {filter.status && (
            <span className="filter-chip">
              Status: {filter.status}
              <button type="button" onClick={() => onClearFilter('status')} aria-label="Clear status filter">
                ×
              </button>
            </span>
          )}
          {filter.town && (
            <span className="filter-chip">
              Town: {filter.town}
              <button type="button" onClick={() => onClearFilter('town')} aria-label="Clear town filter">
                ×
              </button>
            </span>
          )}
          {filter.query && (
            <span className="filter-chip">
              Search: &ldquo;{filter.query}&rdquo;
              <button type="button" onClick={() => onClearFilter('query')} aria-label="Clear search filter">
                ×
              </button>
            </span>
          )}
        </div>
      </div>

      <div className="toolbar-right">
        {selectedCount > 0 && (
          <div className="bulk-actions">
            <span className="bulk-count">{selectedCount} selected</span>
            <button className="btn btn-danger" type="button" onClick={onBulkDelete}>
              Delete Selected ({selectedCount})
            </button>
            <button className="btn btn-light" type="button" onClick={onClearSelection}>
              Clear
            </button>
          </div>
        )}

        <div className="view-switcher" role="group" aria-label="View mode">
          {LeadViewStrategyRegistry.options.map((opt) => (
            <button
              key={opt.mode}
              type="button"
              className={`switch-btn ${viewMode === opt.mode ? 'active' : ''}`}
              title={opt.description}
              onClick={() => onViewModeChange(opt.mode)}
            >
              {opt.label}
            </button>
          ))}
        </div>

        <select
          className="select-compact"
          aria-label="Rows per page"
          value={filter.limit}
          onChange={(e) => onLimitChange(Number(e.target.value) || 50)}
        >
          <option value={25}>25 / page</option>
          <option value={50}>50 / page</option>
          <option value={100}>100 / page</option>
        </select>

        <button className="btn btn-light" type="button" onClick={onRefresh} disabled={loading}>
          {loading ? 'Loading...' : 'Refresh'}
        </button>

        <button
          className="btn btn-danger-outline"
          type="button"
          onClick={onDeleteAll}
          disabled={loading}
          title={
            totalLeadsInDb === 0
              ? 'Clear cached evaluated dockets so next sync re-evaluates all cases'
              : 'Delete all leads and clear evaluated docket cache'
          }
        >
          {totalLeadsInDb === 0 ? 'Reset Cache' : 'Delete All Leads'}
        </button>
      </div>
    </div>
  );
}
