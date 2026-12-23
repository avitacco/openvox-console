// What the benchmark pages, the node page and the job page share: how
// outcomes, percentages and reasons are worded, and the dialogs that
// assign a benchmark, start a scan and accept a failure.

import {
  escapeHtml, fetchJSON, formatDate, formatDateTime, formatNumber, hasPermission, sendJSON,
  severityBadge, statusLabel, statusVariant, t, tn, treeOrder,
} from './app.js';
import { createTargetPicker, setSelectValue } from './target-picker.js';
import { percentText } from './trend-chart.js';

export const BENCHMARKS = '/api/v1/compliance/benchmarks';

const OUTCOME_VARIANTS = { pass: 'success', fixed: 'success', fail: 'danger', error: 'warning', unknown: 'warning', notchecked: 'warning' };

export function outcomeText(outcome) {
  return {
    pass: t('Passed'),
    fixed: t('Passed'),
    fail: t('Failed'),
    error: t('Error'),
    unknown: t('Unknown'),
    notchecked: t('Not checked'),
    notapplicable: t('Does not apply'),
    informational: t('Information only'),
  }[outcome] || outcome;
}

export function outcomeBadge(outcome) {
  return `<vox-badge variant="${OUTCOME_VARIANTS[outcome] || 'neutral'}">${escapeHtml(outcomeText(outcome))}</vox-badge>`;
}

/** A profile's title, or its name when nodes know it by several titles. */
export function profileTitle(p, name = p.profile) {
  return p.title || name;
}

/** Below a profile's title: its name, or every title it has. */
export function profileNoteHTML(p, name = p.profile) {
  const lines = p.titles || (p.title ? [name] : []);
  return lines.map((x) => `<div class="vox-ts-sm vox-color-text-2">${escapeHtml(x)}</div>`).join('');
}

/** Why a node has no result, or no newer one. */
export function reasonText(reason) {
  return {
    unsupported_os: t('Its operating system is not supported'),
    no_scanner: t('OpenSCAP is not installed on it'),
    no_content: t('No benchmark content for its operating system is installed on it'),
    old_agent: t('Its node agent is too old to scan'),
    no_profile: t('Its benchmark content does not have this profile'),
    not_asked: t('It has not been connected yet'),
    waiting: t('Waiting for its first scan'),
    scanning: t('Being scanned'),
    failed: t('The last scan failed'),
  }[reason] || reason;
}

export function percentOrDash(value) {
  return value === null || value === undefined ? '—' : percentText(value);
}

/** Rules that should have given an answer and did not. */
export function gaps(counts) {
  return counts.errors + counts.unknown + counts.notChecked;
}

/** Counts of nodes without a result, one line for each reason. */
export function notScannedHTML(reasons) {
  const lines = Object.entries(reasons).sort((a, b) => b[1] - a[1])
    .map(([reason, count]) => `<li>${escapeHtml(tn('{count} node: {reason}', '{count} nodes: {reason}', count, { count: formatNumber(count), reason: reasonText(reason) }))}</li>`);
  return lines.length ? `<ul class="benchmark-reasons">${lines.join('')}</ul>` : '';
}

// The end date is a UTC day, and is shown as that day everywhere.
export function dayText(day) {
  return formatDate(`${day}T00:00:00Z`, { timeZone: 'UTC' });
}

/** Why a failure is accepted, and until when. */
export function exceptionHTML(e) {
  if (!e) return '';
  return `<vox-badge variant="accent">${escapeHtml(t('Accepted'))}</vox-badge>
    <span class="vox-ts-sm">${escapeHtml(t('until {date}, by {actor}: {reason}', { date: dayText(e.endDate), actor: e.createdBy, reason: e.reason }))}</span>`;
}

/** What a rule says and why it matters, in the benchmark's own words. */
export function ruleTextHTML(rule) {
  const part = (heading, text) => (text ? `<h4 class="vox-ts-sm vox-m-bottom-none">${escapeHtml(heading)}</h4><p class="benchmark-text">${escapeHtml(text)}</p>` : '');
  const html = part(t('What it checks'), rule.description) + part(t('Why it matters'), rule.rationale);
  return `${html || `<p class="vox-color-text-2">${escapeHtml(t('What this rule says is not known yet. It is asked for again with the next scan.'))}</p>`}
    <p class="vox-ts-sm vox-color-text-2">${escapeHtml(t('Rule:'))} <code>${escapeHtml(rule.id)}</code></p>`;
}

/** The nodes of a scan job. How they did is on the benchmark pages. */
export function benchmarkTargetsHTML(job) {
  const profile = encodeURIComponent(job.benchmarkOptions?.profile || '');
  const rows = (job.targets || []).map((x) => `
    <tr>
      <th scope="row"><a href="/node.html?name=${encodeURIComponent(x.certname)}">${escapeHtml(x.certname)}</a></th>
      <td><vox-badge variant="${statusVariant(x.status)}">${escapeHtml(statusLabel(x.status))}</vox-badge></td>
      <td>${x.result ? formatNumber(x.result.rules) : '—'}</td>
      <td>${escapeHtml(x.result?.contentVersion || '') || '—'}</td>
      <td>${escapeHtml(x.errorDetail || '')}</td>
    </tr>`).join('');
  return `
    ${hasPermission('compliance:read') ? `<p><a href="/benchmark.html?profile=${profile}">${escapeHtml(t('Results for this benchmark'))}</a></p>` : ''}
    <div class="vox-table-wrap benchmark-table">
      <table class="vox-table vox-table--striped">
        <thead><tr><th scope="col">${t('Node')}</th><th scope="col">${t('Status')}</th><th scope="col">${t('Rules')}</th><th scope="col">${t('Content version')}</th><th scope="col">${t('Details')}</th></tr></thead>
        <tbody>${rows}</tbody>
      </table>
    </div>`;
}

// A dialog with a body, an error place and two buttons. onSubmit returns
// true to close it; what it throws is shown beside the field it names.
function openDialog({ heading, body, submit }) {
  const dialog = document.createElement('vox-dialog');
  dialog.heading = heading;
  dialog.setAttribute('light-dismiss', '');
  dialog.innerHTML = `
    <div class="run-task-scroll benchmark-dialog">${body}<div data-error-for="form" class="vox-m-top-md"></div></div>
    <div slot="footer" class="dialog-footer-split">
      <vox-button variant="alt" data-action="cancel" class="dialog-footer-start">${escapeHtml(t('Cancel'))}</vox-button>
      <vox-button variant="brand" data-action="submit">${escapeHtml(submit)}</vox-button>
    </div>`;
  dialog.addEventListener('vox-close', (e) => { if (e.target === dialog) dialog.remove(); });
  dialog.querySelector('[data-action="cancel"]').addEventListener('click', () => dialog.close());
  document.body.appendChild(dialog);
  dialog.show();
  const button = dialog.querySelector('[data-action="submit"]');
  return {
    dialog,
    field: (name) => dialog.querySelector(`[data-field="${name}"]`),
    onSubmit(work) {
      button.addEventListener('click', async () => {
        dialog.querySelectorAll('[data-error-for]').forEach((x) => { x.innerHTML = ''; });
        button.disabled = true;
        try {
          if (await work()) dialog.close();
        } catch (err) {
          const place = dialog.querySelector(`[data-error-for~="${CSS.escape(err.field || 'form')}"]`) || dialog.querySelector('[data-error-for="form"]');
          place.innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
          place.scrollIntoView({ block: 'nearest' });
        } finally {
          button.disabled = false;
        }
      });
    },
  };
}

// A select shows a value only once it has taken in its options.
async function choose(select, value) {
  await customElements.whenDefined('vox-select');
  await new Promise((resolve) => { requestAnimationFrame(resolve); });
  setSelectValue(select, String(value));
}

async function fillGroups(select, selected, note) {
  try {
    const groups = (await fetchJSON('/api/v1/groups?all=true')).items;
    select.innerHTML = `<option value="">${escapeHtml(t('Choose a node group'))}</option>${treeOrder(groups)
      .map(({ group, depth }) => `<option value="${group.id}">${escapeHtml(`${'\u00a0\u00a0'.repeat(depth)}${group.name}`)}</option>`).join('')}`;
    if (selected) await choose(select, selected);
  } catch {
    note.innerHTML = `<vox-alert variant="info">${escapeHtml(t('Node groups cannot be listed: your role needs to be able to read them.'))}</vox-alert>`;
  }
}

// The profiles nodes can be scanned for, with how many of them have each.
// keep is a profile to offer whether or not any has it.
function profileOptions({ items, nodes }, keep) {
  const listed = keep && !items.some((p) => p.name === keep) ? [...items, { name: keep, title: '', nodes: 0 }] : items;
  return `<option value="">${escapeHtml(t('Choose a benchmark profile'))}</option>${listed.map((p) => {
    const have = tn('{have} of {count} node has it', '{have} of {count} nodes have it', nodes, { have: formatNumber(p.nodes), count: formatNumber(nodes) });
    return `<option value="${escapeHtml(p.name)}">${escapeHtml(`${(p.titles || [p.title]).filter(Boolean).join(' / ') || p.name} (${p.name}): ${have}`)}</option>`;
  }).join('')}`;
}

/** The dialog that has a node group scanned, or changes how it is. */
export function openAssignDialog({ assignment, onSaved }) {
  const { dialog, field, onSubmit } = openDialog({
    heading: assignment ? t('Change the benchmark') : t('Assign a benchmark'),
    submit: t('Save'),
    body: `
      <vox-select data-field="group" label="${escapeHtml(t('Node group'))}"></vox-select>
      <div data-error-for="groupId"></div>
      <vox-select data-field="profile" label="${escapeHtml(t('Benchmark profile'))}"></vox-select>
      <div data-error-for="profile"></div>
      <div data-coverage aria-live="polite"></div>
      <vox-input data-field="interval" class="field-narrow" type="number" min="1" max="30" step="1" label="${escapeHtml(t('Scan every (days)'))}" value="${assignment?.intervalDays || 7}"></vox-input>
      <div data-error-for="intervalDays"></div>`,
  });
  const group = field('group');
  const profile = field('profile');
  const coverage = dialog.querySelector('[data-coverage]');
  let available = { items: [], nodes: 0, reasons: {} };
  let asked = 0;

  function showCoverage() {
    const chosen = available.items.find((p) => p.name === profile.value);
    const have = chosen?.nodes || 0;
    if (!group.value || !profile.value) {
      coverage.innerHTML = '';
      return;
    }
    const lacking = available.nodes - have;
    coverage.innerHTML = lacking === 0
      ? `<vox-alert variant="success">${escapeHtml(tn('The {count} node in this group has this profile.', 'All {count} nodes in this group have this profile.', have, { count: formatNumber(have) }))}</vox-alert>`
      : `<vox-alert variant="warning">${escapeHtml(tn(
        '{have} of {count} node in this group has this profile. The rest are shown as not scanned until they have it.',
        '{have} of {count} nodes in this group have this profile. The rest are shown as not scanned until they have it.',
        available.nodes, { have: formatNumber(have), count: formatNumber(available.nodes) }))}${notScannedHTML(available.reasons)}</vox-alert>`;
  }

  async function loadProfiles(selected) {
    const mine = ++asked;
    const query = group.value ? `?group=${encodeURIComponent(group.value)}` : '';
    try {
      const answer = await fetchJSON(`${BENCHMARKS}/profiles${query}`);
      if (mine !== asked) return;
      available = answer;
      profile.innerHTML = profileOptions(available, selected);
      if (selected) await choose(profile, selected);
      showCoverage();
    } catch (err) {
      if (mine === asked) coverage.innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
    }
  }

  group.addEventListener('change', () => loadProfiles(profile.value));
  profile.addEventListener('change', showCoverage);
  fillGroups(group, assignment?.groupId, dialog.querySelector('[data-error-for="groupId"]')).then(() => loadProfiles(assignment?.profile));

  onSubmit(async () => {
    const body = { groupId: Number(group.value), profile: profile.value, intervalDays: Number(field('interval').value) };
    await sendJSON(assignment ? `${BENCHMARKS}/assignments/${assignment.id}` : `${BENCHMARKS}/assignments`, assignment ? 'PUT' : 'POST', body);
    onSaved();
    return true;
  });
}

/**
 * The dialog that starts a scan. With targets it names them; without, it
 * offers the target chooser. It goes to the job when there is one to see.
 */
export function openScanDialog({ targets, group, profile: initial, onStarted = () => {} } = {}) {
  const { dialog, field, onSubmit } = openDialog({
    heading: t('Scan for a benchmark'),
    submit: t('Scan'),
    body: `
      ${targets ? `<p>${escapeHtml(t('Scan {nodes}. Nothing on it is changed.', { nodes: targets.join(', ') }))}</p>` : '<div data-targets></div>'}
      <vox-select data-field="profile" label="${escapeHtml(t('Benchmark profile'))}"></vox-select>
      <div data-error-for="profile"></div>
      ${targets ? '' : `<vox-input data-field="batch" class="field-narrow" type="number" min="1" max="1000" step="1" label="${escapeHtml(t('Nodes at a time'))}" value="10"></vox-input>
      <div data-error-for="batchSize"></div>`}
      <p class="vox-ts-sm vox-color-text-2">${escapeHtml(t('A scan reads much of the node and can take from seconds to many minutes. It runs at low priority.'))}</p>`,
  });
  const picker = targets ? null : createTargetPicker(dialog.querySelector('[data-targets]'), { initial: group ? { group } : {} });
  const select = field('profile');
  const load = targets
    ? fetchJSON(`${BENCHMARKS}/nodes/${encodeURIComponent(targets[0])}`).then((n) => ({ nodes: 1, items: n.profiles.map((p) => ({ ...p, nodes: 1 })) }))
    : fetchJSON(`${BENCHMARKS}/profiles`);
  load.then((available) => {
    select.innerHTML = profileOptions(available, initial);
    if (initial) choose(select, initial);
  }).catch((err) => {
    dialog.querySelector('[data-error-for="profile"]').innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
  });

  onSubmit(async () => {
    if (picker && !(await picker.confirm())) return false;
    const options = { profile: select.value };
    if (!targets) options.batchSize = Number(field('batch').value);
    const job = await sendJSON('/api/v1/orchestrator/benchmark-scans', 'POST', { ...(picker ? picker.getTarget() : { targets }), options });
    if (hasPermission('orchestrator:read')) window.location.href = `/job.html?id=${job.id}`;
    else onStarted(job);
    return true;
  });
}

/** The dialog that accepts a failing rule. certname preselects one node. */
export function openAcceptDialog({ profile, rule, certname, onSaved }) {
  // The console judges the end date by its own clock, in UTC.
  const day = (years) => {
    const d = new Date();
    d.setUTCFullYear(d.getUTCFullYear() + years);
    return d.toISOString().slice(0, 10);
  };
  const { dialog, field, onSubmit } = openDialog({
    heading: t('Accept a failure'),
    submit: t('Accept'),
    body: `
      <p>${severityBadge(rule.severity)} <strong>${escapeHtml(rule.title)}</strong></p>
      <vox-select data-field="for" label="${escapeHtml(t('Accept it for'))}">
        <option value="node">${escapeHtml(t('One node'))}</option>
        <option value="group">${escapeHtml(t('The nodes of a group'))}</option>
      </vox-select>
      <div data-pane="node"><vox-input data-field="node" label="${escapeHtml(t('Node'))}" value="${escapeHtml(certname || '')}"></vox-input></div>
      <div data-pane="group"><vox-select data-field="group" label="${escapeHtml(t('Node group'))}"></vox-select></div>
      <div data-error-for="groupId certname"></div>
      <vox-textarea data-field="reason" label="${escapeHtml(t('Reason'))}" rows="3"></vox-textarea>
      <div data-error-for="reason"></div>
      <div class="native-field">
        <label for="benchmark-end-date">${escapeHtml(t('Last day it applies'))}</label>
        <input id="benchmark-end-date" data-field="end" class="native-control" type="date" min="${day(0)}" max="${day(1)}">
        <p class="native-note">${escapeHtml(t('At most a year from now. It ends with that day in UTC.'))}</p>
      </div>
      <div data-error-for="endDate"></div>`,
  });
  const kind = field('for');
  const panes = () => dialog.querySelectorAll('[data-pane]').forEach((p) => { p.style.display = p.dataset.pane === (kind.value || 'node') ? '' : 'none'; });
  kind.addEventListener('change', panes);
  choose(kind, certname ? 'node' : 'group').then(panes);
  fillGroups(field('group'), null, dialog.querySelector('[data-error-for~="groupId"]'));

  onSubmit(async () => {
    const forGroup = kind.value === 'group';
    await sendJSON(`${BENCHMARKS}/exceptions`, 'POST', {
      profile, rule: rule.id, reason: field('reason').value, endDate: field('end').value,
      ...(forGroup ? { groupId: Number(field('group').value) } : { certname: field('node').value.trim() }),
    });
    onSaved();
    return true;
  });
}

/** When a node was last scanned, or why it was not. */
export function lastScanHTML(n) {
  const parts = [];
  if (n.result) parts.push(escapeHtml(formatDateTime(n.result.scannedAt)));
  if (n.reason) {
    const text = reasonText(n.reason);
    parts.push(`<vox-badge variant="${n.reason === 'scanning' || n.reason === 'waiting' ? 'neutral' : 'warning'}">${escapeHtml(n.result ? t('No newer scan') : t('Not scanned'))}</vox-badge>
      <span class="vox-ts-sm">${escapeHtml(text)}${n.error && n.reason === 'failed' ? `: ${escapeHtml(n.error)}` : ''}</span>`);
  }
  return parts.join('<br>') || '—';
}
