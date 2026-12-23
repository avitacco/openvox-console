// The Benchmarks page: each profile nodes are scanned for with the
// fleet's figures, and the node groups that are scanned on an interval.

import {
  confirmDialog, escapeHtml, fetchJSON, formatDateTime, formatNumber, hasPermission, requirePermission, t, tn, withLoading,
} from './app.js';
import { BENCHMARKS, gaps, notScannedHTML, openAssignDialog, openScanDialog, percentOrDash, profileNoteHTML, profileTitle } from './benchmark-common.js';

if (requirePermission('compliance:read')) {
  const el = (id) => document.getElementById(id);
  const canManage = hasPermission('compliance:manage');
  if (canManage) el('assign').style.display = '';
  if (hasPermission('orchestrator:run')) el('scan').style.display = '';
  if (!hasPermission('nodes:read')) el('policy-tab').remove();

  function profileLink(p, query = '') {
    return `<a href="/benchmark.html?profile=${encodeURIComponent(p.profile)}${query}">${escapeHtml(profileTitle(p))}</a>${profileNoteHTML(p)}`;
  }

  function renderProfiles(items) {
    if (items.length === 0) {
      el('profiles').innerHTML = `
        <vox-empty-state heading="${escapeHtml(t('No node has been scanned'))}">
          <vox-icon slot="icon" name="shield" size="lg"></vox-icon>
          ${escapeHtml(t('Assign a benchmark to a node group to have its nodes scanned.'))}
        </vox-empty-state>`;
      return;
    }
    const rows = items.map((p) => `
      <tr>
        <th scope="row">${profileLink(p)}</th>
        <td>${escapeHtml(percentOrDash(p.percent))}</td>
        <td>${escapeHtml(percentOrDash(p.percentAccepted))}</td>
        <td>${formatNumber(p.failed)}</td>
        <td>${formatNumber(gaps(p))}</td>
        <td>${escapeHtml(t('{scanned} of {count}', { scanned: formatNumber(p.scanned), count: formatNumber(p.nodes) }))}${notScannedHTML(p.reasons)}</td>
        <td>${escapeHtml(formatDateTime(p.oldestScan)) || '—'}</td>
      </tr>`).join('');
    el('profiles').innerHTML = `
      <div class="vox-table-wrap benchmark-table">
        <table class="vox-table vox-table--striped">
          <thead><tr><th scope="col">${t('Benchmark')}</th><th scope="col">${t('Rules passed')}</th><th scope="col">${t('Without accepted failures')}</th>
            <th scope="col">${t('Failures')}</th><th scope="col">${t('No answer')}</th><th scope="col">${t('Nodes scanned')}</th><th scope="col">${t('Oldest scan')}</th></tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>
      <p class="vox-ts-sm vox-color-text-2">${escapeHtml(t('The percentage is of the rules that passed or failed. Rules that ended in an error or were not checked are counted under No answer, never as passes.'))}</p>`;
  }

  function renderAssignments(items) {
    if (items.length === 0) {
      el('assignments').innerHTML = `<p class="vox-color-text-2">${escapeHtml(t('No node group is scanned on an interval.'))}</p>`;
      return;
    }
    const rows = items.map((a, i) => `
      <tr>
        <th scope="row"><a href="/group.html?id=${a.groupId}">${escapeHtml(a.groupName)}</a></th>
        <td>${profileLink(a, `&group=${a.groupId}`)}</td>
        <td>${escapeHtml(tn('Every day', 'Every {count} days', a.intervalDays))}</td>
        <td>${escapeHtml(t('{scanned} of {count}', { scanned: formatNumber(a.scanned), count: formatNumber(a.nodes) }))}</td>
        <td>${escapeHtml(percentOrDash(a.percent))}</td>
        ${canManage ? `<td><div class="vox-display-flex vox-gap-sm">
          <vox-button size="sm" variant="alt" data-edit="${i}" aria-label="${escapeHtml(t('Change the benchmark of {group}', { group: a.groupName }))}">${t('Change')}</vox-button>
          <vox-button size="sm" variant="alt" data-remove="${i}" aria-label="${escapeHtml(t('Stop scanning {group}', { group: a.groupName }))}">${t('Remove')}</vox-button></div></td>` : ''}
      </tr>`).join('');
    el('assignments').innerHTML = `
      <div class="vox-table-wrap benchmark-table">
        <table class="vox-table vox-table--striped">
          <thead><tr><th scope="col">${t('Node group')}</th><th scope="col">${t('Benchmark')}</th><th scope="col">${t('Scan interval')}</th><th scope="col">${t('Nodes scanned')}</th>
            <th scope="col">${t('Rules passed')}</th>${canManage ? `<th scope="col"><span class="vox-sr-only">${t('Actions')}</span></th>` : ''}</tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>`;
    el('assignments').querySelectorAll('[data-edit]').forEach((b) => b.addEventListener('click', () => openAssignDialog({ assignment: items[b.dataset.edit], onSaved: load })));
    el('assignments').querySelectorAll('[data-remove]').forEach((b) => b.addEventListener('click', () => remove(items[b.dataset.remove])));
  }

  async function remove(a) {
    const confirmed = await confirmDialog({
      heading: t('Stop scanning this group?'),
      body: `<p>${escapeHtml(t('The nodes of {group} are no longer scanned for {profile} on an interval. The results so far are kept.', { group: a.groupName, profile: profileTitle(a) }))}</p>`,
      confirmLabel: t('Stop scanning'),
      danger: true,
    });
    if (!confirmed) return;
    el('assignments-error').innerHTML = '';
    try {
      await fetchJSON(`${BENCHMARKS}/assignments/${a.id}`, { method: 'DELETE' });
      await load();
    } catch (err) {
      el('assignments-error').innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
    }
  }

  async function load() {
    try {
      const data = await withLoading(el('profiles'), () => fetchJSON(BENCHMARKS));
      renderProfiles(data.items);
      renderAssignments(data.assignments);
    } catch (err) {
      el('profiles').innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
      el('assignments').innerHTML = '';
    }
  }

  el('assign').addEventListener('click', () => openAssignDialog({ onSaved: load }));
  el('scan').addEventListener('click', () => openScanDialog({ onStarted: load }));
  load();
}
