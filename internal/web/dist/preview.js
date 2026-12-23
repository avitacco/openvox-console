// One change preview: how many nodes the change breaks, changes and
// leaves alone, and each distinct difference with the nodes that have it.

import { fetchJSON, escapeHtml, requirePermission, withLoading, formatDateTime, qs, t, tn } from './app.js';
import { previewBadge, previewTitle, outcomes, sourceHTML, isolate } from './preview-common.js';
import { compared, isLive, paramLines } from './preview-lines.js';

const REFRESH_MS = 2000;
// How many differences are shown before the rest are asked for.
const SHOWN = 50;

if (requirePermission('code:preview')) {
  const id = qs('id');
  const path = `/api/v1/previews/${encodeURIComponent(id)}`;
  const el = (name) => document.getElementById(name);
  const alertHTML = (message, variant = 'danger') => `<vox-alert variant="${variant}">${escapeHtml(message)}</vox-alert>`;

  // What stays as the reader left it while the page follows the preview.
  const open = new Set();
  const differences = new Map();
  let showAll = false;
  let drawn = '';

  function linesHTML(lines) {
    const rows = lines.map(({ kind, text }) => {
      if (kind === '~') return '<span class="preview-line">  ⋯</span>';
      const tag = kind === '-' ? 'del' : 'ins';
      return `<${tag} class="preview-line">${kind} ${escapeHtml(text)}</${tag}>`;
    });
    return `<pre class="preview-diff" dir="ltr" tabindex="0">${rows.join('')}</pre>`;
  }

  function paramHTML(param) {
    let note = '';
    if (param.hidden) note = t('Differs. The value is a secret and is not shown.');
    else if (param.large) note = t('Differs. The value is too large to show.');
    const value = note ? `<span class="vox-color-text-2">${escapeHtml(note)}</span>` : linesHTML(paramLines(param));
    return `<dt><code>${escapeHtml(param.name)}</code></dt><dd>${value}</dd>`;
  }

  function resourceHTML(r) {
    const kinds = {
      added: ['success', t('Added')],
      removed: ['danger', t('Removed')],
      changed: ['warning', t('Changed')],
    };
    const [variant, label] = kinds[r.change] || ['neutral', r.change];
    const notes = [];
    if (r.contents === 'changed') notes.push(t('The contents of the file the Puppet server sends differ.'));
    if (r.contents === 'missing') notes.push(t('The Puppet server no longer has the file it sends, so applying this fails.'));
    if (r.containedIn) {
      notes.push(t('Moved from {old} to {new}, and otherwise the same.', { old: r.containedIn.old.join(', ') || '—', new: r.containedIn.new.join(', ') || '—' }));
    }
    if (r.exported) notes.push(t('Exported, for other nodes to collect.'));
    const params = (r.params || []).map(paramHTML).join('');
    return `
      <li class="preview-resource">
        <div class="preview-resource-heading"><vox-badge variant="${variant}">${escapeHtml(label)}</vox-badge> <code dir="ltr">${escapeHtml(`${r.type}[${r.title}]`)}</code></div>
        ${notes.map((n) => `<p class="vox-ts-sm vox-m-y-none">${escapeHtml(n)}</p>`).join('')}
        ${params ? `<dl class="preview-params">${params}</dl>` : ''}
      </li>`;
  }

  function differenceHTML(diff) {
    const omitted = diff.omitted
      ? `<p class="vox-ts-sm">${escapeHtml(tn('{count} more resource differs and is not listed.', '{count} more resources differ and are not listed.', diff.omitted))}</p>`
      : '';
    return `<ul class="preview-resources">${(diff.resources || []).map(resourceHTML).join('')}</ul>${omitted}`;
  }

  async function fillDifference(place, digest) {
    if (!differences.has(digest)) {
      try {
        differences.set(digest, await withLoading(place, () => fetchJSON(`${path}/differences/${encodeURIComponent(digest)}`)));
      } catch (err) {
        place.innerHTML = alertHTML(err.message);
        return;
      }
    }
    place.innerHTML = differenceHTML(differences.get(digest));
  }

  function nodesHTML(nodes) {
    return `<ul class="preview-nodes">${nodes.map((n) => `<li><a href="/node.html?name=${encodeURIComponent(n)}">${escapeHtml(n)}</a></li>`).join('')}</ul>`;
  }

  function groupHTML(group, kinds) {
    const { variant, label } = kinds.find(({ outcome }) => outcome === group.outcome) || { variant: 'neutral', label: group.outcome };
    const key = `${group.outcome} ${group.digest || group.error || ''}`;
    const disclosure = (what, summary, body) => `<vox-disclosure class="vox-m-top-sm" data-key="${escapeHtml(`${what} ${key}`)}" summary="${escapeHtml(summary)}" ${open.has(`${what} ${key}`) ? 'open' : ''}>${body}</vox-disclosure>`;
    const parts = [];
    if (group.error) parts.push(`<pre class="preview-error" dir="ltr" tabindex="0">${escapeHtml(group.error)}</pre>`);
    if (group.outcome === 'repaired') parts.push(`<p class="vox-ts-sm vox-m-y-none">${escapeHtml(t('This is the error in the base environment. The change compiles.'))}</p>`);
    if (group.outcome === 'changed' && group.digest) {
      parts.push(disclosure('diff', tn('{count} resource differs', '{count} resources differ', group.resources || 0),
        `<div data-digest="${escapeHtml(group.digest)}"></div>`));
    }
    parts.push(disclosure('nodes', t('Which nodes'), nodesHTML(group.nodes)));
    return `
      <section class="preview-group">
        <h2 class="preview-group-heading"><vox-badge variant="${variant}">${escapeHtml(label)}</vox-badge> ${escapeHtml(tn('{count} node', '{count} nodes', group.nodes.length))}</h2>
        ${parts.join('')}
      </section>`;
  }

  function notesHTML(p) {
    const notes = [];
    if (p.sampledFrom) {
      notes.push(alertHTML(tn('A sample standing for {count} node: one node for each combination of node groups. Others can still differ through their facts.',
        'A sample standing for {count} nodes: one node for each combination of node groups. Others can still differ through their facts.', p.sampledFrom), 'info'));
    }
    if (p.nodesHidden) notes.push(alertHTML(t('This preview also covered nodes outside your node groups. They are not counted here.'), 'info'));
    if (p.error) notes.push(alertHTML(p.status === 'failed' ? t('The preview was stopped: {reason}', { reason: p.error }) : p.error, 'warning'));
    return notes.join('');
  }

  // What was left out of the comparison, so that "unchanged" is not read
  // as more than it says.
  function limitsHTML(p) {
    const items = [];
    if (p.environmentOnly) {
      items.push(escapeHtml(tn("{count} parameter differs only in the environment's name, which is no change once the code is merged.",
        "{count} parameters differ only in the environment's name, which is no change once the code is merged.", p.environmentOnly)));
    }
    if (p.unstable?.length) {
      items.push(`${escapeHtml(t('These change every time a catalog is compiled, whatever the code, and are left out:'))}
        <ul>${p.unstable.map((u) => `<li><code dir="ltr">${escapeHtml(`${u.type}[${u.title}] ${u.param}`)}</code></li>`).join('')}</ul>`);
    }
    if (p.contentsNotCompared?.length) {
      items.push(`${escapeHtml(t('The contents of these were not compared, because they are whole directories or could not be read:'))}
        <ul>${p.contentsNotCompared.map((title) => `<li><code dir="ltr">${escapeHtml(title)}</code></li>`).join('')}</ul>`);
    }
    if (items.length === 0) return '';
    return `<section class="preview-group"><h2 class="preview-group-heading">${escapeHtml(t('Not counted as changes'))}</h2><ul class="preview-limits">${items.map((i) => `<li>${i}</li>`).join('')}</ul></section>`;
  }

  function render(p) {
    const title = previewTitle(p);
    el('heading').textContent = title;
    el('breadcrumb-current').textContent = title;
    const live = isLive(p.status);
    el('cancel').style.display = live ? '' : 'none';
    el('state').innerHTML = `
      <span>${previewBadge(p.status)}</span>
      <span>${sourceHTML(p)}</span>
      <span>${escapeHtml(t('Started by {user}, {when}', { user: isolate(p.createdBy), when: isolate(formatDateTime(p.createdAt)) }))}</span>`;
    el('progress').textContent = p.counts.pending > 0
      ? t('{done} of {total} nodes compared', { done: compared(p.counts), total: p.counts.total })
      : '';
    el('notes').innerHTML = notesHTML(p);
    const kinds = outcomes();
    const always = new Set(['broken', 'changed', 'unchanged']);
    el('counts').innerHTML = kinds
      .filter(({ key }) => always.has(key) || p.counts[key] > 0)
      .map(({ key, label }) => `<vox-stat value="${p.counts[key]}" label="${escapeHtml(label)}"></vox-stat>`)
      .join('');

    // Redrawn only when there is something new, so that reading a
    // difference is not interrupted every two seconds.
    const now = JSON.stringify([p.groups, p.unstable, p.contentsNotCompared, p.environmentOnly, showAll]);
    if (now === drawn) return;
    if (drawn === '' && p.groups.length > 0) {
      const first = p.groups.find((g) => g.outcome === 'changed');
      if (first) open.add(`diff changed ${first.digest}`);
    }
    if (p.groups.length > 0) drawn = now;
    const shown = showAll ? p.groups : p.groups.slice(0, SHOWN);
    const rest = p.groups.length - shown.length;
    el('groups').innerHTML = shown.map((g) => groupHTML(g, kinds)).join('')
      + (rest > 0 ? `<vox-button id="show-all">${escapeHtml(t('Show {count} more', { count: rest }))}</vox-button>` : '')
      + limitsHTML(p);
    el('show-all')?.addEventListener('click', () => {
      showAll = true;
      render(p);
    });
    el('groups').querySelectorAll('vox-disclosure[data-key]').forEach((d) => {
      const place = d.querySelector('[data-digest]');
      if (place && d.hasAttribute('open')) fillDifference(place, place.dataset.digest);
      d.addEventListener('vox-toggle', () => {
        if (d.open) open.add(d.dataset.key);
        else open.delete(d.dataset.key);
        if (d.open && place) fillDifference(place, place.dataset.digest);
      });
    });
  }

  async function follow() {
    try {
      const p = await fetchJSON(path);
      el('follow-error').innerHTML = '';
      render(p);
      if (isLive(p.status)) setTimeout(follow, REFRESH_MS);
    } catch (err) {
      el('follow-error').innerHTML = alertHTML(err.message);
      if (!err.status || err.status >= 500) setTimeout(follow, REFRESH_MS * 5);
    }
  }

  el('cancel').addEventListener('click', async () => {
    el('cancel').disabled = true;
    try {
      await fetchJSON(`${path}/cancel`, { method: 'POST' });
    } catch (err) {
      el('follow-error').innerHTML = alertHTML(err.message);
    }
    el('cancel').disabled = false;
  });

  follow();
}
