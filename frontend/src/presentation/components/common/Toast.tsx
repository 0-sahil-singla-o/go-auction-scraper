import type { ToastState } from '../../hooks/useLeadsWorkspace';

interface ToastProps {
  toast: ToastState | null;
}

export function Toast({ toast }: ToastProps) {
  if (!toast) return null;
  return (
    <div className={`toast ${toast.tone}`} role="status">
      {toast.message}
    </div>
  );
}
