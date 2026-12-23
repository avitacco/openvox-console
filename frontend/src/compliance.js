// The Compliance page: how much of the fleet matches its Puppet code, how
// that has changed, what drifted, and every node with its state. One group
// filter covers all of it; the state filter only the list of nodes.

import {
  bindPagination, downloadFile, escapeHtml, fetchJSON, formatDateTime, formatNumber, hasPermission,
  paginationHTML, sendJSON, t, tn, treeOrder, withLoading,
} from './app.js';
import { percentText, renderTrend, stateLabels } from './trend-chart.js';
import { STATES } from './trend-data.js';

const API = '/api/v1/compliance/policy';
const PAGE_SIZE = 50;
const VARIANTS = { compliant: 'tip', corrected: 'accent', pending: 'warning', failed: 'danger', not_reporting: 'neutral' };

const $ = (id) => document.getElementById(id);
const groupFilter = $('group-filter');
const stateFilter = $('state-filter');
const trendDays = $('trend-days');
const figures = $('figures');
const nodesEl = $('nodes');
const driftEl = $('drift');
const trendEl = $('trend');
const limit = $('limit');

let currentPage = 1;
let settingsShown = false;

function reasonText(reason) {
  return {
    never_reported: t('It has never sent a report'),
    stale: t('Its last report is older than the limit'),
    failed: t('Its last run failed'),
    noop_pending: t('Its last run was no-op and left changes unmade'),
    partial_pending: t('Its last run skipped changes that are set to no-op'),
    corrected: t('Its last run put back something changed outside Puppet'),
    noop_clean: t('Its last run was no-op and found nothing to change'),
    changed: t('Its last run applied new code'),
    drift_unknown: t('Its last run changed something. openvoxdb no longer has the details, so drift cannot be told'),
    unchanged: t('Its last run had nothing to change'),
  }[reason] || reason;
}

function errorHTML(err) {
  return `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
}

function params(extra = {}) {
  const out = new URLSearchParams(extra);
  if (groupFilter.value) out.set('group', groupFilter.value);
  return out;
}

function nodeParams(extra) {
  const out = params(extra);
  if (stateFilter.value === 'unmanaged') out.set('unmanaged', 'true');
  else if (stateFilter.value) out.set('state', stateFilter.value);
  return out;
}

function renderFigures(data) {
  if (data.total === 0) {
    figures.innerHTML = `<vox-empty-state heading="${t('No nodes')}">${t('There are no nodes here to count.')}</vox-empty-state>`;
    return;
  }
  const labels = stateLabels();
  const stats = STATES.map((s) => `<vox-stat value="${formatNumber(data.counts[s])}" label="${escapeHtml(labels[s])}"></vox-stat>`).join('');
  const notes = [];
  if (data.unmanaged > 0) {
    notes.push(tn(
      '{count} node is unmanaged: no node group gives it any class, so it matches code that asks nothing of it.',
      '{count} nodes are unmanaged: no node group gives them any class, so they match code that asks nothing of them.',
      data.unmanaged, { count: formatNumber(data.unmanaged) }));
  }
  if (data.driftUnknown > 0) {
    notes.push(tn(
      '{count} node counted as compliant changed something in its last run, and openvoxdb no longer has the details, so whether it was drift cannot be told.',
      '{count} nodes counted as compliant changed something in their last run, and openvoxdb no longer has the details, so whether it was drift cannot be told.',
      data.driftUnknown, { count: formatNumber(data.driftUnknown) }));
  }
  figures.innerHTML = `
    <p class="compliance-headline"><strong>${escapeHtml(percentText((100 * data.matching) / data.total))}</strong>
      <span>${escapeHtml(tn('{matching} of {count} node matches its code', '{matching} of {count} nodes match their code', data.total, { matching: formatNumber(data.matching), count: formatNumber(data.total) }))}</span></p>
    <vox-grid min="10rem">${stats}</vox-grid>
    <p class="vox-ts-sm vox-color-text-2">${escapeHtml(t('Compliant and drift corrected nodes match. A node is not reporting after {hours} h without a report.', { hours: formatNumber(data.limitHours) }))}</p>
    ${notes.map((n) => `<vox-alert variant="info" class="vox-m-top-sm">${escapeHtml(n)}</vox-alert>`).join('')}`;
}

function renderNodes(page) {
  if (page.items.length === 0) {
    nodesEl.innerHTML = `<vox-empty-state heading="${t('No nodes match')}"><vox-icon slot="icon" name="search" size="lg"></vox-icon>${t('Try a different state or group.')}</vox-empty-state>`;
    return;
  }
  const labels = stateLabels();
  const rows = page.items.map((n) => `
    <tr>
      <th scope="row"><a href="/node.html?name=${encodeURIComponent(n.certname)}">${escapeHtml(n.certname)}</a></th>
      <td><vox-badge variant="${VARIANTS[n.state]}">${escapeHtml(labels[n.state])}</vox-badge>${n.unmanaged ? ` <vox-badge variant="neutral">${t('Unmanaged')}</vox-badge>` : ''}</td>
      <td>${escapeHtml(reasonText(n.reason))}</td>
      <td>${escapeHtml(formatDateTime(n.reportedAt)) || '—'}</td>
    </tr>`).join('');
  nodesEl.innerHTML = `
    <div class="vox-table-wrap">
      <table class="vox-table vox-table--striped">
        <thead><tr><th scope="col">${t('Node')}</th><th scope="col">${t('State')}</th><th scope="col">${t('Why')}</th><th scope="col">${t('Last report')}</th></tr></thead>
        <tbody>${rows}</tbody>
      </table>
    </div>
    ${paginationHTML(page.page, page.pageSize, page.total)}`;
  bindPagination(nodesEl, (target) => {
    currentPage = target;
    loadFleet();
  });
}

// Answers can arrive out of order when filters change quickly; only the
// newest of each kind is shown.
const newest = {};
async function latest(kind, el, work, render) {
  const mine = (newest[kind] = (newest[kind] || 0) + 1);
  try {
    const data = await withLoading(el, work);
    if (mine === newest[kind]) render(data);
  } catch (err) {
    if (mine !== newest[kind]) return;
    el.innerHTML = errorHTML(err);
    // Never figures from one answer beside an error from the next.
    if (kind === 'fleet') figures.innerHTML = '';
  }
}

function loadFleet() {
  return latest('fleet', nodesEl, () => fetchJSON(`${API}?${nodeParams({ page: currentPage, pageSize: PAGE_SIZE })}`), (data) => {
    renderFigures(data);
    renderNodes(data.nodes);
    if (hasPermission('nodes:manage') && !settingsShown) {
      settingsShown = true;
      $('settings').style.display = '';
      limit.value = String(data.limitHours);
    }
  });
}

function loadTrend() {
  return latest('trend', trendEl, () => fetchJSON(`${API}/trend?${params({ days: trendDays.value })}`), (data) => {
    renderTrend(trendEl, { ...data, group: groupFilter.value });
  });
}

function renderDrift(data) {
  if (data.items.length === 0) {
    driftEl.innerHTML = `<p class="vox-color-text-2">${t('Nothing had to be put back.')}</p>`;
    return;
  }
  const rows = data.items.map((d, i) => `
    <tr>
      <th scope="row"><code>${escapeHtml(`${d.type}[${d.title}]`)}</code></th>
      <td>${formatNumber(d.nodes)}</td>
      <td>${formatNumber(d.times)}</td>
      <td>${escapeHtml(formatDateTime(d.last))}</td>
      <td><vox-button size="sm" variant="alt" data-drift="${i}" aria-expanded="false" aria-label="${escapeHtml(t('Show the nodes {resource} was put back on', { resource: `${d.type}[${d.title}]` }))}">${t('Show nodes')}</vox-button></td>
    </tr>
    <tr data-drift-nodes="${i}" hidden><td colspan="5"></td></tr>`).join('');
  driftEl.innerHTML = `
    <div class="vox-table-wrap">
      <table class="vox-table">
        <thead><tr><th scope="col">${t('Resource')}</th><th scope="col">${t('Nodes')}</th><th scope="col">${t('Times put back')}</th><th scope="col">${t('Last')}</th><th scope="col"><span class="vox-sr-only">${t('Show nodes')}</span></th></tr></thead>
        <tbody>${rows}</tbody>
      </table>
    </div>
    ${data.total > data.items.length ? `<p class="vox-ts-sm vox-color-text-2">${escapeHtml(t('The first {shown} of {total} resources.', { shown: formatNumber(data.items.length), total: formatNumber(data.total) }))}</p>` : ''}`;
  driftEl.querySelectorAll('[data-drift]').forEach((button) => {
    button.addEventListener('click', () => toggleDrift(button, data.items[button.dataset.drift]));
  });
}

async function toggleDrift(button, resource) {
  const row = driftEl.querySelector(`[data-drift-nodes="${button.dataset.drift}"]`);
  row.hidden = !row.hidden;
  button.setAttribute('aria-expanded', String(!row.hidden));
  button.textContent = row.hidden ? t('Show nodes') : t('Hide nodes');
  if (row.hidden || row.dataset.loaded) return;
  const cell = row.firstElementChild;
  try {
    const data = await withLoading(cell, () => fetchJSON(`${API}/drift/nodes?${params({ type: resource.type, title: resource.title })}`));
    row.dataset.loaded = 'true';
    const items = data.items.map((n) => {
      const when = escapeHtml(formatDateTime(n.last));
      const report = n.report
        ? `<a href="/report.html?id=${encodeURIComponent(n.report)}&node=${encodeURIComponent(n.certname)}">${escapeHtml(t('Report of {date}', { date: formatDateTime(n.last) }))}</a>`
        : when;
      return `<li><a href="/node.html?name=${encodeURIComponent(n.certname)}">${escapeHtml(n.certname)}</a> · ${report}</li>`;
    }).join('');
    cell.innerHTML = `<ul class="drift-nodes">${items}</ul>${data.total > data.items.length
      ? `<p class="vox-ts-sm vox-color-text-2">${escapeHtml(t('The latest {shown} of {total} nodes.', { shown: formatNumber(data.items.length), total: formatNumber(data.total) }))}</p>` : ''}`;
  } catch (err) {
    cell.innerHTML = errorHTML(err);
  }
}

function loadDrift() {
  return latest('drift', driftEl, () => fetchJSON(`${API}/drift?${params()}`), renderDrift);
}

async function exportCSV(button, url) {
  $('export-error').innerHTML = '';
  button.disabled = true;
  try {
    await downloadFile(url);
  } catch (err) {
    $('export-error').innerHTML = errorHTML(err);
  } finally {
    button.disabled = false;
    updateExports();
  }
}

// Which nodes were unmanaged is not in the history, so there is nothing to
// export for that filter.
function updateExports() {
  $('export-history').disabled = stateFilter.value === 'unmanaged';
}

$('export-nodes').addEventListener('click', (e) => exportCSV(e.currentTarget, `${API}/export/nodes?${nodeParams()}`));
$('export-history').addEventListener('click', (e) => exportCSV(e.currentTarget, `${API}/export/history?${nodeParams({ days: trendDays.value })}`));

$('limit-save').addEventListener('click', async (e) => {
  const button = e.currentTarget;
  const result = $('settings-result');
  result.innerHTML = '';
  button.disabled = true;
  try {
    const saved = await sendJSON(`${API}/settings`, 'PUT', { limitHours: Number(limit.value) });
    limit.value = String(saved.limitHours);
    result.innerHTML = `<vox-alert variant="success">${t('Saved.')}</vox-alert>`;
    await loadFleet();
  } catch (err) {
    result.innerHTML = errorHTML(err);
  } finally {
    button.disabled = false;
  }
});

async function loadGroups() {
  if (!hasPermission('classifier:read')) return;
  try {
    const groups = (await fetchJSON('/api/v1/groups?all=true')).items;
    groupFilter.innerHTML = `<option value="">${t('All')}</option>${treeOrder(groups)
      .filter(({ group }) => !group.isRoot)
      .map(({ group, depth }) => `<option value="${group.id}">${escapeHtml(`${'\u00a0\u00a0'.repeat(depth - 1)}${group.name}`)}</option>`).join('')}`;
    $('group-row').style.display = '';
  } catch {
    // The filter stays hidden; the page covers every node without it.
  }
}

groupFilter.addEventListener('change', () => {
  currentPage = 1;
  loadFleet();
  loadTrend();
  loadDrift();
});
stateFilter.addEventListener('change', () => {
  currentPage = 1;
  updateExports();
  loadFleet();
});
trendDays.addEventListener('change', loadTrend);

if (hasPermission('compliance:read')) $('compliance-tabs').style.display = '';
loadGroups();
loadFleet();
loadTrend();
loadDrift();
