// The Puppet agent package on nodes (add-openvox-agent-migration): how a
// node's package reads against the target version, the dialogs that start
// an upgrade run and an enroll job, and how both kinds of job are drawn on
// the job page. Shared by the Agent versions page, the node page, the
// agentless targets page and the job page.

import { fetchJSON, sendJSON, escapeHtml, statusVariant, statusLabel, t, tn, N_ } from './app.js';
import { createWindowNotice } from './windows-common.js';

// How many names a dialog lists before it summarises the rest.
const PREVIEW = 5;

export const STATES = {
  'puppet-agent': { variant: 'warning', label: N_('Runs puppet-agent') },
  other: { variant: 'neutral', label: N_('Other openvox-agent') },
  current: { variant: 'tip', label: N_('At the target') },
  unknown: { variant: 'neutral', label: N_('Unknown') },
};

// agentpackage.ReasonNeverReported, as the server words it.
const NEVER_REPORTED = 'no agent client has reported for this node';

/** The target as words: its version, or the newest in its collection. */
export function targetLabel(target) {
  if (!target) return '';
  return target.version || t('latest in collection {collection}', { collection: target.collection });
}

/** A node's state against the target, as a badge with its notes. */
export function stateHTML(node) {
  const state = STATES[node.state] || STATES.unknown;
  const notes = [];
  if (node.newer) notes.push(`<vox-badge variant="neutral">${escapeHtml(t('Newer than the target'))}</vox-badge>`);
  if (node.collectionChange) notes.push(`<vox-badge variant="warning">${escapeHtml(t('Changes collection'))}</vox-badge>`);
  // The server's one fixed reason is translated; a node's own words are not.
  const text = node.reason === NEVER_REPORTED ? t('No node agent has reported a package for this node yet.') : node.reason;
  const reason = node.state === 'unknown' && text ? `<div class="vox-ts-sm vox-color-text-2">${escapeHtml(text)}</div>` : '';
  return `<vox-badge variant="${state.variant}">${escapeHtml(t(state.label))}</vox-badge> ${notes.join(' ')}${reason}`;
}

/** "openvox-agent 8.24.1", or "" for none. */
export function packageLabel(p) {
  if (!p || !p.package) return '';
  return p.version ? `${p.package} ${p.version}` : p.package;
}

function namesHTML(names) {
  const preview = names.slice(0, PREVIEW).map((n) => escapeHtml(n)).join(', ');
  const more = names.length > PREVIEW ? escapeHtml(tn(', and {count} more', ', and {count} more', names.length - PREVIEW)) : '';
  return `<p class="vox-ts-sm">${preview}${more}</p>`;
}

function batchFieldsHTML() {
  return `
      <div class="vox-display-flex vox-gap-md vox-flex-wrap vox-m-top-md">
        <div>
          <vox-input data-field="batchSize" class="field-narrow" type="number" min="1" max="100" step="1" label="${escapeHtml(t('Nodes at a time'))}" value="10"></vox-input>
          <div data-error-for="batchSize"></div>
        </div>
        <div>
          <vox-input data-field="stopAfterFailures" class="field-narrow" type="number" min="0" max="1000" step="1" label="${escapeHtml(t('Stop after failed nodes'))}" value="3"></vox-input>
          <div data-error-for="stopAfterFailures"></div>
        </div>
      </div>`;
}

function openDialog(heading, body, actionLabel) {
  const dialog = document.createElement('vox-dialog');
  dialog.heading = heading;
  dialog.setAttribute('light-dismiss', '');
  dialog.innerHTML = `
    <div class="run-task-scroll">
      ${body}
      <div data-error class="vox-m-top-md"></div>
    </div>
    <div slot="footer" class="dialog-footer-split">
      <vox-button variant="alt" data-action="cancel">${escapeHtml(t('Cancel'))}</vox-button>
      <vox-button variant="brand" data-action="start">${escapeHtml(actionLabel)}</vox-button>
    </div>`;
  dialog.addEventListener('vox-close', () => dialog.remove());
  dialog.querySelector('[data-action="cancel"]').addEventListener('click', () => dialog.close());
  document.body.appendChild(dialog);
  dialog.show();
  return dialog;
}

// Starts a job from a dialog: the request is sent, a refusal is shown by
// the field it names, and success opens the job.
async function start(dialog, url, request, windows) {
  const errorEl = dialog.querySelector('[data-error]');
  const button = dialog.querySelector('[data-action="start"]');
  errorEl.innerHTML = '';
  dialog.querySelectorAll('[data-error-for]').forEach((el) => { el.innerHTML = ''; });
  if (windows && !windows.apply(request)) return;
  button.disabled = true;
  try {
    const job = await sendJSON(url, 'POST', request);
    window.location.href = `/job.html?id=${job.id}`;
  } catch (err) {
    button.disabled = false;
    if (windows?.showRefusal(err)) return;
    const place = (err.field && dialog.querySelector(`[data-error-for="${CSS.escape(err.field)}"]`)) || errorEl;
    const message = err.message.charAt(0).toUpperCase() + err.message.slice(1);
    place.innerHTML = `<vox-alert variant="danger">${escapeHtml(message)}</vox-alert>`;
  }
}

function batchOptions(dialog) {
  const field = (name) => dialog.querySelector(`[data-field="${name}"]`);
  return { batchSize: Number(field('batchSize').value), stopAfterFailures: Number(field('stopAfterFailures').value) };
}

/**
 * Opens the upgrade dialog for the named nodes: a preview of what the run
 * would do to each, the batch options, a dry run, and - when some nodes
 * would change collection - the confirmation the run needs.
 */
export function openUpgradeDialog(targets) {
  const dialog = openDialog(t('Upgrade the Puppet agent'), `
      <div data-question></div>
      <div data-preview><vox-loader></vox-loader></div>
      <div class="vox-m-top-md"><vox-checkbox data-field="dryRun">${escapeHtml(t('Dry run: download the new package and report what would change, and change nothing'))}</vox-checkbox></div>
      ${batchFieldsHTML()}
      <p class="vox-ts-sm vox-color-text-2">${escapeHtml(t('Nodes are upgraded a batch at a time. When this many nodes have failed, no further batch is started. 0 never stops.'))}</p>
      <div data-windows class="vox-m-top-md"></div>`, t('Upgrade'));
  const windows = createWindowNotice(dialog.querySelector('[data-windows]'));
  dialog.querySelector('[data-field="dryRun"]').addEventListener('change', (ev) => windows.setExempt(ev.target.checked));
  const button = dialog.querySelector('[data-action="start"]');
  const preview = dialog.querySelector('[data-preview]');
  const question = targets.length === 1
    ? t('Upgrade the Puppet agent on {node}?', { node: targets[0] })
    : tn('Upgrade the Puppet agent on {count} node?', 'Upgrade the Puppet agent on {count} nodes?', targets.length);
  dialog.querySelector('[data-question]').innerHTML = `<p>${escapeHtml(question)}</p>${targets.length > 1 ? namesHTML(targets) : ''}`;
  button.disabled = true;

  sendJSON('/api/v1/orchestrator/puppet-agent-upgrades/preview', 'POST', { targets })
    .then((p) => {
      windows.show(p);
      const count = (pred) => p.nodes.filter(pred).length;
      const upgraded = count((n) => (n.state === 'puppet-agent' || n.state === 'other') && !n.newer);
      const lines = [
        t('Target: openvox-agent {target}', { target: targetLabel(p.target) }),
        tn('{count} node will be upgraded or moved to openvox-agent', '{count} nodes will be upgraded or moved to openvox-agent', upgraded),
      ];
      const current = count((n) => n.state === 'current');
      if (current) lines.push(tn('{count} node is already at the target and is left alone', '{count} nodes are already at the target and are left alone', current));
      const newer = count((n) => n.newer);
      if (newer) lines.push(tn('{count} node runs a newer version and is skipped', '{count} nodes run a newer version and are skipped', newer));
      const unknown = count((n) => n.state === 'unknown');
      if (unknown) lines.push(tn('{count} node has not reported its package; it is asked anyway', '{count} nodes have not reported their package; they are asked anyway', unknown));
      let html = `<ul class="vox-ts-sm">${lines.map((l) => `<li>${escapeHtml(l)}</li>`).join('')}</ul>`;
      if (p.busy?.length) {
        html += `<vox-alert variant="danger">${escapeHtml(t('Already in a patch run or an upgrade run, so the run would be refused: {nodes}', { nodes: p.busy.join(', ') }))}</vox-alert>`;
      }
      if (p.collectionChange > 0) {
        html += `
          <vox-alert variant="warning" class="vox-m-top-sm">${escapeHtml(tn(
            '{count} node moves to collection {collection}, a major upgrade. Puppet code written for the old collection may need changes.',
            '{count} nodes move to collection {collection}, a major upgrade. Puppet code written for the old collection may need changes.',
            p.collectionChange, { collection: p.target.collection }))}</vox-alert>
          <div class="vox-m-top-sm"><vox-checkbox data-field="confirmCollectionChange">${escapeHtml(t('I understand: move these nodes to collection {collection}', { collection: p.target.collection }))}</vox-checkbox></div>
          <div data-error-for="confirmCollectionChange"></div>`;
      }
      preview.innerHTML = html;
      const confirm = dialog.querySelector('[data-field="confirmCollectionChange"]');
      const ready = () => { button.disabled = Boolean(p.busy?.length) || (confirm && !confirm.checked); };
      confirm?.addEventListener('change', ready);
      ready();
    })
    .catch((err) => {
      preview.innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
    });

  button.addEventListener('click', () => {
    const options = {
      ...batchOptions(dialog),
      dryRun: dialog.querySelector('[data-field="dryRun"]').checked,
      confirmCollectionChange: Boolean(dialog.querySelector('[data-field="confirmCollectionChange"]')?.checked),
    };
    start(dialog, '/api/v1/orchestrator/puppet-agent-upgrades', { targets, options }, windows);
  });
}

/**
 * Opens the enroll dialog for the named agentless targets: what enrolling
 * does, the Puppet server they will be pointed at, and the batch options.
 */
export function openEnrollDialog(targets) {
  const question = targets.length === 1
    ? t('Enroll {target}?', { target: targets[0] })
    : tn('Enroll {count} target?', 'Enroll {count} targets?', targets.length);
  const dialog = openDialog(t('Enroll agentless targets'), `
      <p>${escapeHtml(question)}</p>${targets.length > 1 ? namesHTML(targets) : ''}
      <div data-server><vox-loader></vox-loader></div>
      <p class="vox-ts-sm vox-color-text-2">${escapeHtml(t('Each target runs the install script over SSH as its run-as user. A host enrolled with another Puppet server keeps its certificate. When its node connects, the target is replaced by it: its node group pins move to the node, and the target and its own login are deleted.'))}</p>
      ${batchFieldsHTML()}`, t('Enroll'));
  const button = dialog.querySelector('[data-action="start"]');
  const serverEl = dialog.querySelector('[data-server]');
  button.disabled = true;
  fetchJSON('/api/v1/agentless/enrollments/server')
    .then((info) => {
      if (!info.puppetServer) {
        serverEl.innerHTML = `<vox-alert variant="danger">${escapeHtml(t('No node-facing Puppet server address is configured, so targets cannot be pointed at this console. Set CONSOLE_PUPPET_SERVER_PUBLIC_ADDR first.'))}</vox-alert>`;
        return;
      }
      serverEl.innerHTML = `<p>${escapeHtml(t('Puppet server: {server}', { server: info.puppetServer }))}</p>`;
      button.disabled = false;
    })
    .catch((err) => {
      serverEl.innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
    });
  button.addEventListener('click', () => start(dialog, '/api/v1/agentless/enrollments', { targets, options: batchOptions(dialog) }));
}

// --- the job page ---

const OUTCOMES = {
  upgraded: ['tip', N_('Upgraded')],
  would_upgrade: ['neutral', N_('Would upgrade')],
  unchanged: ['neutral', N_('Unchanged')],
  skipped: ['neutral', N_('Skipped')],
  failed: ['danger', N_('Failed')],
  enrolled: ['tip', N_('Enrolled')],
};

function outcomeBadge(outcome) {
  if (!outcome) return '';
  const [variant, label] = OUTCOMES[outcome] || ['neutral', outcome];
  return `<vox-badge variant="${variant}">${escapeHtml(t(label))}</vox-badge>`;
}

/** Badges naming what an upgrade run installs. */
export function upgradeOptionBadges(options) {
  if (!options) return '';
  const badges = [`<vox-badge variant="neutral">openvox-agent ${escapeHtml(targetLabel(options))}</vox-badge>`];
  if (options.dryRun) badges.push(`<vox-badge variant="tip">${escapeHtml(t('Dry run'))}</vox-badge>`);
  return badges.join(' ');
}

function outputHTML(output) {
  return output ? `<div class="job-output"><vox-code-block language="text" no-header>${escapeHtml(output)}</vox-code-block></div>` : '';
}

function upgradeDetail(r) {
  const facts = [];
  if (r.to) facts.push(t('Would install: {package}', { package: packageLabel(r.to) }));
  if (r.downloadable !== undefined) facts.push(r.downloadable ? t('The new package downloaded.') : t('The new package could not be downloaded.'));
  if (r.serviceBefore || r.serviceAfter) facts.push(t('Puppet service: {before} before, {after} after', { before: r.serviceBefore || '—', after: r.serviceAfter || '—' }));
  if (r.puppetVersion) facts.push(t('puppet --version: {version}', { version: r.puppetVersion }));
  if (r.restored?.length) facts.push(t('Restored from the backup: {files}', { files: r.restored.join(', ') }));
  if (r.backup) facts.push(t('Backup: {path}', { path: r.backup }));
  if (r.reason) facts.push(r.reason);
  return facts.length ? `<ul class="vox-ts-sm">${facts.map((f) => `<li>${escapeHtml(f)}</li>`).join('')}</ul>` : '';
}

/** An upgrade run's nodes: what each ran before and after, and its output. */
export function upgradeTargetsHTML(job) {
  const targets = job.targets || [];
  if (targets.length === 0) return `<vox-empty-state heading="${t('No targets')}"></vox-empty-state>`;
  const rows = targets.map((target) => {
    const r = target.result || {};
    const after = r.after && packageLabel(r.after) !== packageLabel(r.before) ? packageLabel(r.after) : (r.after ? '=' : '');
    const detail = upgradeDetail(r) + outputHTML(target.output);
    return `
        <tr>
          <td><a href="/node.html?name=${encodeURIComponent(target.certname)}">${escapeHtml(target.certname)}</a></td>
          <td>${target.batch ?? ''}</td>
          <td><vox-badge variant="${statusVariant(target.status)}">${escapeHtml(statusLabel(target.status))}</vox-badge> ${outcomeBadge(r.outcome)}${r.collectionChange ? ` <vox-badge variant="warning">${escapeHtml(t('Changes collection'))}</vox-badge>` : ''}</td>
          <td>${escapeHtml(packageLabel(r.before))}</td>
          <td>${escapeHtml(after)}</td>
          <td>${target.errorDetail ? escapeHtml(target.errorDetail) : ''}</td>
        </tr>${detail ? `
        <tr><td colspan="6" style="max-width: 0">
          <vox-disclosure summary="${escapeHtml(t('Details for {node}', { node: target.certname }))}">${detail}</vox-disclosure>
        </td></tr>` : ''}`;
  }).join('');
  return `
      <div class="vox-table-wrap">
        <table class="vox-table vox-table--striped">
          <thead><tr><th scope="col">${t('Node')}</th><th scope="col">${t('Batch')}</th><th scope="col">${t('Status')}</th><th scope="col">${t('Before')}</th><th scope="col">${t('After')}</th><th scope="col">${t('Error')}</th></tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>`;
}

/** An enroll job's targets: the node each became, and the script's output. */
export function enrollTargetsHTML(job) {
  const targets = job.targets || [];
  if (targets.length === 0) return `<vox-empty-state heading="${t('No targets')}"></vox-empty-state>`;
  const rows = targets.map((target) => {
    const r = target.result || {};
    const node = r.certname && r.outcome === 'enrolled'
      ? `<a href="/node.html?name=${encodeURIComponent(r.certname)}">${escapeHtml(r.certname)}</a>`
      : escapeHtml(r.certname || '');
    return `
        <tr>
          <td>${escapeHtml(target.certname)}</td>
          <td>${target.batch ?? ''}</td>
          <td><vox-badge variant="${statusVariant(target.status)}">${escapeHtml(statusLabel(target.status))}</vox-badge> ${outcomeBadge(r.outcome === 'failed' ? '' : r.outcome)}</td>
          <td>${node}</td>
          <td>${target.exitCode === undefined || target.exitCode === null ? '' : target.exitCode}</td>
          <td>${target.errorDetail ? escapeHtml(target.errorDetail) : ''}</td>
        </tr>${target.output ? `
        <tr><td colspan="6" style="max-width: 0">
          <vox-disclosure summary="${escapeHtml(t('Output from {node}', { node: target.certname }))}">${outputHTML(target.output)}</vox-disclosure>
        </td></tr>` : ''}`;
  }).join('');
  return `
      <div class="vox-table-wrap">
        <table class="vox-table vox-table--striped">
          <thead><tr><th scope="col">${t('Target')}</th><th scope="col">${t('Batch')}</th><th scope="col">${t('Status')}</th><th scope="col">${t('Node')}</th><th scope="col">${t('Exit code')}</th><th scope="col">${t('Error')}</th></tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>`;
}
