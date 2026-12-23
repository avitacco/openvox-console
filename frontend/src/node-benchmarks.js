// The node page's Benchmarks tab: the node's latest result for each
// profile, why it has none, and each rule's outcome.

import { escapeHtml, fetchJSON, formatNumber, hasPermission, severityBadge, t, tn, withLoading } from './app.js';
import {
  BENCHMARKS, exceptionHTML, gaps, lastScanHTML, openAcceptDialog, openScanDialog, outcomeBadge, percentOrDash, profileTitle, reasonText, ruleTextHTML,
} from './benchmark-common.js';

export function showNodeBenchmarks(certname) {
  if (!hasPermission('compliance:read')) return;
  const place = document.getElementById('benchmarks');
  const scan = document.getElementById('benchmarks-scan');
  document.getElementById('benchmarks-tab').style.display = '';
  const path = `${BENCHMARKS}/nodes/${encodeURIComponent(certname)}`;
  const canManage = hasPermission('compliance:manage');

  function resultHTML(n, i) {
    const counts = n.result ? [
      tn('{count} failure', '{count} failures', n.result.failed, { count: formatNumber(n.result.failed) }),
      ...(n.accepted ? [t('{count} accepted', { count: formatNumber(n.accepted) })] : []),
      t('{count} without an answer', { count: formatNumber(gaps(n.result)) }),
      t('content {version}', { version: n.result.contentVersion || '—' }),
    ].join(' · ') : '';
    return `
      <section class="vox-m-bottom-lg">
        <h3 class="vox-ts-md vox-m-bottom-sm"><a href="/benchmark.html?profile=${encodeURIComponent(n.profile)}">${escapeHtml(profileTitle(n))}</a></h3>
        ${n.result ? `<p class="compliance-headline"><strong class="benchmark-node-percent">${escapeHtml(percentOrDash(n.percent))}</strong> <span>${escapeHtml(counts)}</span>
          ${n.accepted ? `<span class="vox-color-text-2">${escapeHtml(t('{percent} without the accepted failures', { percent: percentOrDash(n.percentAccepted) }))}</span>` : ''}</p>` : ''}
        <p>${lastScanHTML(n)}</p>
        ${n.result ? `<vox-button size="sm" variant="alt" data-rules="${i}" aria-expanded="false">${t('Show the rules')}</vox-button><div data-rules-for="${i}" class="vox-m-top-md" hidden></div>` : ''}
      </section>`;
  }

  async function load(open) {
    try {
      const data = await withLoading(place, () => fetchJSON(path));
      if (hasPermission('orchestrator:run') && data.profiles.length > 0) scan.style.display = '';
      const missing = data.reason ? `<vox-alert variant="info" class="vox-m-bottom-md">${escapeHtml(t('This node cannot be scanned: {reason}', { reason: reasonText(data.reason) }))}</vox-alert>` : '';
      place.innerHTML = missing + (data.items.length > 0
        ? data.items.map(resultHTML).join('')
        : `<p class="vox-color-text-2">${escapeHtml(t('This node is not scanned for any benchmark.'))}</p>`);
      place.querySelectorAll('[data-rules]').forEach((b) => b.addEventListener('click', () => toggle(b, data.items[b.dataset.rules])));
      const i = data.items.findIndex((n) => n.profile === open);
      if (i >= 0) toggle(place.querySelector(`[data-rules="${i}"]`), data.items[i]);
    } catch (err) {
      place.innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
    }
  }

  async function toggle(button, n) {
    const list = place.querySelector(`[data-rules-for="${button.dataset.rules}"]`);
    list.hidden = !list.hidden;
    button.setAttribute('aria-expanded', String(!list.hidden));
    button.textContent = list.hidden ? t('Show the rules') : t('Hide the rules');
    if (list.hidden || list.dataset.loaded) return;
    try {
      const { items } = await withLoading(list, () => fetchJSON(`${path}/${encodeURIComponent(n.profile)}`));
      list.dataset.loaded = 'true';
      renderRules(list, n, items);
    } catch (err) {
      list.innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
    }
  }

  // What passed or does not apply is long and rarely wanted, so it is
  // folded away.
  function renderRules(list, n, items) {
    const open = items.filter((r) => ['fail', 'error', 'unknown', 'notchecked'].includes(r.outcome));
    const rest = items.filter((r) => !open.includes(r));
    const table = (rules, actions) => `
      <div class="vox-table-wrap benchmark-table">
        <table class="vox-table">
          <thead><tr><th scope="col">${t('Rule')}</th><th scope="col">${t('Severity')}</th><th scope="col">${t('Outcome')}</th>${actions ? `<th scope="col">${t('Exception')}</th>` : ''}<th scope="col"><span class="vox-sr-only">${t('Show')}</span></th></tr></thead>
          <tbody>${rules.map((r) => `
            <tr>
              <th scope="row">${escapeHtml(r.title)}</th>
              <td>${severityBadge(r.severity)}</td>
              <td>${outcomeBadge(r.outcome)}</td>
              ${actions ? `<td>${r.exception ? exceptionHTML(r.exception) : canManage && r.outcome === 'fail' ? `<vox-button size="sm" variant="alt" data-accept="${escapeHtml(r.rule)}" aria-label="${escapeHtml(t('Accept the failure of {rule}', { rule: r.title }))}">${t('Accept…')}</vox-button>` : ''}</td>` : ''}
              <td><vox-button size="sm" variant="alt" data-text="${escapeHtml(r.rule)}" aria-expanded="false" aria-label="${escapeHtml(t('Show {rule}', { rule: r.title }))}">${t('Show')}</vox-button></td>
            </tr>
            <tr hidden><td colspan="${actions ? 5 : 4}"></td></tr>`).join('')}</tbody>
        </table>
      </div>`;
    list.innerHTML = `
      ${open.length > 0 ? table(open, true) : `<p>${escapeHtml(t('Every rule that applies passed.'))}</p>`}
      ${rest.length > 0 ? `<vox-disclosure class="vox-m-top-md" summary="${escapeHtml(tn('{count} other rule', '{count} other rules', rest.length, { count: formatNumber(rest.length) }))}">${table(rest, false)}</vox-disclosure>` : ''}`;
    list.querySelectorAll('[data-text]').forEach((b) => b.addEventListener('click', async () => {
      const row = b.closest('tr').nextElementSibling;
      row.hidden = !row.hidden;
      b.setAttribute('aria-expanded', String(!row.hidden));
      b.textContent = row.hidden ? t('Show') : t('Hide');
      if (row.hidden || row.dataset.loaded) return;
      const cell = row.firstElementChild;
      try {
        const { rule } = await withLoading(cell, () => fetchJSON(`${BENCHMARKS}/results/${encodeURIComponent(n.profile)}/rules/${encodeURIComponent(b.dataset.text)}?pageSize=1`));
        row.dataset.loaded = 'true';
        cell.innerHTML = ruleTextHTML(rule);
      } catch (err) {
        cell.innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
      }
    }));
    list.querySelectorAll('[data-accept]').forEach((b) => b.addEventListener('click', () => {
      const r = items.find((x) => x.rule === b.dataset.accept);
      openAcceptDialog({ profile: n.profile, rule: { id: r.rule, title: r.title, severity: r.severity }, certname, onSaved: () => load(n.profile) });
    }));
  }

  scan.addEventListener('click', () => openScanDialog({ targets: [certname], onStarted: () => load() }));
  load();
}
