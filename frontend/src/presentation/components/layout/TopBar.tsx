import type { WorkerHealth } from '../../../domain/Lead';

interface TopBarProps {
  searchInput: string;
  onSearchChange: (value: string) => void;
  health: WorkerHealth | null;
  syncing: boolean;
  onSyncNow: () => void;
  onAddLead: () => void;
}

export function TopBar({
  searchInput,
  onSearchChange,
  health,
  syncing,
  onSyncNow,
  onAddLead,
}: TopBarProps) {
  const workerStatusText = health
    ? `Worker: ${health.workerLastAction || 'running'}`
    : 'Worker: offline';

  return (
    <header className="topbar">
      <div className="topbar-left">
        <div className="brand-logo" title="Local Go + React Lead Workspace">
          <span className="brand-mark">P</span>
          <span className="brand-name">LeadWorkspace</span>
        </div>
        <div className="workspace-crumb">
          <span className="crumb-ws">CT Foreclosures</span>
          <span className="crumb-sep">/</span>
          <span className="crumb-app">Seller Leads</span>
        </div>
      </div>

      <div className="topbar-search">
        <svg className="search-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
          <circle cx="11" cy="11" r="8" />
          <line x1="21" y1="21" x2="16.65" y2="16.65" />
        </svg>
        <input
          type="search"
          value={searchInput}
          onChange={(e) => onSearchChange(e.target.value)}
          placeholder="Search docket #, address, town, notes..."
          aria-label="Search seller leads"
        />
      </div>

      <div className="topbar-right">
        <div className="worker-pill" title="Background scraper heartbeat">
          <span className={`worker-dot ${health ? 'online' : 'offline'}`} />
          <span>{workerStatusText}</span>
        </div>
        <button
          className="btn btn-secondary"
          type="button"
          onClick={onSyncNow}
          disabled={syncing}
          title="Run a scrape cycle now"
        >
          <span className={`btn-icon ${syncing ? 'spinning' : ''}`}>↻</span>
          <span>{syncing ? 'Syncing...' : 'Sync Now'}</span>
        </button>
        <button className="btn btn-podio-green" type="button" onClick={onAddLead}>
          <span>+ Add Seller Lead</span>
        </button>
      </div>
    </header>
  );
}
