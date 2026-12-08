import { StatusThemeRegistry } from '../../../application/strategies/StatusThemeRegistry';
import { LEAD_STATUSES } from '../../../domain/Lead';
import type { LeadMeta, LeadStatus } from '../../../domain/Lead';

interface SidebarProps {
  meta: LeadMeta;
  selectedStatus: LeadStatus | '';
  selectedTown: string;
  onSelectStatus: (status: LeadStatus | '') => void;
  onToggleTown: (town: string) => void;
  onClearTown: () => void;
}

export function Sidebar({
  meta,
  selectedStatus,
  selectedTown,
  onSelectStatus,
  onToggleTown,
  onClearTown,
}: SidebarProps) {
  return (
    <aside className="sidebar">
      <div className="sidebar-section">
        <div className="sidebar-title">VIEWS</div>
        <ul className="view-list">
          <li>
            <button
              className={`view-item ${selectedStatus === '' ? 'active' : ''}`}
              type="button"
              onClick={() => onSelectStatus('')}
            >
              <span className="view-label">
                <span className="dot dot-all" />
                All Leads
              </span>
              <span className="count-badge">{meta.total}</span>
            </button>
          </li>
          {LEAD_STATUSES.map((status) => {
            const theme = StatusThemeRegistry.get(status);
            return (
              <li key={status}>
                <button
                  className={`view-item ${selectedStatus === status ? 'active' : ''}`}
                  type="button"
                  onClick={() => onSelectStatus(status)}
                >
                  <span className="view-label">
                    <span className={`dot ${theme.dotClass}`} />
                    {theme.label}
                  </span>
                  <span className="count-badge">{meta.statusCounts[status] ?? 0}</span>
                </button>
              </li>
            );
          })}
        </ul>
      </div>

      <div className="sidebar-section sidebar-towns">
        <div className="sidebar-title">
          <span>TOWNS</span>
          {selectedTown && (
            <button className="link-btn" type="button" onClick={onClearTown}>
              Clear
            </button>
          )}
        </div>
        <ul className="town-list">
          {meta.towns.length === 0 ? (
            <li className="town-empty">No towns saved yet</li>
          ) : (
            meta.towns.map((tc) => {
              const isActive = selectedTown.toLowerCase() === tc.town.toLowerCase();
              return (
                <li key={tc.town}>
                  <button
                    className={`town-item ${isActive ? 'active' : ''}`}
                    type="button"
                    onClick={() => onToggleTown(tc.town)}
                  >
                    <span>{tc.town}</span>
                    <span className="count-badge">{tc.count}</span>
                  </button>
                </li>
              );
            })
          )}
        </ul>
      </div>
    </aside>
  );
}
