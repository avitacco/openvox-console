// One benchmark profile: how the nodes do, the trend, the rules that did
// not pass with the nodes behind each, the exceptions, and every node. The
// group filter covers all of it.

import {
  bindPagination, confirmDialog, downloadFile, escapeHtml, fetchJSON, formatNumber, hasPermission, paginationHTML, qs,
  requirePermission, severityBadge, t, tn, treeOrder, withLoading, focusControl,
} from './app.js';
import {
  BENCHMARKS, dayText, exceptionHTML, gaps, lastScanHTML, notScannedHTML, openAcceptDialog, openScanDialog, outcomeBadge, percentOrDash, profileNoteHTML, profileTitle, ruleTextHTML,
} from './benchmark-common.js';
import { setSelectValue } from './target-picker.js';
import { renderBenchmarkTrend } from './trend-chart.js';

if (requirePermission('compliance:read')) {
  const profile = qs('profile') || '';
  const API = `${BENCHMARKS}/results/${encodeURIComponent(profile)}`;
  const PAGE_SIZE = 50;
  const el = (id) => document.getElementById(id);
  const canManage = hasPermission('compliance:manage');
  let group = qs('group') || '';
  let currentPage = 1;

  if (hasPermission('orchestrator:run')) el('scan').style.display = '';
  el('heading').textContent = profile;
  el('breadcrumb-current').textContent = profile;

  const errorHTML = (err) => `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;

  function params(extra = {}) {
    const out = new URLSearchParams(extra);
    if (group) out.set('group', group);
    return out;
  }

  // Answers can arrive out of order when filters change quickly; only the
  // newest of each kind is shown.
  const newest = {};
  async function latest(kind, place, work, render) {
    const mine = (newest[kind] = (newest[kind] || 0) + 1);
    try {
      const data = await withLoading(place, work);
      if (mine === newest[kind]) render(data);
    } catch (err) {
      if (mine !== newest[kind]) return;
      place.innerHTML = errorHTML(err);
      if (kind === 'nodes') el('figures').innerHTML = '';
    }
  }

  function renderFigures(s) {
    el('heading').textContent = profileTitle(s);
    el('breadcrumb-current').textContent = profileTitle(s);
    el('titles').innerHTML = profileNoteHTML(s);
    const notScanned = s.nodes - s.scanned;
    const missing = notScanned > 0
      ? `<vox-alert variant="warning" class="vox-m-top-sm">${escapeHtml(tn('{count} node is not in these figures, because it has not been scanned.', '{count} nodes are not in these figures, because they have not been scanned.', notScanned, { count: formatNumber(notScanned) }))}${notScannedHTML(s.reasons)}</vox-alert>` : '';
    if (s.scanned === 0) {
      el('figures').innerHTML = `<vox-empty-state heading="${escapeHtml(t('No results yet'))}">${escapeHtml(t('No node here has been scanned for this benchmark.'))}</vox-empty-state>${missing}`;
      return;
    }
    const stats = [
      [s.failed, t('Failures')], [s.accepted, t('Of those, accepted')], [s.errors + s.unknown, t('Errors')], [s.notChecked, t('Not checked')], [s.notApplicable, t('Do not apply')],
    ].map(([value, label]) => `<vox-stat value="${formatNumber(value)}" label="${escapeHtml(label)}"></vox-stat>`).join('');
    el('figures').innerHTML = `
      <p class="compliance-headline"><strong>${escapeHtml(percentOrDash(s.percent))}</strong>
        <span>${escapeHtml(tn('of rules passed on {count} node', 'of rules passed on {count} nodes', s.scanned, { count: formatNumber(s.scanned) }))}</span>
        ${s.accepted > 0 ? `<span class="vox-color-text-2">${escapeHtml(t('{percent} without the accepted failures', { percent: percentOrDash(s.percentAccepted) }))}</span>` : ''}</p>
      <vox-grid min="10rem">${stats}</vox-grid>
      <p class="vox-ts-sm vox-color-text-2">${escapeHtml(t('Counted over every scanned node. The percentage is of the rules that passed or failed: errors and rules not checked are never passes.'))}</p>
      ${missing}`;
  }

  function renderNodes(page) {
    if (page.items.length === 0) {
      el('nodes').innerHTML = `<vox-empty-state heading="${escapeHtml(t('No nodes match'))}"><vox-icon slot="icon" name="search" size="lg"></vox-icon>${escapeHtml(t('Try a different filter or group.'))}</vox-empty-state>`;
      return;
    }
    const rows = page.items.map((n) => `
      <tr>
        <th scope="row"><a href="/node.html?name=${encodeURIComponent(n.certname)}#benchmarks">${escapeHtml(n.certname)}</a></th>
        <td>${escapeHtml(percentOrDash(n.percent))}</td>
        <td>${escapeHtml(percentOrDash(n.percentAccepted))}</td>
        <td>${n.result ? formatNumber(n.result.failed) : '—'}</td>
        <td>${n.result ? formatNumber(gaps(n.result)) : '—'}</td>
        <td>${lastScanHTML(n)}</td>
        <td>${escapeHtml(n.result?.contentVersion || '') || '—'}</td>
      </tr>`).join('');
    el('nodes').innerHTML = `
      <div class="vox-table-wrap benchmark-table">
        <table class="vox-table vox-table--striped">
          <thead><tr><th scope="col">${t('Node')}</th><th scope="col">${t('Rules passed')}</th><th scope="col">${t('Without accepted failures')}</th><th scope="col">${t('Failures')}</th>
            <th scope="col">${t('No answer')}</th><th scope="col">${t('Last scan')}</th><th scope="col">${t('Content version')}</th></tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>
      ${paginationHTML(page.page, page.pageSize, page.total)}`;
    bindPagination(el('nodes'), (target) => {
      currentPage = target;
      loadNodes();
    });
  }

  function loadNodes() {
    return latest('nodes', el('nodes'), () => fetchJSON(`${API}?${params({ show: el('show-filter').value || '', page: currentPage, pageSize: PAGE_SIZE })}`), (data) => {
      renderFigures(data.summary);
      renderNodes(data.nodes);
    });
  }

  function loadTrend() {
    return latest('trend', el('trend'), () => fetchJSON(`${API}/trend?${params({ days: el('trend-days').value || '90' })}`), (data) => {
      renderBenchmarkTrend(el('trend'), { ...data, group });
    });
  }

  function renderRules({ items, scanned }) {
    if (items.length === 0) {
      el('rules').innerHTML = `<p class="vox-color-text-2">${escapeHtml(scanned === 0 ? t('No scan has finished yet.') : t('Every rule that applies passed on every scanned node.'))}</p>`;
      return;
    }
    const rows = items.map((r, i) => `
      <tr>
        <th scope="row">${escapeHtml(r.title)}</th>
        <td>${severityBadge(r.severity)}</td>
        <td>${escapeHtml(t('{failed} of {count}', { failed: formatNumber(r.failed), count: formatNumber(scanned) }))}</td>
        <td>${r.accepted ? formatNumber(r.accepted) : '—'}</td>
        <td>${r.gaps ? formatNumber(r.gaps) : '—'}</td>
        <td><vox-button size="sm" variant="alt" data-rule="${i}" aria-expanded="false" aria-label="${escapeHtml(t('Show {rule}', { rule: r.title }))}">${t('Show')}</vox-button></td>
      </tr>
      <tr data-rule-detail="${i}" hidden><td colspan="6"></td></tr>`).join('');
    el('rules').innerHTML = `
      <div class="vox-table-wrap benchmark-table">
        <table class="vox-table">
          <thead><tr><th scope="col">${t('Rule')}</th><th scope="col">${t('Severity')}</th><th scope="col">${t('Nodes failing')}</th><th scope="col">${t('Accepted on')}</th>
            <th scope="col">${t('No answer on')}</th><th scope="col"><span class="vox-sr-only">${t('Show')}</span></th></tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>`;
    el('rules').querySelectorAll('[data-rule]').forEach((b) => b.addEventListener('click', () => toggleRule(b, items[b.dataset.rule])));
  }

  function toggleRule(button, rule) {
    const row = el('rules').querySelector(`[data-rule-detail="${button.dataset.rule}"]`);
    row.hidden = !row.hidden;
    button.setAttribute('aria-expanded', String(!row.hidden));
    button.textContent = row.hidden ? t('Show') : t('Hide');
    if (!row.hidden && !row.dataset.loaded) loadRule(row, rule, 1);
  }

  async function loadRule(row, rule, page) {
    const cell = row.firstElementChild;
    try {
      const data = await withLoading(cell, () => fetchJSON(`${API}/rules/${encodeURIComponent(rule.rule)}?${params({ page, pageSize: PAGE_SIZE })}`));
      row.dataset.loaded = 'true';
      const nodes = data.nodes.items.map((n, i) => `
        <tr>
          <th scope="row"><a href="/node.html?name=${encodeURIComponent(n.certname)}#benchmarks">${escapeHtml(n.certname)}</a></th>
          <td>${outcomeBadge(n.outcome)}</td>
          <td>${n.exception ? exceptionHTML(n.exception) : canManage && n.outcome === 'fail' ? `<vox-button size="sm" variant="alt" data-accept="${i}" aria-label="${escapeHtml(t('Accept this failure on {node}', { node: n.certname }))}">${t('Accept…')}</vox-button>` : ''}</td>
        </tr>`).join('');
      cell.innerHTML = `
        ${ruleTextHTML(data.rule)}
        ${canManage && rule.failed > 0 ? `<vox-button size="sm" variant="alt" data-accept-group class="vox-m-bottom-md">${t('Accept for a node group…')}</vox-button>` : ''}
        <table class="vox-table"><thead><tr><th scope="col">${t('Node')}</th><th scope="col">${t('Outcome')}</th><th scope="col">${t('Exception')}</th></tr></thead><tbody>${nodes}</tbody></table>
        ${paginationHTML(data.nodes.page, data.nodes.pageSize, data.nodes.total)}`;
      const accept = (certname) => openAcceptDialog({ profile, rule: data.rule, certname, onSaved: () => { loadNodes(); loadRules(rule.rule); loadExceptions(); } });
      cell.querySelectorAll('[data-accept]').forEach((b) => b.addEventListener('click', () => accept(data.nodes.items[b.dataset.accept].certname)));
      cell.querySelector('[data-accept-group]')?.addEventListener('click', () => accept(''));
      bindPagination(cell, (target) => loadRule(row, rule, target));
    } catch (err) {
      cell.innerHTML = errorHTML(err);
    }
  }

  // open is a rule to show again after its exceptions changed.
  function loadRules(open) {
    return latest('rules', el('rules'), () => fetchJSON(`${API}/rules?${params()}`), (data) => {
      renderRules(data);
      const i = data.items.findIndex((r) => r.rule === open);
      if (i >= 0) {
        const button = el('rules').querySelector(`[data-rule="${i}"]`);
        toggleRule(button, data.items[i]);
        focusControl(button);
      }
    });
  }

  function renderExceptions({ items }) {
    if (items.length === 0) {
      el('exceptions').innerHTML = `<p class="vox-color-text-2">${escapeHtml(t('No failure has been accepted.'))}</p>`;
      return;
    }
    const rows = items.map((e, i) => `
      <tr>
        <th scope="row">${escapeHtml(e.ruleTitle || e.rule)}</th>
        <td>${e.certname ? `<a href="/node.html?name=${encodeURIComponent(e.certname)}">${escapeHtml(e.certname)}</a>` : `<a href="/group.html?id=${e.groupId}">${escapeHtml(e.groupName)}</a> (${escapeHtml(t('node group'))})`}</td>
        <td>${escapeHtml(e.reason)}</td>
        <td>${escapeHtml(dayText(e.endDate))}${e.ended ? ` <vox-badge variant="neutral">${escapeHtml(t('Ended'))}</vox-badge>` : ''}</td>
        <td>${escapeHtml(e.createdBy)}</td>
        ${canManage ? `<td><vox-button size="sm" variant="alt" data-remove="${i}" aria-label="${escapeHtml(t('Remove the exception for {rule}', { rule: e.ruleTitle || e.rule }))}">${t('Remove')}</vox-button></td>` : ''}
      </tr>`).join('');
    el('exceptions').innerHTML = `
      <div class="vox-table-wrap benchmark-table">
        <table class="vox-table vox-table--striped">
          <thead><tr><th scope="col">${t('Rule')}</th><th scope="col">${t('Applies to')}</th><th scope="col">${t('Reason')}</th><th scope="col">${t('Last day')}</th><th scope="col">${t('Accepted by')}</th>
            ${canManage ? `<th scope="col"><span class="vox-sr-only">${t('Actions')}</span></th>` : ''}</tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>`;
    el('exceptions').querySelectorAll('[data-remove]').forEach((b) => b.addEventListener('click', () => removeException(items[b.dataset.remove])));
  }

  async function removeException(e) {
    const confirmed = await confirmDialog({
      heading: t('Remove this exception?'),
      body: `<p>${escapeHtml(t('The rule counts as an ordinary failure again at once: {rule}', { rule: e.ruleTitle || e.rule }))}</p>`,
      confirmLabel: t('Remove'),
      danger: true,
    });
    if (!confirmed) return;
    el('exceptions-error').innerHTML = '';
    try {
      await fetchJSON(`${BENCHMARKS}/exceptions/${e.id}`, { method: 'DELETE' });
      loadExceptions();
      loadRules();
      loadNodes();
    } catch (err) {
      el('exceptions-error').innerHTML = errorHTML(err);
    }
  }

  function loadExceptions() {
    return latest('exceptions', el('exceptions'), () => fetchJSON(`${BENCHMARKS}/exceptions?${params({ profile })}`), renderExceptions);
  }

  async function loadGroups() {
    if (!hasPermission('classifier:read')) return;
    try {
      const groups = (await fetchJSON('/api/v1/groups?all=true')).items;
      const select = el('group-filter');
      select.innerHTML = `<option value="">${t('All')}</option>${treeOrder(groups)
        .filter(({ group: g }) => !g.isRoot)
        .map(({ group: g, depth }) => `<option value="${g.id}">${escapeHtml(`${'\u00a0\u00a0'.repeat(depth - 1)}${g.name}`)}</option>`).join('')}`;
      el('group-row').style.display = '';
      if (group) {
        await customElements.whenDefined('vox-select');
        requestAnimationFrame(() => setSelectValue(select, group));
      }
    } catch {
      // The filter stays hidden.
    }
  }

  el('group-filter').addEventListener('change', () => {
    if (el('group-filter').value === group) return;
    group = el('group-filter').value;
    currentPage = 1;
    loadNodes();
    loadTrend();
    loadRules();
    loadExceptions();
  });
  el('show-filter').addEventListener('change', () => {
    currentPage = 1;
    loadNodes();
  });
  el('trend-days').addEventListener('change', loadTrend);
  el('scan').addEventListener('click', () => openScanDialog({ profile, group: group ? Number(group) : undefined, onStarted: loadNodes }));
  el('export').addEventListener('click', async (e) => {
    const button = e.currentTarget;
    el('page-error').innerHTML = '';
    button.disabled = true;
    try {
      await downloadFile(`${API}/export?${params()}`);
    } catch (err) {
      el('page-error').innerHTML = errorHTML(err);
    } finally {
      button.disabled = false;
    }
  });

  loadGroups();
  loadNodes();
  loadTrend();
  loadRules();
  loadExceptions();
}
