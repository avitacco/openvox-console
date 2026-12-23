// Imports node groups from a Puppet Enterprise export. The console works
// out what would be created each time a choice changes; this page only
// shows it and collects the choices.

import { fetchJSON, escapeHtml, requirePermission, treeOrder, withLoading, focusControl, t, tn } from './app.js';
import { AGENT_SPECIFIED } from './environment-choice.js';
import { setSelectValue } from './target-picker.js';
import { createRuleEditor } from './rule-editor.js';
import { importBody, withChoice } from './pe-import-request.js';

const SHOWN_NODES = 100;

const el = (id) => document.getElementById(id);
const alertHtml = (message, variant = 'danger') => `<vox-alert variant="${variant}">${escapeHtml(message)}</vox-alert>`;

// What a finding says. detail, where the server gives a reason of its own,
// is shown as it is.
function findingText(f) {
  const others = (f.others || []).join(', ');
  switch (f.kind) {
    case 'name-in-use':
      return t('The console already has a group with this name. Rename this one or leave it out.');
    case 'name-twice':
      return t('Another group in the file has the same name. Rename one of them or leave it out.');
    case 'name-missing':
      return t('It has no name. Give it one.');
    case 'parent-missing':
      return t('Its parent group is not in the file. Export that too, or leave this group out.');
    case 'rule':
      return t('Its rule cannot be converted exactly: {reason}. Replace the rule or leave the group out.', { reason: f.detail });
    case 'config-data':
      return t('Its data cannot be imported: {reason}', { reason: f.detail });
    case 'priority':
      return t("There is no priority left above the console's groups. Lower the highest one.");
    case 'rule-from-children':
      return t('It has no rule of its own, so it is given one matching the same nodes as the groups beneath it. Change it when you add a group there.');
    case 'no-nodes':
      return t('It has no rule and no groups beneath it, so it holds no nodes.');
    case 'root':
      return t("It holds what Puppet Enterprise's All Nodes group sets, for every node in the group you import into.");
    case 'interpolation':
      return t('{name} has a $ that Puppet Enterprise replaces with a fact. The console sends the value as written.', { name: f.subject });
    case 'escaped':
      return t('{name} has an escaped dollar sign, which becomes a plain $, as Puppet Enterprise would send it.', { name: f.subject });
    case 'description':
      return t('Its description is left out: groups here have none.');
    case 'class-deleted':
      return t('Puppet Enterprise no longer finds these classes in its code: {names}', { names: f.subject });
    case 'unknown-field':
      return t('Fields the console does not know are left out: {names}', { names: f.subject });
    case 'class':
      return t('{name} does not match the code in {environment}.', { name: f.subject, environment: f.detail });
    case 'conflict':
      return t('{others} sets {name} differently for some of the same nodes. Puppet Enterprise would report an error; here this group wins.', { others, name: f.subject });
    case 'environment-conflict':
      return t('{others} sets another environment for some of the same nodes. Puppet Enterprise would report an error; here this group wins.', { others });
    default:
      return f.message;
  }
}

const leftOutText = (reason) => (reason === 'infrastructure' ? t("Left out: it manages Puppet Enterprise's own servers.") : '');

if (requirePermission('classifier:write')) {
  const errorEl = el('import-error');
  const groupsEl = el('import-groups');
  const runButton = el('import-run');
  let exportText = '';
  let choices = { groups: {} };
  let plan = null;
  let latest = 0; // the last preview asked for; an earlier answer is dropped
  let editing = null; // the group whose rule is being replaced

  const editor = createRuleEditor({
    builderEl: el('rule-builder'), jsonEl: el('rule'), jsonToggle: el('rule-json-toggle'), errorEl: el('rule-error'),
    previewButton: el('rule-preview'), previewEl: el('rule-preview-result'), announceEl: el('rule-announce'),
    draft: () => ({ name: editing.name, parentId: choices.parentId, pins: editing.pins }),
  });

  const send = (path, confirmation) => fetchJSON(`/api/v1/groups/import/pe${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: importBody(exportText, choices, confirmation),
  });

  function contentsText(g) {
    return [
      g.classes.length && tn('{count} class', '{count} classes', g.classes.length),
      g.variables.length && tn('{count} variable', '{count} variables', g.variables.length),
      g.configData.length && tn('{count} data key', '{count} data keys', g.configData.length),
      g.pins.length && tn('{count} pinned node', '{count} pinned nodes', g.pins.length),
    ].filter(Boolean).join(', ');
  }

  function rowHtml(g) {
    const findings = plan.findings.filter((f) => f.groupId === g.id)
      .sort((a, b) => Number(b.blocking) - Number(a.blocking))
      .map((f) => `<li>${f.blocking ? `<vox-badge variant="danger">${escapeHtml(t('Must be settled'))}</vox-badge> ` : ''}${escapeHtml(findingText(f))}</li>`)
      .join('');
    const environment = g.environment === AGENT_SPECIFIED ? t('Chosen by the agent') : g.environment || '';
    const contents = [...g.classes, ...g.variables.map((v) => `$${v}`), ...g.configData, ...g.pins]
      .map((name) => `<li>${escapeHtml(name)}</li>`).join('');
    const sr = `<span class="vox-sr-only"> ${escapeHtml(g.name)}</span>`;
    const rule = !g.selected ? '' : `
      <vox-button size="sm" variant="alt" data-act="rule"><span>${escapeHtml(t('Edit rule'))}${sr}</span></vox-button>
      ${g.ruleReplaced ? `<vox-button size="sm" variant="alt" data-act="rule-back"><span>${escapeHtml(t('Use the original rule'))}${sr}</span></vox-button>` : ''}`;
    // A group beneath one that is left out has no choice of its own.
    const parent = plan.groups.find((other) => other.id === g.parentId);
    return `
      <tr data-group="${escapeHtml(g.id)}">
        <td><input type="checkbox" data-act="include" aria-label="${escapeHtml(t('Import {name}', { name: g.name }))}" ${g.selected ? 'checked' : ''} ${parent && !parent.selected ? 'disabled' : ''}></td>
        <td>
          <div class="import-name" style="padding-inline-start: ${g.depth * 1.5}rem">
            ${g.selected
              ? `<input class="native-control" data-act="name" aria-label="${escapeHtml(t('Name of {name}', { name: g.peName }))}" value="${escapeHtml(g.name)}">`
              : `<span class="vox-color-text-2">${escapeHtml(g.name)}</span>`}
            ${g.selected || !leftOutText(g.leftOut) ? '' : `<p class="vox-ts-sm vox-color-text-2 vox-m-y-none">${escapeHtml(leftOutText(g.leftOut))}</p>`}
            ${findings ? `<ul class="import-findings vox-ts-sm">${findings}</ul>` : ''}
            ${rule ? `<div class="rule-buttons vox-m-top-sm">${rule}</div>` : ''}
          </div>
        </td>
        <td>${contents ? `<details><summary>${escapeHtml(contentsText(g))}</summary><ul class="import-findings vox-ts-sm">${contents}</ul></details>` : '—'}</td>
        <td>${escapeHtml(environment)}</td>
        <td>${g.selected ? g.priority || '—' : '—'}</td>
        <td>${g.selected ? g.nodes : '—'}</td>
      </tr>`;
  }

  function changeText(c) {
    const parts = [];
    if (c.addedClasses) parts.push(t('gains {names}', { names: c.addedClasses.join(', ') }));
    if (c.changed) parts.push(t('gets a new value for {names}', { names: c.changed.join(', ') }));
    if (c.environment) {
      const name = (environment) => environment || t('none set');
      parts.push(t('environment {before} becomes {after}', { before: name(c.environment.before), after: name(c.environment.after) }));
    }
    return parts.join('; ');
  }

  function renderEffect() {
    const { knownNodes, changed } = plan.effect;
    if (changed.length === 0) {
      el('import-effect').innerHTML = `<p>${escapeHtml(tn('The {count} node the console knows is classified as before.', 'None of the {count} nodes the console knows would be classified differently.', knownNodes))}</p>`;
      return;
    }
    const rows = changed.slice(0, SHOWN_NODES)
      .map((c) => `<tr><td>${escapeHtml(c.certname)}</td><td>${escapeHtml(changeText(c))}</td></tr>`).join('');
    const more = changed.length > SHOWN_NODES ? `<p>${escapeHtml(t('The first {count} are shown.', { count: SHOWN_NODES }))}</p>` : '';
    el('import-effect').innerHTML = `
      <p>${escapeHtml(tn('{count} node would be classified differently from its next Puppet run.', '{count} nodes would be classified differently from their next Puppet run.', changed.length))}</p>
      <div class="vox-table-wrap import-nodes" tabindex="0" role="region" aria-label="${escapeHtml(t('Effect on nodes'))}">
        <table class="vox-table vox-table--striped">
          <thead><tr><th scope="col">${t('Node')}</th><th scope="col">${t('Effect on nodes')}</th></tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>${more}
      <label class="import-confirm vox-m-top-md"><input type="checkbox" id="import-confirm"> ${escapeHtml(t('These nodes may change'))}</label>`;
    el('import-confirm').addEventListener('change', updateRun);
  }

  const blocking = () => plan.findings.filter((f) => f.blocking).length;

  function updateRun() {
    const confirmed = plan && (plan.effect.changed.length === 0 || el('import-confirm')?.checked);
    runButton.disabled = !confirmed || blocking() > 0 || !plan.groups.some((g) => g.selected);
  }

  function render() {
    // Drawing the table again would lose the place of someone using the
    // keyboard.
    const active = document.activeElement?.closest?.('[data-act]');
    const at = active && groupsEl.contains(active) ? [active.closest('tr').dataset.group, active.dataset.act] : null;

    const selected = plan.groups.filter((g) => g.selected).length;
    const summary = tn('{count} group would be created.', '{count} groups would be created.', selected);
    const blocked = blocking() === 0 ? '' : tn('{count} finding must be settled first.', '{count} findings must be settled first.', blocking());
    el('import-summary').innerHTML = `<p>${escapeHtml(summary)}</p>${blocked ? alertHtml(blocked, 'warning') : ''}`;
    el('import-status').textContent = `${summary} ${blocked}`;
    groupsEl.innerHTML = `
      <div class="vox-table-wrap">
        <table class="vox-table">
          <thead><tr>
            <th scope="col"><span class="vox-sr-only">${t('Import')}</span></th><th scope="col">${t('Name')}</th><th scope="col">${t('Contents')}</th>
            <th scope="col">${t('Environment')}</th><th scope="col">${t('Priority')}</th><th scope="col">${t('Matching nodes')}</th>
          </tr></thead>
          <tbody>${plan.groups.map(rowHtml).join('')}</tbody>
        </table>
      </div>`;
    renderEffect();
    el('import-plan').hidden = false;
    updateRun();
    if (at) focusControl(groupsEl.querySelector(`tr[data-group="${CSS.escape(at[0])}"] [data-act="${at[1]}"]`));
  }

  async function preview(notice = '') {
    if (!exportText) return;
    const mine = ++latest;
    runButton.disabled = true;
    try {
      const answer = await withLoading(errorEl, () => send('/preview'));
      if (mine !== latest) return;
      plan = answer;
      errorEl.innerHTML = notice ? alertHtml(notice, 'warning') : '';
      render();
    } catch (err) {
      if (mine !== latest) return;
      plan = null;
      el('import-plan').hidden = true;
      errorEl.innerHTML = alertHtml(err.message);
    }
  }

  function closeRule() {
    editing = null;
    el('rule-section').hidden = true;
  }

  function choose(id, change) {
    choices = withChoice(choices, id, change);
    preview();
  }

  el('export-file').addEventListener('change', async () => {
    const file = el('export-file').files[0];
    latest++; // an answer about the last file is no longer wanted
    exportText = '';
    plan = null;
    choices = { ...choices, groups: {} };
    closeRule();
    el('import-plan').hidden = true;
    errorEl.innerHTML = '';
    if (!file) return;
    try {
      const text = await file.text();
      JSON.parse(text);
      exportText = text;
    } catch {
      // Not the parser's own words, which quote the file.
      errorEl.innerHTML = alertHtml(t('This file is not JSON.'));
      return;
    }
    preview();
  });

  el('parent').addEventListener('change', () => {
    choices = { ...choices, parentId: Number(el('parent').value) };
    preview();
  });

  groupsEl.addEventListener('change', (event) => {
    const { act } = event.target.dataset;
    const { group: id } = event.target.closest('tr').dataset;
    if (act === 'include') choose(id, { include: event.target.checked });
    if (act === 'name') choose(id, { name: event.target.value.trim() || undefined });
  });

  groupsEl.addEventListener('click', (event) => {
    const act = event.target.closest('vox-button')?.dataset.act;
    if (!act) return;
    const { group: id } = event.target.closest('tr').dataset;
    if (act === 'rule-back') {
      choose(id, { rule: undefined });
      return;
    }
    editing = plan.groups.find((g) => g.id === id);
    el('rule-heading').textContent = t('Rule for {name}', { name: editing.name });
    editor.clearErrors();
    el('rule-preview-result').innerHTML = '';
    editor.set(editing.ruleTree);
    el('rule').value = JSON.stringify(editing.ruleTree, null, 2);
    el('rule-section').hidden = false;
    el('rule-heading').focus();
  });

  el('rule-cancel').addEventListener('click', closeRule);
  el('rule-use').addEventListener('click', () => {
    const rule = editor.collect();
    if (rule === undefined) return;
    const { id } = editing;
    closeRule();
    choose(id, { rule });
  });

  runButton.addEventListener('click', async () => {
    runButton.disabled = true;
    try {
      const { groups } = await send('', { digest: plan.digest, confirm: Boolean(el('import-confirm')?.checked) });
      el('import-form').hidden = true;
      el('import-plan').hidden = true;
      const done = tn('{count} node group was imported.', '{count} node groups were imported.', groups.length);
      errorEl.innerHTML = `<vox-alert variant="success">${escapeHtml(done)} <a href="/groups.html">${escapeHtml(t('Node groups'))}</a></vox-alert>`;
      el('import-status').textContent = done;
    } catch (err) {
      if (err.reason === 'changed') {
        await preview(t("The console's node groups changed since the preview. This is a new one: check it before importing."));
      } else {
        errorEl.innerHTML = alertHtml(err.message);
        updateRun();
      }
      errorEl.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }
  });

  (async () => {
    try {
      const rows = treeOrder((await fetchJSON('/api/v1/groups?all=true')).items);
      el('parent').innerHTML = rows.map(({ group, depth }) => `<option value="${group.id}">${'  '.repeat(depth)}${escapeHtml(group.name)}</option>`).join('');
      choices.parentId = rows[0].group.id;
      setSelectValue(el('parent'), String(choices.parentId));
    } catch (err) {
      errorEl.innerHTML = alertHtml(err.message);
    }
  })();
}
