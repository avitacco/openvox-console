import { fetchJSON, sendJSON, escapeHtml, hasPermission, qs, withLoading, t } from './app.js';
import { openRunTaskDialog } from './run-task.js';
import { openRunPuppetDialog } from './run-puppet.js';
import { createClassEditor } from './class-editor.js';
import { createRuleEditor } from './rule-editor.js';
import { AGENT_SPECIFIED, OTHER_ENVIRONMENT, choiceFor, nameFor, classEnvironment } from './environment-choice.js';

const id = qs('id');
const isEdit = Boolean(id);

const nameEl = document.getElementById('name');
const priorityEl = document.getElementById('priority');
const parentEl = document.getElementById('parent');
const parentFieldEl = document.getElementById('parent-field');
const matchingSectionEl = document.getElementById('matching-section');
const warningsEl = document.getElementById('override-warnings');
const rootNoteEl = document.getElementById('root-note');
const pinsOutsideEl = document.getElementById('pins-outside');
// The environment is a choice - not set, chosen by the agent, one the
// server reports, or "Other" with a typed name. environmentEl is that
// typed name, shown only for Other; read and write it through
// getEnvironment/setEnvironment (see environment-choice.js).
const environmentEl = document.getElementById('environment');
const environmentChoiceEl = document.getElementById('environment-choice');
const agentNoteEl = document.getElementById('environment-agent-note');
let knownEnvironments = [];
const classEditor = createClassEditor({ root: document.getElementById('classes-editor') });
const parametersEl = document.getElementById('parameters');
const configDataEl = document.getElementById('config-data');
const configDataErrorEl = document.getElementById('config-data-error');
const pinsEl = document.getElementById('pins');
const ruleEditor = createRuleEditor({
  builderEl: document.getElementById('rule-builder'),
  jsonEl: document.getElementById('rule'),
  jsonToggle: document.getElementById('rule-json-toggle'),
  errorEl: document.getElementById('rule-error'),
  previewButton: document.getElementById('rule-preview'),
  previewEl: document.getElementById('rule-preview-result'),
  announceEl: document.getElementById('rule-announce'),
  draft: () => ({
    id: isEdit ? Number(id) : undefined,
    parentId: parentEl.value ? Number(parentEl.value) : undefined,
    pins: parseJSONField(pinsEl, []),
  }),
});
const errorEl = document.getElementById('form-error');
const saveButton = document.getElementById('save');
const deleteButton = document.getElementById('delete');
const matchingNodesSection = document.getElementById('matching-nodes-section');
const matchingNodesEl = document.getElementById('matching-nodes');
const runNowButton = document.getElementById('run-now');
const runNowError = document.getElementById('run-now-error');
const runTaskButton = document.getElementById('run-task');

let matchingCertnames = [];

// Every group's own-or-inherited environment, by group id, from the
// group list - what a group with no environment of its own takes from
// the parent chosen for it.
const inheritedEnvironment = new Map();

// The environment this group's classes are looked up in: its own, else
// the one its parent passes down, else production. Recomputed, and the
// class list reloaded, whenever the environment or the parent changes.
function refreshClassEnvironment() {
  const inherited = isRoot ? '' : inheritedEnvironment.get(Number(parentEl.value)) || '';
  return classEditor.setEnvironment(classEnvironment(getEnvironment(), inherited));
}

function getEnvironment() {
  return nameFor(environmentChoiceEl.value, environmentEl.value);
}

function setEnvironment(name) {
  const { selected, typed } = choiceFor(name, knownEnvironments);
  environmentEl.value = typed;
  renderEnvironmentChoices(selected);
}

// The typed-name field shows only for Other, and the note on what
// "Chosen by the agent" means only for that choice.
function showEnvironmentExtras(selected) {
  environmentEl.closest('.native-field').hidden = selected !== OTHER_ENVIRONMENT;
  agentNoteEl.hidden = selected !== AGENT_SPECIFIED;
}

// Rebuilds the dropdown: "not set" first (saying what the group then
// inherits), "chosen by the agent", the server's environments, then Other. A saved name the
// server does not list stays selectable, as Other with the name filled.
function renderEnvironmentChoices(selected) {
  const inherited = isRoot ? '' : inheritedEnvironment.get(Number(parentEl.value)) || '';
  const unset = inherited ? t('Not set (inherits {env})', { env: inherited }) : t('Not set');
  environmentChoiceEl.innerHTML =
    `<option value="">${escapeHtml(unset)}</option>` +
    `<option value="${AGENT_SPECIFIED}">${escapeHtml(t('Chosen by the agent'))}</option>` +
    knownEnvironments.map((e) => `<option value="${escapeHtml(e)}">${escapeHtml(e)}</option>`).join('') +
    `<option value="${OTHER_ENVIRONMENT}">${escapeHtml(t('Other...'))}</option>`;
  environmentChoiceEl.value = selected;
  environmentChoiceEl.requestUpdate?.();
  showEnvironmentExtras(selected);
}

// The server's environments, offered in the dropdown. A name not among
// them is still accepted through Other - the environment may not be
// deployed yet - and no list at all just leaves Other to type in.
async function loadEnvironmentOptions() {
  try {
    const { environments } = await fetchJSON('/api/v1/classes/environments');
    knownEnvironments = environments || [];
  } catch {
    knownEnvironments = [];
  }
  setEnvironment(getEnvironment());
}

// True once the group being edited is known to be the built-in All
// Nodes group, whose name, parent, rule and pins are fixed.
let isRoot = false;
// The pinned certnames as last loaded or saved, for marking the ones
// that fall outside the parent.
let savedPins = [];

// Guards against saving an empty form over a real group: every field is
// populated by loadForEdit's fetch, so if that fetch never succeeded
// (network error, console restarting, expired token) the form still
// holds its blank defaults - and saving would write those over the
// stored classes, parameters, rule, and pins with no warning.
let loadedForEdit = false;

// The reason a save was refused, shown on the configuration data field
// with its disclosure opened, so it is not hidden behind a closed one.
function showConfigDataError(message) {
  document.getElementById('config-data-disclosure').open = true;
  configDataErrorEl.innerHTML = `<vox-alert variant="danger">${escapeHtml(message)}</vox-alert>`;
  configDataErrorEl.scrollIntoView({ behavior: 'smooth', block: 'center' });
}

function showError(message) {
  errorEl.innerHTML = `<vox-alert variant="danger">${escapeHtml(message)}</vox-alert>`;
}

// Offers every group as a parent except the one being edited and the
// groups beneath it - choosing one of those would make a loop, which
// the console refuses anyway.
async function loadParents(selectedId) {
  let groups;
  try {
    groups = (await fetchJSON('/api/v1/groups?all=true')).items;
  } catch (err) {
    showError(err.message);
    return;
  }

  const excluded = new Set();
  if (isEdit) {
    excluded.add(Number(id));
    let grew = true;
    while (grew) {
      grew = false;
      for (const g of groups) {
        if (g.parentId != null && excluded.has(g.parentId) && !excluded.has(g.id)) {
          excluded.add(g.id);
          grew = true;
        }
      }
    }
  }

  for (const g of groups) inheritedEnvironment.set(g.id, g.classEnvironment || '');

  const root = groups.find((g) => g.isRoot);
  const options = groups
    .filter((g) => !excluded.has(g.id))
    .sort((a, b) => Number(b.isRoot) - Number(a.isRoot) || a.name.localeCompare(b.name))
    .map((g) => `<option value="${g.id}">${escapeHtml(g.name)}</option>`)
    .join('');
  parentEl.innerHTML = options;
  const chosen = selectedId ?? root?.id;
  if (chosen != null) parentEl.value = String(chosen);
  parentEl.requestUpdate?.();
}

parentEl.addEventListener('change', () => {
  renderEnvironmentChoices(environmentChoiceEl.value);
  refreshClassEnvironment();
});
environmentEl.addEventListener('change', refreshClassEnvironment);
environmentChoiceEl.addEventListener('change', () => {
  showEnvironmentExtras(environmentChoiceEl.value);
  if (environmentChoiceEl.value === OTHER_ENVIRONMENT) environmentEl.focus();
  refreshClassEnvironment();
});

function warningText(w) {
  const vars = { ancestor: w.ancestorName, key: w.key, class: w.class };
  if (w.kind === 'environment') return t('a different environment from {ancestor}', vars);
  if (w.kind === 'parameter') return t('top-scope parameter {key}, which {ancestor} sets differently', vars);
  return t('parameter {key} of class {class}, which {ancestor} sets differently', vars);
}

// Shows where the hierarchy has overridden the priorities: the values
// this group sets against a higher-priority parent, and - after saving a
// parent - the groups beneath it that now do the same to it. Nothing is
// wrong with either; it is said so the priorities are not misread.
function renderOverrides(warnings, overriddenBy) {
  let html = '';
  if (warnings && warnings.length > 0) {
    const items = warnings.map((w) => `<li>${escapeHtml(warningText(w))}</li>`).join('');
    html += `
      <vox-alert variant="warning">
        <strong>${t('This group overrides a parent with a higher priority.')}</strong>
        ${t("Its value is the one used, because a group always wins over the groups above it. Priority alone would have chosen the parent's. This group sets:")}
        <ul>${items}</ul>
      </vox-alert>`;
  }
  if (overriddenBy && overriddenBy.length > 0) {
    const items = overriddenBy
      .map((o) => `<li><a href="/group.html?id=${o.groupId}">${escapeHtml(o.groupName)}</a></li>`)
      .join('');
    html += `
      <vox-alert variant="warning">
        <strong>${t('Groups beneath this one override it despite their lower priority.')}</strong>
        ${t('Their values are the ones used for their nodes:')}
        <ul>${items}</ul>
      </vox-alert>`;
  }
  warningsEl.innerHTML = html;
}

// The configuration data field: a JSON object (an empty field is {}).
// Anything else is refused on the field before a request is made.
function parseConfigData() {
  const data = parseJSONField(configDataEl, {});
  if (data === null || typeof data !== 'object' || Array.isArray(data)) {
    const err = new Error(t('Configuration data must be a JSON object: key/value pairs inside { }.'));
    err.configData = true;
    throw err;
  }
  return data;
}

function parseJSONField(el, fallback) {
  const raw = el.value.trim();
  if (raw === '') return fallback;
  return JSON.parse(raw);
}

function openIfPopulated(disclosureId, value) {
  const populated = Array.isArray(value) ? value.length > 0 : Object.keys(value || {}).length > 0;
  if (populated) document.getElementById(disclosureId).open = true;
}

async function loadForEdit() {
  document.getElementById('heading').textContent = 'Edit group';
  document.getElementById('breadcrumb-current').textContent = 'Edit group';
  deleteButton.style.display = '';
  matchingNodesSection.style.display = '';

  try {
    const g = await fetchJSON(`/api/v1/groups/${encodeURIComponent(id)}`);
    nameEl.value = g.name;
    isRoot = Boolean(g.isRoot);
    if (isRoot) {
      // All Nodes has no parent, priority, rule or pins to edit, and
      // cannot be renamed or deleted.
      nameEl.disabled = true;
      parentFieldEl.style.display = 'none';
      priorityEl.style.display = 'none';
      matchingSectionEl.style.display = 'none';
      deleteButton.style.display = 'none';
      rootNoteEl.style.display = '';
    } else {
      priorityEl.value = String(g.priority);
      await loadParents(g.parentId);
    }
    savedPins = g.pins || [];
    renderOverrides(g.warnings, null);
    setEnvironment(g.environment || '');
    // The class list first, so each stored value gets the control its
    // parameter's type calls for.
    await refreshClassEnvironment();
    classEditor.setClasses(g.classes || [], g.classWarnings);
    parametersEl.value = JSON.stringify(g.parameters || {}, null, 2);
    configDataEl.value = JSON.stringify(g.configData || {}, null, 2);
    ruleEditor.set(g.ruleTree);
    pinsEl.value = JSON.stringify(g.pins || [], null, 2);

    // These fields sit behind a disclosure so they don't dominate the
    // page - but a group that actually has classes, parameters, or pins
    // shouldn't hide them from someone opening it to edit.
    openIfPopulated('parameters-disclosure', g.parameters);
    openIfPopulated('config-data-disclosure', g.configData);
    openIfPopulated('pins-disclosure', g.pins);

    loadedForEdit = true;
  } catch (err) {
    showError(err.message);
  }

  loadMatchingNodes();
}

async function loadMatchingNodes() {
  try {
    const resp = await withLoading(matchingNodesEl, () => fetchJSON(`/api/v1/groups/${encodeURIComponent(id)}/nodes`));
    matchingCertnames = resp.certnames || [];
    renderPinsOutside(resp.pinsOutsideGroup || []);

    if (matchingCertnames.length === 0) {
      matchingNodesEl.innerHTML = `<vox-empty-state heading="${t('No nodes currently match this group')}"></vox-empty-state>`;
    } else {
      const items = matchingCertnames
        .map((certname) => `<li><a href="/node.html?name=${encodeURIComponent(certname)}">${escapeHtml(certname)}</a></li>`)
        .join('');
      matchingNodesEl.innerHTML = `<ul>${items}</ul>`;
    }

    if (hasPermission('orchestrator:run') && matchingCertnames.length > 0) {
      runNowButton.style.display = '';
      runTaskButton.style.display = '';
    }
  } catch (err) {
    matchingNodesEl.innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
    // Without node data there is no telling which pins take effect, so
    // none is marked and the page says why.
    if (savedPins.length > 0) {
      pinsOutsideEl.innerHTML = `<p class="vox-ts-sm vox-color-text-2">${t('Whether each pinned node is currently in this group is unavailable.')}</p>`;
      document.getElementById('pins-disclosure').open = true;
    }
  }
}

// A pin overrides this group's own rule but not its parent: a pinned
// node the parent does not match is not in the group. Said here so a
// pin with no effect is visible rather than silent.
function renderPinsOutside(certnames) {
  if (certnames.length === 0) {
    pinsOutsideEl.innerHTML = '';
    return;
  }
  const items = certnames.map((certname) => `<li>${escapeHtml(certname)}</li>`).join('');
  pinsOutsideEl.innerHTML = `
    <vox-alert variant="warning">
      ${t('These pinned nodes are not currently in this group, because they are not in its parent group (or are not known to the console):')}
      <ul>${items}</ul>
    </vox-alert>`;
  document.getElementById('pins-disclosure').open = true;
}

runTaskButton.addEventListener('click', () => openRunTaskDialog({ targets: matchingCertnames, group: Number(id) }));

runNowButton.addEventListener('click', () => {
  runNowError.innerHTML = '';
  openRunPuppetDialog({ targets: matchingCertnames, group: Number(id) });
});

async function save() {
  errorEl.innerHTML = '';
  configDataErrorEl.innerHTML = '';
  ruleEditor.clearErrors();

  if (isEdit && !loadedForEdit) {
    showError("This group hasn't loaded yet, so saving now would overwrite it with empty values. Reload the page and try again.");
    return;
  }

  const ruleTree = isRoot ? null : ruleEditor.collect();
  if (ruleTree === undefined) {
    showError(t('Fix the match rule before saving.'));
    return;
  }

  let body;
  try {
    body = {
      name: nameEl.value.trim(),
      priority: Number(priorityEl.value),
      environment: getEnvironment() || null,
      classes: classEditor.getClasses(),
      parameters: parseJSONField(parametersEl, {}),
      configData: parseConfigData(),
      ruleTree,
      pins: parseJSONField(pinsEl, []),
    };
    if (isRoot) {
      // The fixed fields are sent as they stand; the console refuses
      // anything else for All Nodes.
      delete body.priority;
      body.pins = [];
    } else if (parentEl.value) {
      body.parentId = Number(parentEl.value);
    }
  } catch (err) {
    if (err.configData) {
      showConfigDataError(err.message);
      return;
    }
    showError(err.classEditor ? err.message : `Invalid JSON in one of the fields: ${err.message}`);
    return;
  }

  if (!body.name) {
    showError('Name is required.');
    return;
  }
  if (!isRoot && !Number.isFinite(body.priority)) {
    showError('Priority must be a number.');
    return;
  }

  try {
    const saved = isEdit
      ? await sendJSON(`/api/v1/groups/${encodeURIComponent(id)}`, 'PUT', body)
      : await sendJSON('/api/v1/groups', 'POST', body);

    // A save that leaves the hierarchy overriding the priorities stays
    // on the group so the warning is seen, instead of going back to the
    // list where it is only a badge.
    // Likewise a save that leaves classes or parameters not matching
    // the environment's code: the group page is where they are marked.
    const overrides = (saved.warnings || []).length > 0 || (saved.overriddenBy || []).length > 0;
    const mismatches = (saved.classWarnings || []).length > 0;
    if (!overrides && !mismatches) {
      window.location.href = '/groups.html';
      return;
    }
    if (!isEdit) {
      window.location.href = `/group.html?id=${saved.id}`;
      return;
    }
    savedPins = saved.pins || [];
    renderOverrides(saved.warnings, saved.overriddenBy);
    classEditor.setClasses(saved.classes || [], saved.classWarnings);
    (overrides ? warningsEl : document.getElementById('classes-editor')).scrollIntoView({ behavior: 'smooth', block: 'center' });
    loadMatchingNodes();
  } catch (err) {
    if (err.fields && err.fields.configData) {
      showConfigDataError(err.fields.configData);
      return;
    }
    if (err.fields && err.fields.rule) {
      ruleEditor.showRefusal(err.fields.rule);
      return;
    }
    showError(err.message);
  }
}

async function remove() {
  try {
    await sendJSON(`/api/v1/groups/${encodeURIComponent(id)}`, 'DELETE');
    window.location.href = '/groups.html';
  } catch (err) {
    // A role's permissions apply to this group's nodes; the server
    // refuses rather than silently take that access away.
    if (err.status === 409 && /granted to one or more roles/.test(err.message)) {
      showError(t('This group is granted to one or more roles. Remove it from those roles on the Roles page before deleting it.'));
      return;
    }
    showError(err.message);
  }
}

saveButton.addEventListener('click', save);
deleteButton.addEventListener('click', remove);

renderEnvironmentChoices('');
loadEnvironmentOptions();
if (isEdit) {
  loadForEdit();
} else {
  loadParents().then(refreshClassEnvironment);
}
