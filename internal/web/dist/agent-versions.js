// The Agent versions page (add-openvox-agent-migration): which Puppet
// agent package each node runs against the target version, the target
// itself, and starting an upgrade run on chosen nodes.

import { fetchJSON, sendJSON, escapeHtml, requirePermission, hasPermission, withLoading, t, tn, formatDateTime } from './app.js';
import { STATES, stateHTML, targetLabel, openUpgradeDialog } from './puppet-agent.js';

if (requirePermission('nodes:read')) {
  const canManage = hasPermission('nodes:manage');
  const pageError = document.getElementById('page-error');
  const targetCurrent = document.getElementById('target-current');
  const targetForm = document.getElementById('target-form');
  const targetCollection = document.getElementById('target-collection');
  const targetVersion = document.getElementById('target-version');
  const targetSave = document.getElementById('target-save');
  const targetError = document.getElementById('target-error');
  const countsEl = document.getElementById('counts');
  const nodesEl = document.getElementById('nodes');
  const stateFilter = document.getElementById('state-filter');
  const nameFilter = document.getElementById('name-filter');
  const selectionCount = document.getElementById('selection-count');
  const upgradeSelected = document.getElementById('upgrade-selected');

  let fleet = { target: null, counts: {}, nodes: [] };
  const selected = new Set();

  function shown() {
    const state = stateFilter.value;
    const name = String(nameFilter.value || '').toLowerCase();
    return fleet.nodes.filter((n) => (!state || n.state === state) && (!name || n.certname.toLowerCase().includes(name)));
  }

  function renderTarget() {
    const target = fleet.target;
    targetCurrent.innerHTML = target
      ? `<p class="vox-m-y-none"><strong>openvox-agent ${escapeHtml(targetLabel(target))}</strong>
           <span class="vox-ts-sm vox-color-text-2">${escapeHtml(t('set by {user}, {time}', { user: target.updatedBy, time: formatDateTime(target.updatedAt) }))}</span></p>`
      : `<p class="vox-m-y-none">${escapeHtml(t('No target version is set. Set one to upgrade nodes.'))}</p>`;
    if (canManage) {
      targetForm.style.display = '';
      if (target) {
        targetCollection.value = String(target.collection);
        targetVersion.value = target.version || '';
      }
    }
  }

  function renderCounts() {
    countsEl.innerHTML = Object.entries(STATES)
      .map(([state, s]) => `<vox-stat value="${fleet.counts[state] ?? 0}" label="${escapeHtml(t(s.label))}"></vox-stat>`)
      .join('');
  }

  function renderSelection() {
    const visible = new Set(shown().map((n) => n.certname));
    for (const c of selected) if (!visible.has(c)) selected.delete(c);
    selectionCount.textContent = selected.size ? tn('{count} node selected', '{count} nodes selected', selected.size) : '';
    upgradeSelected.disabled = selected.size === 0 || !fleet.target;
    upgradeSelected.title = fleet.target ? '' : t('Set a target version first.');
  }

  function renderNodes() {
    const nodes = shown();
    if (nodes.length === 0) {
      nodesEl.innerHTML = `<vox-empty-state heading="${escapeHtml(t('No nodes to show'))}"></vox-empty-state>`;
      renderSelection();
      return;
    }
    const check = (c) => (canManage ? `<td><vox-checkbox data-select="${escapeHtml(c)}"${selected.has(c) ? ' checked' : ''}></vox-checkbox></td>` : '');
    const rows = nodes.map((n) => `
      <tr>
        ${check(n.certname)}
        <td><a href="/node.html?name=${encodeURIComponent(n.certname)}">${escapeHtml(n.certname)}</a></td>
        <td>${escapeHtml(n.package || '')}</td>
        <td>${escapeHtml(n.version || '')}</td>
        <td>${stateHTML(n)}</td>
      </tr>`).join('');
    nodesEl.innerHTML = `
      <div class="vox-table-wrap">
        <table class="vox-table vox-table--striped">
          <thead><tr>
            ${canManage ? `<th scope="col"><vox-checkbox id="select-all" aria-label="${escapeHtml(t('Select all shown'))}"></vox-checkbox></th>` : ''}
            <th scope="col">${t('Node')}</th><th scope="col">${t('Package')}</th><th scope="col">${t('Version')}</th><th scope="col">${t('State')}</th>
          </tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>`;
    nodesEl.querySelectorAll('vox-checkbox[data-select]').forEach((el) => {
      el.addEventListener('change', () => {
        if (el.checked) selected.add(el.dataset.select);
        else selected.delete(el.dataset.select);
        renderSelection();
        syncSelectAll();
      });
    });
    const selectAll = document.getElementById('select-all');
    selectAll?.addEventListener('change', () => {
      for (const n of shown()) {
        if (selectAll.checked) selected.add(n.certname);
        else selected.delete(n.certname);
      }
      renderNodes();
    });
    syncSelectAll();
    renderSelection();
  }

  function syncSelectAll() {
    const selectAll = document.getElementById('select-all');
    if (!selectAll) return;
    const visible = shown();
    selectAll.checked = visible.length > 0 && visible.every((n) => selected.has(n.certname));
  }

  async function load() {
    try {
      fleet = await withLoading(nodesEl, () => fetchJSON('/api/v1/puppet-agents'));
      pageError.innerHTML = '';
    } catch (err) {
      pageError.innerHTML = `<vox-alert variant="danger" class="vox-m-bottom-md">${escapeHtml(err.message)}</vox-alert>`;
      return;
    }
    renderTarget();
    renderCounts();
    renderNodes();
  }

  targetSave.addEventListener('click', async () => {
    targetError.innerHTML = '';
    targetSave.disabled = true;
    try {
      await sendJSON('/api/v1/puppet-agents/target', 'PUT', {
        collection: Number(targetCollection.value),
        version: String(targetVersion.value || '').trim(),
      });
      await load();
    } catch (err) {
      targetError.innerHTML = `<vox-alert variant="danger" class="vox-m-top-sm">${escapeHtml(err.message)}</vox-alert>`;
    } finally {
      targetSave.disabled = false;
    }
  });

  if (canManage) {
    upgradeSelected.style.display = '';
    upgradeSelected.addEventListener('click', () => openUpgradeDialog([...selected].sort()));
  }
  stateFilter.addEventListener('change', renderNodes);
  nameFilter.addEventListener('input', renderNodes);
  load();
}
