import { useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import { LEAD_STATUSES, LeadEntity } from '../../../domain/Lead';
import type { LeadInput } from '../../../domain/Lead';
import type { DrawerState } from '../../hooks/useLeadsWorkspace';
import { formatCurrency, formatTimestamp } from '../../utils/formatDate';

interface LeadDrawerProps {
  drawer: DrawerState;
  saving: boolean;
  onClose: () => void;
  onSave: (input: LeadInput) => void;
  onRequestDelete: (lead: LeadEntity) => void;
}

const EMPTY_INPUT: LeadInput = {
  docketNumber: '',
  propertyAddress: '',
  sellerName: '',
  town: '',
  saleDate: '',
  typeOfSale: '',
  fairMarketValue: 0,
  updatedDebt: 0,
  totalDebt: 0,
  worksheetEquity: 0,
  subsequentEncumbrances: 0,
  trueEquity: 0,
  worksheetDate: '',
  pdfUrl: '',
  judicialDocketUrl: '',
  status: 'New',
  notes: '',
  sourceUrl: '',
};

export function LeadDrawer({
  drawer,
  saving,
  onClose,
  onSave,
  onRequestDelete,
}: LeadDrawerProps) {
  const [form, setForm] = useState<LeadInput>(EMPTY_INPUT);

  useEffect(() => {
    if (!drawer.open) return;
    setForm(drawer.mode === 'edit' && drawer.lead ? drawer.lead.toInput() : EMPTY_INPUT);
  }, [drawer.open, drawer.mode, drawer.lead]);

  useEffect(() => {
    if (!drawer.open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [drawer.open, onClose]);

  if (!drawer.open) return null;

  const previewEntity = new LeadEntity({
    id: drawer.lead?.id ?? 0,
    ...form,
    normalizedAddress: '',
    extractionMethod: drawer.lead?.extractionMethod ?? '',
    ocrUsed: drawer.lead?.ocrUsed ?? false,
    scrapedAt: drawer.lead?.scrapedAt ?? '',
    updatedAt: drawer.lead?.updatedAt ?? '',
  });

  const computedTrueEquity =
    form.worksheetEquity !== 0 || form.subsequentEncumbrances !== 0
      ? form.worksheetEquity - form.subsequentEncumbrances
      : form.trueEquity;

  const handleNumberChange = (field: keyof LeadInput, raw: string) => {
    const parsed = raw === '' ? 0 : Number(raw);
    setForm((prev) => {
      const next = { ...prev, [field]: Number.isFinite(parsed) ? parsed : 0 };
      if (field === 'worksheetEquity' || field === 'subsequentEncumbrances') {
        next.trueEquity = next.worksheetEquity - next.subsequentEncumbrances;
      }
      return next;
    });
  };

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    onSave({ ...form, trueEquity: computedTrueEquity });
  };

  return (
    <>
      <div className="drawer-backdrop" onClick={onClose} />
      <aside className="item-drawer" aria-label="Seller Lead Details">
        <div className="drawer-header">
          <div>
            <div className="drawer-eyebrow">
              {drawer.mode === 'edit' && drawer.lead
                ? `ITEM #${drawer.lead.id} · ${drawer.lead.docketNumber}`
                : 'NEW SELLER LEAD'}
            </div>
            <h2 className="drawer-title">
              {drawer.mode === 'edit' && drawer.lead ? drawer.lead.displayTitle : 'Add Seller Lead'}
            </h2>
          </div>
          <button className="icon-close" type="button" onClick={onClose} title="Close (Esc)">
            ✕
          </button>
        </div>

        <form id="leadDrawerForm" className="drawer-body" onSubmit={handleSubmit}>
          <div className="podio-field">
            <label className="field-label" htmlFor="fieldSellerName">
              Seller Name (Title)
            </label>
            <div className="field-control">
              <input
                id="fieldSellerName"
                type="text"
                value={form.sellerName}
                onChange={(e) => setForm((prev) => ({ ...prev, sellerName: e.target.value }))}
                placeholder="First Defendant (D-01)"
              />
            </div>
          </div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldDocket">
              Docket Number *
            </label>
            <div className="field-control">
              <input
                id="fieldDocket"
                type="text"
                required
                value={form.docketNumber}
                onChange={(e) => setForm((prev) => ({ ...prev, docketNumber: e.target.value }))}
                placeholder="e.g. NNHCV266173171S"
              />
              {previewEntity.judicialCaseUrl && (
                <a
                  className="external-link"
                  href={previewEntity.judicialCaseUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  Open CT Case Detail ↗
                </a>
              )}
            </div>
          </div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldAddress">
              Property Address *
            </label>
            <div className="field-control">
              <input
                id="fieldAddress"
                type="text"
                required
                value={form.propertyAddress}
                onChange={(e) => setForm((prev) => ({ ...prev, propertyAddress: e.target.value }))}
                placeholder="e.g. 4 Pineview Drive Unit 4 Branford, 06405"
              />
            </div>
          </div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldTown">
              Town
            </label>
            <div className="field-control">
              <input
                id="fieldTown"
                type="text"
                value={form.town}
                onChange={(e) => setForm((prev) => ({ ...prev, town: e.target.value }))}
                placeholder="e.g. Branford"
              />
            </div>
          </div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldSaleDate">
              Auction Date
            </label>
            <div className="field-control">
              <input
                id="fieldSaleDate"
                type="text"
                value={form.saleDate}
                onChange={(e) => setForm((prev) => ({ ...prev, saleDate: e.target.value }))}
                placeholder="e.g. 01/16/2027 12:00PM"
              />
            </div>
          </div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldTypeOfSale">
              Type of Sale
            </label>
            <div className="field-control">
              <input
                id="fieldTypeOfSale"
                type="text"
                value={form.typeOfSale}
                onChange={(e) => setForm((prev) => ({ ...prev, typeOfSale: e.target.value }))}
                placeholder="e.g. PUBLIC AUCTION FORECLOSURE SALE:"
              />
            </div>
          </div>

          {/* Podio Worksheet Financials */}
          <div className="drawer-section-divider">WORKSHEET FINANCIALS (JD-CV-77)</div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldFMV">
              Fair Market Value (Zestimate)
            </label>
            <div className="field-control">
              <input
                id="fieldFMV"
                type="number"
                step="0.01"
                value={form.fairMarketValue || ''}
                onChange={(e) => handleNumberChange('fairMarketValue', e.target.value)}
                placeholder="Line 1 (e.g. 626000)"
              />
            </div>
          </div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldUpdatedDebt">
              Updated Debt (Line 2)
            </label>
            <div className="field-control">
              <input
                id="fieldUpdatedDebt"
                type="number"
                step="0.01"
                value={form.updatedDebt || ''}
                onChange={(e) => handleNumberChange('updatedDebt', e.target.value)}
                placeholder="Line 2"
              />
            </div>
          </div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldTotalDebt">
              Owes / Total Debt (Line 5)
            </label>
            <div className="field-control">
              <input
                id="fieldTotalDebt"
                type="number"
                step="0.01"
                value={form.totalDebt || ''}
                onChange={(e) => handleNumberChange('totalDebt', e.target.value)}
                placeholder="Line 5 (Total debt + prior encumbrances)"
              />
            </div>
          </div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldWsEquity">
              Worksheet Equity (Line 6)
            </label>
            <div className="field-control">
              <input
                id="fieldWsEquity"
                type="number"
                step="0.01"
                value={form.worksheetEquity || ''}
                onChange={(e) => handleNumberChange('worksheetEquity', e.target.value)}
                placeholder="Line 6"
              />
            </div>
          </div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldSubsequent">
              Subsequent Liens (Line 7)
            </label>
            <div className="field-control">
              <input
                id="fieldSubsequent"
                type="number"
                step="0.01"
                value={form.subsequentEncumbrances || ''}
                onChange={(e) => handleNumberChange('subsequentEncumbrances', e.target.value)}
                placeholder="Line 7"
              />
            </div>
          </div>

          <div className="podio-field">
            <span className="field-label">True Equity (L6 - L7)</span>
            <div className="field-control">
              <div className={`equity-summary-box ${computedTrueEquity >= 100000 ? 'high' : 'low'}`}>
                {formatCurrency(computedTrueEquity)}
                {drawer.lead?.extractionMethod && (
                  <span className="method-tag">
                    extracted via {drawer.lead.extractionMethod}
                    {drawer.lead.ocrUsed ? ' (OCR)' : ''}
                  </span>
                )}
              </div>
            </div>
          </div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldPdfUrl">
              Worksheet PDF Link
            </label>
            <div className="field-control">
              <input
                id="fieldPdfUrl"
                type="url"
                value={form.pdfUrl}
                onChange={(e) => setForm((prev) => ({ ...prev, pdfUrl: e.target.value }))}
                placeholder="https://civilinquiry.jud.ct.gov/DocumentInquiry/..."
              />
              {previewEntity.safePdfUrl && (
                <a
                  className="external-link"
                  href={previewEntity.safePdfUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  Open Foreclosure Worksheet PDF ↗
                </a>
              )}
            </div>
          </div>

          <div className="podio-field">
            <span className="field-label">Status</span>
            <div className="field-control">
              <div className="status-pills">
                {LEAD_STATUSES.map((st) => (
                  <button
                    key={st}
                    type="button"
                    data-value={st}
                    className={`status-choice ${form.status === st ? 'selected' : ''}`}
                    onClick={() => setForm((prev) => ({ ...prev, status: st }))}
                  >
                    {st}
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldNotes">
              Notes
            </label>
            <div className="field-control">
              <textarea
                id="fieldNotes"
                rows={6}
                value={form.notes}
                onChange={(e) => setForm((prev) => ({ ...prev, notes: e.target.value }))}
                placeholder="Seller details, equity breakdown, call notes..."
              />
            </div>
          </div>

          <div className="podio-field">
            <label className="field-label" htmlFor="fieldSourceURL">
              Town Posting URL
            </label>
            <div className="field-control">
              <input
                id="fieldSourceURL"
                type="url"
                value={form.sourceUrl}
                onChange={(e) => setForm((prev) => ({ ...prev, sourceUrl: e.target.value }))}
                placeholder="https://sso.eservices.jud.ct.gov/..."
              />
              {previewEntity.safeSourceUrl && (
                <a
                  className="external-link"
                  href={previewEntity.safeSourceUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  Open Town Posting ↗
                </a>
              )}
            </div>
          </div>

          {drawer.mode === 'edit' && drawer.lead && (
            <div className="audit-meta">
              <div>
                <strong>Worksheet:</strong> {drawer.lead.worksheetDate || '—'}
              </div>
              <div>
                <strong>Scraped:</strong> {formatTimestamp(drawer.lead.scrapedAt)}
              </div>
              <div>
                <strong>Updated:</strong> {formatTimestamp(drawer.lead.updatedAt)}
              </div>
            </div>
          )}
        </form>

        <div className="drawer-footer">
          {drawer.mode === 'edit' && drawer.lead && (
            <button
              className="btn btn-danger"
              type="button"
              onClick={() => drawer.lead && onRequestDelete(drawer.lead)}
            >
              Delete Lead
            </button>
          )}
          <div className="drawer-footer-right">
            <button className="btn btn-light" type="button" onClick={onClose} disabled={saving}>
              Cancel
            </button>
            <button className="btn btn-podio-blue" type="submit" form="leadDrawerForm" disabled={saving}>
              {saving
                ? 'Saving...'
                : drawer.mode === 'edit'
                  ? 'Save Changes'
                  : 'Create Lead'}
            </button>
          </div>
        </div>
      </aside>
    </>
  );
}
