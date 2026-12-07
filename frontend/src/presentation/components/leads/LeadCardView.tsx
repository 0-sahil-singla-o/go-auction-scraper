import type { LeadEntity } from '../../../domain/Lead';
import { formatTimestamp } from '../../utils/formatDate';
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
        {loading ? 'Loading leads from local database...' : 'No matching seller leads found.'}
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
            <div className="card-address">{lead.propertyAddress}</div>
            <div className="card-meta">
              <span>
                <strong>Town:</strong> {lead.town || '—'}
              </span>
              <span>
                <strong>Sale Date:</strong> {lead.saleDate || '—'}
              </span>
              {lead.notes && (
                <span>
                  <strong>Notes:</strong> {lead.notes}
                </span>
              )}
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
