// The list of maintenance windows and blackouts, with where each stands
// now, and the nodes that no window ever opens.

import { fetchJSON, escapeHtml, requirePermission, hasPermission, withLoading, t, tn } from './app.js';
import { recurrenceText, kindBadge, formatInZone, closedReason } from './windows-common.js';
import { isSpent } from './window-rules.js';

if (requirePermission('orchestrator:read')) {
  const results = document.getElementById('results');
  const neverEl = document.getElementById('never-open');
  const canManage = hasPermission('windows:manage');
  if (canManage) document.getElementById('new-window').style.display = '';

  function stateHTML(w) {
    if (isSpent(w)) {
      return `<vox-badge variant="danger">${escapeHtml(t('Over'))}</vox-badge>
        <div class="vox-ts-sm vox-color-text-2">${escapeHtml(t('Its nodes stay closed until this window is changed or deleted.'))}</div>`;
    }
    if (w.active) {
      const until = escapeHtml(t('Until {when}', { when: formatInZone(w.current.end, w.timeZone) }));
      return `<vox-badge variant="${w.kind === 'blackout' ? 'warning' : 'success'}">${escapeHtml(t('In force'))}</vox-badge> <div class="vox-ts-sm">${until}</div>`;
    }
    return `<vox-badge variant="neutral">${escapeHtml(w.next ? t('Waiting') : t('Over'))}</vox-badge>`;
  }

  function render(items) {
    if (items.length === 0) {
      results.innerHTML = `
        <vox-empty-state heading="${escapeHtml(t('No maintenance windows'))}">
          <vox-icon slot="icon" name="orchestrate" size="lg"></vox-icon>
          ${escapeHtml(t('Without one, jobs can start on every node at any time.'))}
        </vox-empty-state>`;
      return;
    }
    const rows = items.map((w) => `
      <tr>
        <th scope="row">${canManage ? `<a href="/window-edit.html?id=${w.id}">${escapeHtml(w.name)}</a>` : escapeHtml(w.name)}</th>
        <td>${kindBadge(w)}</td>
        <td>${w.groups.map((g) => `<a href="/group.html?id=${g.id}">${escapeHtml(g.name)}</a>`).join(', ')}</td>
        <td>${escapeHtml(recurrenceText(w))}</td>
        <td>${escapeHtml(w.covers === 'patch' ? t('Patch runs only') : t('Every job'))}</td>
        <td>${stateHTML(w)}</td>
        <td>${w.next ? escapeHtml(formatInZone(w.next.start, w.timeZone)) : '—'}</td>
      </tr>`).join('');
    results.innerHTML = `
      <div class="vox-table-wrap">
        <table class="vox-table vox-table--striped">
          <thead><tr>
            <th scope="col">${t('Name')}</th><th scope="col">${t('Kind')}</th><th scope="col">${t('Node groups')}</th>
            <th scope="col">${t('When')}</th><th scope="col">${t('Holds')}</th><th scope="col">${t('State')}</th><th scope="col">${t('Next')}</th>
          </tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>`;
  }

  // Shown apart from the list: it reads every node's facts, which can
  // take a while or fail when the list itself does not.
  async function loadNeverOpen() {
    try {
      const { items } = await fetchJSON('/api/v1/windows/never-open');
      if (!items || items.length === 0) return;
      const list = items.map((c) => `<li><a href="/node.html?name=${encodeURIComponent(c.certname)}">${escapeHtml(c.certname)}</a>: ${escapeHtml(closedReason(c))}</li>`).join('');
      neverEl.innerHTML = `
        <vox-alert variant="warning" class="vox-m-bottom-lg">
          ${escapeHtml(tn(
            '{count} node does not open in the next year, so jobs held to its windows need an override. The windows of its node groups do not overlap, or a one-off window is over.',
            '{count} nodes do not open in the next year, so jobs held to their windows need an override. The windows of their node groups do not overlap, or a one-off window is over.',
            items.length))}
          <vox-disclosure summary="${escapeHtml(t('Which nodes'))}"><ul class="closed-nodes">${list}</ul></vox-disclosure>
        </vox-alert>`;
    } catch (err) {
      neverEl.innerHTML = `<vox-alert variant="warning" class="vox-m-bottom-lg">${escapeHtml(
        t('Which nodes are open could not be worked out, so jobs that change nodes are refused for now: {error}', { error: err.message }))}</vox-alert>`;
    }
  }

  async function load() {
    try {
      const { items } = await withLoading(results, () => fetchJSON('/api/v1/windows'));
      render(items);
      if (items.length > 0) loadNeverOpen();
    } catch (err) {
      results.innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
    }
  }

  load();
}
