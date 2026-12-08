import { useCallback, useEffect, useState } from 'react';
import { appContainer } from '../../application/di/container';
import type { LeadViewMode } from '../../application/strategies/LeadViewStrategy';
import type {
  LeadEntity,
  LeadFilter,
  LeadInput,
  LeadMeta,
  LeadStatus,
  WorkerHealth,
} from '../../domain/Lead';

export interface ToastState {
  message: string;
  tone: 'info' | 'success' | 'error';
}

export interface DrawerState {
  open: boolean;
  mode: 'create' | 'edit';
  lead: LeadEntity | null;
}

export type DeleteRequest =
  | { kind: 'single'; lead: LeadEntity }
  | { kind: 'bulk'; ids: number[] }
  | { kind: 'all'; totalCount: number };

const INITIAL_META: LeadMeta = {
  total: 0,
  statusCounts: { New: 0, Contacted: 0, Qualified: 0, Archived: 0 },
  towns: [],
};

/**
 * Presenter / ViewModel Hook: manages UI state and delegates all business & persistence work to LeadService.
 */
export function useLeadsWorkspace() {
  const leadService = appContainer.leadService;

  const [leads, setLeads] = useState<LeadEntity[]>([]);
  const [total, setTotal] = useState(0);
  const [meta, setMeta] = useState<LeadMeta>(INITIAL_META);
  const [health, setHealth] = useState<WorkerHealth | null>(null);
  const [viewMode, setViewMode] = useState<LeadViewMode>('table');
  const [searchInput, setSearchInput] = useState('');
  const [loading, setLoading] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [toast, setToast] = useState<ToastState | null>(null);
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set());
  const [deleteTarget, setDeleteTarget] = useState<DeleteRequest | null>(null);
  const [drawer, setDrawer] = useState<DrawerState>({
    open: false,
    mode: 'create',
    lead: null,
  });

  const [filter, setFilter] = useState<LeadFilter>({
    query: '',
    town: '',
    status: '',
    limit: 50,
    offset: 0,
  });

  const notify = useCallback((message: string, tone: ToastState['tone'] = 'info') => {
    setToast({ message, tone });
  }, []);

  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(null), 3500);
    return () => window.clearTimeout(timer);
  }, [toast]);

  // Debounce search input into filter.query
  useEffect(() => {
    const timer = window.setTimeout(() => {
      setFilter((prev) =>
        prev.query === searchInput.trim()
          ? prev
          : { ...prev, query: searchInput.trim(), offset: 0 },
      );
    }, 250);
    return () => window.clearTimeout(timer);
  }, [searchInput]);

  const loadHealth = useCallback(async () => {
    try {
      const status = await leadService.getWorkerHealth();
      setHealth(status);
    } catch {
      setHealth(null);
    }
  }, [leadService]);

  const loadMeta = useCallback(async () => {
    try {
      const nextMeta = await leadService.getMeta();
      setMeta(nextMeta);
    } catch (err) {
      notify(err instanceof Error ? err.message : 'Failed to load sidebar metadata', 'error');
    }
  }, [leadService, notify]);

  const loadLeads = useCallback(async () => {
    setLoading(true);
    try {
      const page = await leadService.getLeads(filter);
      setLeads(page.leads);
      setTotal(page.total);
      setSelectedIds(new Set());
    } catch (err) {
      notify(err instanceof Error ? err.message : 'Failed to load leads', 'error');
    } finally {
      setLoading(false);
    }
  }, [filter, leadService, notify]);

  const refreshAll = useCallback(async () => {
    await Promise.all([loadHealth(), loadMeta(), loadLeads()]);
  }, [loadHealth, loadLeads, loadMeta]);

  useEffect(() => {
    void loadLeads();
  }, [loadLeads]);

  useEffect(() => {
    void loadMeta();
    void loadHealth();
    const timer = window.setInterval(() => void loadHealth(), 15_000);
    return () => window.clearInterval(timer);
  }, [loadHealth, loadMeta]);

  useEffect(() => {
    if (!syncing) return;
    const timer = window.setInterval(() => {
      void Promise.all([loadHealth(), loadMeta(), loadLeads()]);
    }, 5_000);
    return () => window.clearInterval(timer);
  }, [loadHealth, loadLeads, loadMeta, syncing]);

  const selectStatus = useCallback((status: LeadStatus | '') => {
    setFilter((prev) => ({ ...prev, status, offset: 0 }));
  }, []);

  const toggleTown = useCallback((town: string) => {
    setFilter((prev) => ({
      ...prev,
      town: prev.town.toLowerCase() === town.toLowerCase() ? '' : town,
      offset: 0,
    }));
  }, []);

  const clearFilterKey = useCallback((key: 'status' | 'town' | 'query') => {
    if (key === 'query') setSearchInput('');
    setFilter((prev) => ({ ...prev, [key]: '', offset: 0 }));
  }, []);

  const setPageLimit = useCallback((limit: number) => {
    setFilter((prev) => ({ ...prev, limit, offset: 0 }));
  }, []);

  const prevPage = useCallback(() => {
    setFilter((prev) => ({ ...prev, offset: Math.max(0, prev.offset - prev.limit) }));
  }, []);

  const nextPage = useCallback(() => {
    setFilter((prev) =>
      prev.offset + prev.limit < total ? { ...prev, offset: prev.offset + prev.limit } : prev,
    );
  }, [total]);

  const toggleSelectLead = useCallback((id: number) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) {
        next.delete(id);
      } else {
        next.add(id);
      }
      return next;
    });
  }, []);

  const toggleSelectAllOnPage = useCallback(() => {
    setSelectedIds((prev) => {
      const pageIds = leads.map((l) => l.id);
      const allSelected = pageIds.length > 0 && pageIds.every((id) => prev.has(id));
      if (allSelected) {
        return new Set();
      }
      return new Set(pageIds);
    });
  }, [leads]);

  const clearSelection = useCallback(() => {
    setSelectedIds(new Set());
  }, []);

  const openCreateDrawer = useCallback(() => {
    setDrawer({ open: true, mode: 'create', lead: null });
  }, []);

  const openEditDrawer = useCallback(
    async (id: number) => {
      try {
        const freshLead = await leadService.getLead(id);
        setDrawer({ open: true, mode: 'edit', lead: freshLead });
      } catch (err) {
        notify(err instanceof Error ? err.message : 'Failed to open lead', 'error');
      }
    },
    [leadService, notify],
  );

  const closeDrawer = useCallback(() => {
    setDrawer((prev) => ({ ...prev, open: false }));
  }, []);

  const saveLead = useCallback(
    async (input: LeadInput) => {
      setSaving(true);
      try {
        if (drawer.mode === 'edit' && drawer.lead) {
          await leadService.updateLead(drawer.lead.id, input);
          notify('Lead updated', 'success');
        } else {
          await leadService.createLead(input);
          notify('Lead created', 'success');
        }
        setDrawer((prev) => ({ ...prev, open: false }));
        await Promise.all([loadMeta(), loadLeads()]);
      } catch (err) {
        notify(err instanceof Error ? err.message : 'Failed to save lead', 'error');
      } finally {
        setSaving(false);
      }
    },
    [drawer.lead, drawer.mode, leadService, loadLeads, loadMeta, notify],
  );

  const requestDelete = useCallback((lead: LeadEntity) => {
    setDeleteTarget({ kind: 'single', lead });
  }, []);

  const requestBulkDelete = useCallback(() => {
    const ids = Array.from(selectedIds);
    if (ids.length === 0) return;
    setDeleteTarget({ kind: 'bulk', ids });
  }, [selectedIds]);

  const requestDeleteAll = useCallback(() => {
    if (meta.total === 0) return;
    setDeleteTarget({ kind: 'all', totalCount: meta.total });
  }, [meta.total]);

  const cancelDelete = useCallback(() => {
    setDeleteTarget(null);
  }, []);

  const confirmDelete = useCallback(async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      if (deleteTarget.kind === 'single') {
        await leadService.deleteLead(deleteTarget.lead.id);
        setDrawer((prev) =>
          prev.lead?.id === deleteTarget.lead.id ? { ...prev, open: false } : prev,
        );
        notify('Lead deleted', 'success');
      } else if (deleteTarget.kind === 'bulk') {
        const count = await leadService.deleteSelectedLeads(deleteTarget.ids);
        setDrawer({ open: false, mode: 'create', lead: null });
        notify(`Deleted ${count} selected lead${count === 1 ? '' : 's'}`, 'success');
      } else {
        const count = await leadService.deleteAllLeads();
        setDrawer({ open: false, mode: 'create', lead: null });
        setFilter((prev) => ({ ...prev, offset: 0 }));
        notify(`Deleted all ${count} lead${count === 1 ? '' : 's'} from database`, 'success');
      }

      setDeleteTarget(null);
      setSelectedIds(new Set());
      await Promise.all([loadMeta(), loadLeads()]);
    } catch (err) {
      notify(err instanceof Error ? err.message : 'Failed to delete lead(s)', 'error');
    } finally {
      setDeleting(false);
    }
  }, [deleteTarget, leadService, loadLeads, loadMeta, notify]);

  const syncNow = useCallback(async () => {
    setSyncing(true);
    try {
      const summary = await leadService.syncNow();
      notify(
        `Sync complete: ${summary.newSaved} qualified saved (${summary.lowEquitySkipped} < $100k, ${summary.duplicatesSkipped} cached)`,
        'success',
      );
      await refreshAll();
    } catch (err) {
      await refreshAll();
      notify(err instanceof Error ? err.message : 'Scrape sync failed', 'error');
    } finally {
      setSyncing(false);
    }
  }, [leadService, notify, refreshAll]);

  return {
    leads,
    total,
    meta,
    health,
    filter,
    viewMode,
    setViewMode,
    searchInput,
    setSearchInput,
    loading,
    syncing,
    saving,
    deleting,
    toast,
    selectedIds,
    drawer,
    deleteTarget,
    selectStatus,
    toggleTown,
    clearFilterKey,
    setPageLimit,
    prevPage,
    nextPage,
    toggleSelectLead,
    toggleSelectAllOnPage,
    clearSelection,
    refreshAll,
    openCreateDrawer,
    openEditDrawer,
    closeDrawer,
    saveLead,
    requestDelete,
    requestBulkDelete,
    requestDeleteAll,
    cancelDelete,
    confirmDelete,
    syncNow,
  };
}
