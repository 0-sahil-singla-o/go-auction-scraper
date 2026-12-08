import type { LeadEntity } from '../../../domain/Lead';
import { formatCurrency } from '../../utils/formatDate';
import { StatusBadge } from '../common/StatusBadge';

interface LeadTableViewProps {
  leads: LeadEntity[];
  loading: boolean;
  selectedIds: Set<number>;
  onToggleSelect: (id: number) => void;
  onToggleSelectAll: () => void;
  onEdit: (lead: LeadEntity) => void;
  onDelete: (lead: LeadEntity) => void;
}

export function LeadTableView({
  leads,
  loading,
  selectedIds,
  onToggleSelect,
  onToggleSelectAll,
  onEdit,
  onDelete,
}: LeadTableViewProps) {
  const allSelected = leads.length > 0 && leads.every((lead) => selectedIds.has(lead.id));
  const someSelected = leads.some((lead) => selectedIds.has(lead.id)) && !allSelected;

  return (
    <div className="podio-surface">
      <div className="table-wrap">
        <table className="podio-table">
          <thead>
            <tr>
              <th className="col-checkbox">
                <input
                  type="checkbox"
                  checked={allSelected}
                  ref={(input) => {
                    if (input) input.indeterminate = someSelected;
                  }}
                  onChange={onToggleSelectAll}
                  disabled={leads.length === 0}
                  aria-label="Select all leads on this page"
                />
              </th>
              <th>Seller / Docket</th>
              <th>Property Address</th>
              <th>Town</th>
              <th>Auction Date</th>
              <th>FMV</th>
              <th>Owes</th>
              <th>True Equity</th>
              <th>Status</th>
              <th className="col-actions">Actions</th>
            </tr>
          </thead>
          <tbody>
            {leads.length === 0 ? (
              <tr>
                <td colSpan={10} className="empty-cell">
                  {loading ? 'Loading leads from database...' : 'No matching seller leads found.'}
                </td>
              </tr>
            ) : (
              leads.map((lead) => {
                const isSelected = selectedIds.has(lead.id);
                return (
                  <tr
                    key={lead.id}
                    className={isSelected ? 'row-selected' : ''}
                    onClick={() => onEdit(lead)}
                  >
                    <td className="col-checkbox" onClick={(e) => e.stopPropagation()}>
                      <input
                        type="checkbox"
                        checked={isSelected}
                        onChange={() => onToggleSelect(lead.id)}
                        aria-label={`Select lead ${lead.docketNumber}`}
                      />
                    </td>
                    <td>
                      <div className="seller-cell">{lead.sellerName || '—'}</div>
                      <span className="docket-sub">{lead.docketNumber}</span>
                    </td>
                    <td className="address-cell">
                      {lead.propertyAddress}
                      {lead.notes && <span className="notes-preview">{lead.notes}</span>}
                    </td>
                    <td>{lead.town || '—'}</td>
                    <td className="muted-cell">{lead.saleDate || '—'}</td>
                    <td className="money-cell">{formatCurrency(lead.fairMarketValue)}</td>
                    <td className="money-cell muted-cell">{formatCurrency(lead.totalDebt)}</td>
                    <td>
                      {lead.trueEquity !== 0 ? (
                        <span className={`equity-pill ${lead.trueEquity >= 100000 ? 'high' : 'low'}`}>
                          {formatCurrency(lead.trueEquity)}
                        </span>
                      ) : (
                        <span className="muted-cell">—</span>
                      )}
                    </td>
                    <td>
                      <StatusBadge status={lead.status} />
                    </td>
                    <td className="col-actions">
                      <div className="row-actions" onClick={(e) => e.stopPropagation()}>
                        <button
                          className="action-btn edit"
                          type="button"
                          onClick={() => onEdit(lead)}
                        >
                          Edit
                        </button>
                        <button
                          className="action-btn delete"
                          type="button"
                          onClick={() => onDelete(lead)}
                        >
                          Delete
                        </button>
                      </div>
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}
