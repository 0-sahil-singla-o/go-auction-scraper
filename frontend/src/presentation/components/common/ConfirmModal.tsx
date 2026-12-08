import type { DeleteRequest } from '../../hooks/useLeadsWorkspace';

interface ConfirmModalProps {
  target: DeleteRequest | null;
  deleting: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}

export function ConfirmModal({ target, deleting, onCancel, onConfirm }: ConfirmModalProps) {
  if (!target) return null;

  let heading = 'Delete Seller Lead?';
  let bodyText: string;
  let confirmLabel = 'Yes, Delete';

  if (target.kind === 'single') {
    bodyText = `This will permanently delete ${target.lead.docketNumber} (${target.lead.displayTitle}) from the database.`;
  } else if (target.kind === 'bulk') {
    const n = target.ids.length;
    heading = `Delete ${n} Selected Lead${n === 1 ? '' : 's'}?`;
    bodyText = `This will permanently remove the ${n} selected lead${n === 1 ? '' : 's'} from the database.`;
    confirmLabel = `Delete ${n} Lead${n === 1 ? '' : 's'}`;
  } else if (target.totalCount === 0) {
    heading = 'Reset Evaluated Docket Cache?';
    bodyText = 'This clears evaluated_dockets so the next sync re-evaluates all CT foreclosure dockets from scratch.';
    confirmLabel = 'Yes, Reset Cache';
  } else {
    heading = `Delete ALL ${target.totalCount} Leads?`;
    bodyText = `This will permanently wipe all ${target.totalCount} leads and reset the evaluated docket cache. This action cannot be undone.`;
    confirmLabel = 'Yes, Delete All Leads';
  }

  return (
    <div className="modal-backdrop" role="dialog" aria-modal="true">
      <div className="modal-card">
        <h3>{heading}</h3>
        <p>{bodyText}</p>
        <div className="modal-actions">
          <button className="btn btn-light" type="button" onClick={onCancel} disabled={deleting}>
            Cancel
          </button>
          <button className="btn btn-danger" type="button" onClick={onConfirm} disabled={deleting}>
            {deleting ? 'Deleting...' : confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}
