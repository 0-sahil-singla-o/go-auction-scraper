import { ConfirmModal } from './presentation/components/common/ConfirmModal';
import { Toast } from './presentation/components/common/Toast';
import { Sidebar } from './presentation/components/layout/Sidebar';
import { TopBar } from './presentation/components/layout/TopBar';
import { LeadCardView } from './presentation/components/leads/LeadCardView';
import { LeadDrawer } from './presentation/components/leads/LeadDrawer';
import { LeadTableView } from './presentation/components/leads/LeadTableView';
import { LeadToolbar } from './presentation/components/leads/LeadToolbar';
import { useLeadsWorkspace } from './presentation/hooks/useLeadsWorkspace';

export default function App() {
  const vm = useLeadsWorkspace();

  const start = vm.total === 0 ? 0 : vm.filter.offset + 1;
  const end = Math.min(vm.filter.offset + vm.leads.length, vm.total);

  return (
    <div className="workspace-root">
      <TopBar
        searchInput={vm.searchInput}
        onSearchChange={vm.setSearchInput}
        health={vm.health}
        syncing={vm.syncing}
        onSyncNow={vm.syncNow}
        onAddLead={vm.openCreateDrawer}
      />

      <div className="app-shell">
        <Sidebar
          meta={vm.meta}
          selectedStatus={vm.filter.status}
          selectedTown={vm.filter.town}
          onSelectStatus={vm.selectStatus}
          onToggleTown={vm.toggleTown}
          onClearTown={() => vm.clearFilterKey('town')}
        />

        <main className="main-content">
          <LeadToolbar
            filter={vm.filter}
            viewMode={vm.viewMode}
            loading={vm.loading}
            totalLeadsInDb={vm.meta.total}
            selectedCount={vm.selectedIds.size}
            onViewModeChange={vm.setViewMode}
            onLimitChange={vm.setPageLimit}
            onClearFilter={vm.clearFilterKey}
            onClearSelection={vm.clearSelection}
            onBulkDelete={vm.requestBulkDelete}
            onDeleteAll={vm.requestDeleteAll}
            onRefresh={vm.refreshAll}
          />

          {vm.viewMode === 'table' ? (
            <LeadTableView
              leads={vm.leads}
              loading={vm.loading}
              selectedIds={vm.selectedIds}
              onToggleSelect={vm.toggleSelectLead}
              onToggleSelectAll={vm.toggleSelectAllOnPage}
              onEdit={(lead) => void vm.openEditDrawer(lead.id)}
              onDelete={vm.requestDelete}
            />
          ) : (
            <LeadCardView
              leads={vm.leads}
              loading={vm.loading}
              selectedIds={vm.selectedIds}
              onToggleSelect={vm.toggleSelectLead}
              onEdit={(lead) => void vm.openEditDrawer(lead.id)}
              onDelete={vm.requestDelete}
            />
          )}

          <footer className="pagination-bar">
            <span className="pagination-info">
              {vm.total === 0
                ? 'Showing 0 of 0 leads'
                : `Showing ${start}–${end} of ${vm.total} leads`}
            </span>
            <div className="pagination-controls">
              <button
                className="btn btn-light"
                type="button"
                disabled={vm.filter.offset === 0}
                onClick={vm.prevPage}
              >
                ← Previous
              </button>
              <button
                className="btn btn-light"
                type="button"
                disabled={vm.filter.offset + vm.filter.limit >= vm.total}
                onClick={vm.nextPage}
              >
                Next →
              </button>
            </div>
          </footer>
        </main>
      </div>

      <LeadDrawer
        drawer={vm.drawer}
        saving={vm.saving}
        onClose={vm.closeDrawer}
        onSave={(input) => void vm.saveLead(input)}
        onRequestDelete={vm.requestDelete}
      />

      <ConfirmModal
        target={vm.deleteTarget}
        deleting={vm.deleting}
        onCancel={vm.cancelDelete}
        onConfirm={() => void vm.confirmDelete()}
      />

      <Toast toast={vm.toast} />
    </div>
  );
}
