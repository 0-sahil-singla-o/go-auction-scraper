import type { LeadEntity } from '../../../domain/Lead';
import { formatCurrency, formatTimestamp } from '../../utils/formatDate';
import { StatusBadge } from '../common/StatusBadge';

interface LeadCardViewProps {
  leads: LeadEntity[];
  loading: boolean;
  selectedIds: Set<number>;
  onToggleSelect: (id: number) => void;
  onEdit: (lead: LeadEntity) => void;
  onDelete: (lead: LeadEntity) => void;
}

export function LeadCardView({
  leads,
  loading,
  selectedIds,
  onToggleSelect,
  onEdit,
  onDelete,
}: LeadCardViewProps) {
  if (leads.length === 0) {
    return (
      <div className="podio-surface empty-cell">
        {loading ? 'Loading leads from database...' : 'No matching seller leads found.'}
      </div>
    );
  }

  return (
    <div className="cards-grid">
      {leads.map((lead) => {
        const isSelected = selectedIds.has(lead.id);
        return (
          <article
            key={lead.id}
            className={`lead-card ${isSelected ? 'selected' : ''}`}
            onClick={() => onEdit(lead)}
          >
            <div className="card-top">
              <div className="card-top-left">
                <input
                  type="checkbox"
                  checked={isSelected}
                  onClick={(e) => e.stopPropagation()}
                  onChange={() => onToggleSelect(lead.id)}
                  aria-label={`Select lead ${lead.docketNumber}`}
                />
                <span className="docket-cell">{lead.docketNumber}</span>
              </div>
              <StatusBadge status={lead.status} />
            </div>

            {lead.sellerName && <div className="card-seller">{lead.sellerName}</div>}
            <div className="card-address">{lead.propertyAddress}</div>

            {(lead.fairMarketValue > 0 || lead.trueEquity !== 0) && (
              <div className="card-financials">
                <div>
                  <span className="fin-label">FMV</span>
                  <strong>{formatCurrency(lead.fairMarketValue)}</strong>
                </div>
                <div>
                  <span className="fin-label">Owes</span>
                  <strong>{formatCurrency(lead.totalDebt)}</strong>
                </div>
                <div>
                  <span className="fin-label">True Equity</span>
                  <strong className="fin-equity">{formatCurrency(lead.trueEquity)}</strong>
                </div>
              </div>
            )}

            <div className="card-meta">
              <span>
                <strong>Town:</strong> {lead.town || '—'}
              </span>
              <span>
                <strong>Auction Date:</strong> {lead.saleDate || '—'}
              </span>
            </div>

            <div className="card-footer">
              <span className="muted-cell">{formatTimestamp(lead.updatedAt || lead.scrapedAt)}</span>
              <div className="row-actions" onClick={(e) => e.stopPropagation()}>
                <button className="action-btn edit" type="button" onClick={() => onEdit(lead)}>
                  Edit
                </button>
                <button className="action-btn delete" type="button" onClick={() => onDelete(lead)}>
                  Delete
                </button>
              </div>
            </div>
          </article>
        );
      })}
    </div>
  );
}
