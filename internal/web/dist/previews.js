// Change previews: what a branch would change on nodes, before it reaches
// them. This page starts one and lists those kept.

import { fetchJSON, sendJSON, escapeHtml, requirePermission, hasPermission, withLoading, formatDateTime, qs, t, tn } from './app.js';
import { createTargetPicker } from './target-picker.js';
import { previewBadge, previewTitle, outcomes, sourceHTML } from './preview-common.js';
import { isLive, sampleChoice } from './preview-lines.js';

const REFRESH_MS = 4000;
const PAGE = 25;

// Sent as it is written to the server's auth.conf.
const RULE = `{
  match-request: {
    path: "^/puppet/v4/catalog/?$"
    type: regex
    method: post
  }
  allow: "console"
  sort-order: 400
  name: "openvox console catalog previews"
}`;

if (requirePermission('code:preview')) {
  const el = (id) => document.getElementById(id);
  const alertHTML = (message, variant = 'danger') => `<vox-alert variant="${variant}">${escapeHtml(message)}</vox-alert>`;
  const sentence = (message) => message.charAt(0).toUpperCase() + message.slice(1);
  const canRead = hasPermission('nodes:read');

  function showUnavailable({ reason, message }) {
    if (reason !== 'not_allowed') {
      el('unavailable').innerHTML = alertHTML(t('Previews cannot be run now: {reason}', { reason: message }), 'warning');
      return;
    }
    el('unavailable').innerHTML = `
      <vox-alert variant="info">
        <strong>${escapeHtml(t('The Puppet server does not let the console compile catalogs yet'))}</strong>
        <p>${escapeHtml(t('It refuses everyone unless its auth.conf has a rule. With the container image, set CATALOG_PREVIEW_CERTNAME to the name of the certificate the console presents, usually console, and recreate the Puppet server container. With packages, add this rule to the rules in auth.conf and restart the Puppet server:'))}</p>
        <vox-code-block language="text" no-header>${escapeHtml(RULE)}</vox-code-block>
        <p>${escapeHtml(t("Whoever holds that certificate's private key can then compile the catalog of any node, with the secrets in it. That is why it is not allowed from the start."))}</p>
      </vox-alert>`;
  }

  // The form.

  let picker;
  let choice = {};

  function showSample() {
    const { offered, needed } = sampleChoice(choice);
    el('sample-field').style.display = offered || needed ? '' : 'none';
    if (needed) el('sample').checked = true;
    el('sample').disabled = needed;
    el('sample-text').textContent = tn('Compare a sample of {count} node: one for each combination of node groups',
      'Compare a sample of {count} nodes: one for each combination of node groups', choice.sampleCount || 0);
    el('sample-note').textContent = needed
      ? t('A preview covers {max} nodes at most, so only a sample of these can be compared.', { max: choice.maxNodes })
      : t('Nodes in the same groups can still differ through their facts, which a sample may miss.');
  }

  function fillEnvironments(names) {
    const options = `<option value="">${escapeHtml(t('Choose an environment'))}</option>${names.map((n) => `<option value="${escapeHtml(n)}">${escapeHtml(n)}</option>`).join('')}`;
    el('candidate').innerHTML = options;
    el('base').innerHTML = options;
    const pick = (value) => (names.includes(value) ? value : '');
    el('candidate').value = pick(qs('candidate'));
    el('base').value = pick(qs('base')) || pick('production');
  }

  async function start() {
    el('start-error').innerHTML = '';
    if (!el('candidate').value || !el('base').value) {
      el('start-error').innerHTML = alertHTML(t('Choose the two environments first.'));
      return;
    }
    if (!(await picker.confirm())) return;
    el('start').disabled = true;
    try {
      const { offered, needed } = sampleChoice(choice);
      const preview = await sendJSON('/api/v1/previews', 'POST', {
        ...picker.getTarget(), base: el('base').value, candidate: el('candidate').value, sample: (offered || needed) && el('sample').checked,
      });
      if (canRead) {
        window.location.href = `/preview.html?id=${preview.id}`;
        return;
      }
      el('start-error').innerHTML = alertHTML(t('The preview has started. Your role cannot read its results: that needs the nodes:read permission.'), 'info');
    } catch (err) {
      el('start-error').innerHTML = alertHTML(sentence(err.message));
    }
    el('start').disabled = false;
  }

  async function loadForm() {
    try {
      const availability = await withLoading(el('unavailable'), () => fetchJSON('/api/v1/previews/availability'));
      el('unavailable').innerHTML = '';
      if (!availability.available) {
        showUnavailable(availability);
        return;
      }
      picker = createTargetPicker(el('target'), {
        resolveURL: '/api/v1/previews/targets',
        purpose: 'preview',
        onPreview: (answer) => {
          choice = answer;
          showSample();
        },
      });
      showSample();
      fillEnvironments(availability.environments);
      el('start').addEventListener('click', start);
      el('preview-form').style.display = '';
    } catch (err) {
      el('unavailable').innerHTML = alertHTML(err.message);
    }
  }

  // The list.

  let items = [];
  let more = false;

  function countsHTML(counts) {
    const shown = outcomes().filter(({ key }) => counts[key] > 0);
    return shown.map(({ key, variant, label }) => `<vox-badge variant="${variant}">${escapeHtml(`${label}: ${counts[key]}`)}</vox-badge>`).join(' ') || '—';
  }

  function render() {
    if (items.length === 0) {
      el('results').innerHTML = `<vox-empty-state heading="${escapeHtml(t('No previews yet'))}"></vox-empty-state>`;
      return;
    }
    const rows = items.map((p) => `
      <tr>
        <th scope="row"><a href="/preview.html?id=${p.id}">${escapeHtml(previewTitle(p))}</a></th>
        <td class="preview-source">${sourceHTML(p)}</td>
        <td>${previewBadge(p.status)}</td>
        <td><div class="preview-counts">${countsHTML(p.counts)}</div></td>
        <td>${escapeHtml(p.createdBy)}</td>
        <td>${escapeHtml(formatDateTime(p.createdAt))}</td>
      </tr>`).join('');
    el('results').innerHTML = `
      <div class="vox-table-wrap">
        <table class="vox-table vox-table--striped">
          <thead><tr>
            <th scope="col">${t('Environment')}</th><th scope="col">${t('Nodes')}</th><th scope="col">${t('State')}</th>
            <th scope="col">${t('Result')}</th><th scope="col">${t('Started by')}</th><th scope="col">${t('Started')}</th>
          </tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>
      ${more ? `<vox-button id="older" class="vox-m-top-md">${escapeHtml(t('Show older'))}</vox-button>` : ''}`;
    el('older')?.addEventListener('click', older);
  }

  async function older() {
    try {
      const page = await fetchJSON(`/api/v1/previews?limit=${PAGE}&before=${items.at(-1).id}`);
      items = [...items, ...page.items];
      more = page.more;
      render();
    } catch (err) {
      el('results').insertAdjacentHTML('beforeend', alertHTML(err.message));
    }
  }

  // Only the newest page is read again; older previews have ended.
  async function refresh() {
    try {
      const page = await fetchJSON(`/api/v1/previews?limit=${PAGE}`);
      const oldest = page.items.at(-1)?.id ?? 0;
      if (items.length <= PAGE) more = page.more;
      items = [...page.items, ...items.filter((p) => p.id < oldest)];
      render();
    } catch {
      // Shown as it was until the next try.
    }
    follow();
  }

  function follow() {
    if (items.some((p) => isLive(p.status))) setTimeout(refresh, REFRESH_MS);
  }

  async function loadList() {
    if (!canRead) {
      el('results').innerHTML = alertHTML(t('Reading results needs the nodes:read permission as well.'), 'info');
      return;
    }
    try {
      ({ items, more } = await withLoading(el('results'), () => fetchJSON(`/api/v1/previews?limit=${PAGE}`)));
      render();
      follow();
    } catch (err) {
      el('results').innerHTML = alertHTML(err.message);
    }
  }

  loadForm();
  loadList();
}
