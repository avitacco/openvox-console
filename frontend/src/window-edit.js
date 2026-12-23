// The form for one maintenance window or blackout. The console checks it
// when it is saved, and what it refuses is shown beside the field.

import { fetchJSON, sendJSON, escapeHtml, requirePermission, confirmDialog, treeOrder, language, qs, t } from './app.js';
import { setSelectValue } from './target-picker.js';
import { timeZoneName, sentence } from './schedule-common.js';
import { weekdayName, weekText } from './windows-common.js';
import { splitDuration, joinDuration, weekOrder } from './window-rules.js';

if (requirePermission('windows:manage')) {
  const id = qs('id');
  const path = `/api/v1/windows/${encodeURIComponent(id)}`;
  const el = (name) => document.getElementById(name);
  const groupsEl = el('groups');
  const weekdaysEl = el('weekdays');
  const saveButton = el('save');
  const days = weekOrder(language());

  weekdaysEl.innerHTML = days.map((d) => `<vox-checkbox data-weekday="${d}">${escapeHtml(weekdayName(d))}</vox-checkbox>`).join('');
  el('month-weekday').innerHTML = days.map((d) => `<option value="${d}">${escapeHtml(weekdayName(d))}</option>`).join('');
  el('month-week').innerHTML = [1, 2, 3, 4, -1].map((w) => `<option value="${w}">${escapeHtml(weekText(w, '…'))}</option>`).join('');
  try {
    el('time-zones').innerHTML = ['UTC', ...Intl.supportedValuesOf('timeZone')].map((z) => `<option value="${escapeHtml(z)}"></option>`).join('');
  } catch {
    // An older browser: the zone is typed.
  }

  function showPanes() {
    const recurrence = el('recurrence').value || 'weekly';
    for (const name of ['weekly', 'monthly', 'once']) {
      el(`${name}-pane`).style.display = recurrence === name ? '' : 'none';
    }
    el('once-note').style.display = recurrence === 'once' && el('kind').value !== 'blackout' ? '' : 'none';
  }

  // Attached groups are shown even when the group list cannot be read, so
  // that saving never drops one the form did not mention.
  async function loadGroups(attached) {
    const selected = new Set(attached.map((g) => g.id));
    let rows = attached.map((g) => ({ group: g, depth: 0 }));
    try {
      rows = treeOrder((await fetchJSON('/api/v1/groups?all=true')).items);
    } catch {
      groupsEl.insertAdjacentHTML('beforebegin', `<vox-alert variant="info">${escapeHtml(t('Node groups cannot be listed: your role needs to be able to read them.'))}</vox-alert>`);
    }
    groupsEl.innerHTML = rows
      .map(({ group, depth }) => `<vox-checkbox data-group-id="${group.id}" ${selected.has(group.id) ? 'checked' : ''} style="padding-inline-start: ${depth * 1.5}rem">${escapeHtml(group.name)}</vox-checkbox>`)
      .join('');
  }

  async function build(w) {
    el('name').value = w.name || '';
    el('start-time').value = w.startTime || '02:00';
    el('time-zone').value = w.timeZone || timeZoneName() || 'UTC';
    el('date').value = w.date || '';
    const { count, unit } = splitDuration(w.durationMinutes || 240);
    el('duration').value = String(count);
    weekdaysEl.querySelectorAll('[data-weekday]').forEach((box) => {
      box.checked = w.recurrence === 'weekly' && w.weekdays.includes(Number(box.dataset.weekday));
    });
    // A select shows a value only once it has taken in its options.
    await customElements.whenDefined('vox-select');
    await new Promise((resolve) => { requestAnimationFrame(resolve); });
    const monthly = w.recurrence === 'monthly' ? w : { week: 2, weekdays: [2] };
    for (const [name, value] of [['kind', w.kind || 'maintenance'], ['covers', w.covers || 'all'], ['recurrence', w.recurrence || 'weekly'],
      ['duration-unit', unit], ['month-week', monthly.week], ['month-weekday', monthly.weekdays[0]]]) {
      setSelectValue(el(name), String(value));
    }
    showPanes();
    await loadGroups(w.groups || []);
  }

  function collect() {
    const recurrence = el('recurrence').value;
    const body = {
      name: el('name').value.trim(),
      kind: el('kind').value,
      covers: el('covers').value,
      groupIds: [...groupsEl.querySelectorAll('[data-group-id]')].filter((box) => box.checked).map((box) => Number(box.dataset.groupId)),
      timeZone: el('time-zone').value.trim(),
      recurrence,
      startTime: el('start-time').value,
      durationMinutes: joinDuration(el('duration').value, el('duration-unit').value),
    };
    if (recurrence === 'weekly') {
      body.weekdays = [...weekdaysEl.querySelectorAll('[data-weekday]')].filter((box) => box.checked).map((box) => Number(box.dataset.weekday));
    } else if (recurrence === 'monthly') {
      body.week = Number(el('month-week').value);
      body.weekdays = [Number(el('month-weekday').value)];
    } else {
      body.date = el('date').value;
    }
    return body;
  }

  function showRefusal(err) {
    // Two fields share a message place in the monthly pane.
    const place = [...document.querySelectorAll(`[data-error-for~="${CSS.escape(err.field || 'form')}"]`)].find((x) => x.offsetParent !== null) || el('form-error');
    place.innerHTML = `<vox-alert variant="danger">${escapeHtml(sentence(err.message))}</vox-alert>`;
    place.scrollIntoView({ block: 'center', behavior: 'smooth' });
  }

  function clearErrors() {
    document.querySelectorAll('[data-error-for]').forEach((x) => { x.innerHTML = ''; });
  }

  el('recurrence').addEventListener('change', showPanes);
  el('kind').addEventListener('change', showPanes);

  saveButton.addEventListener('click', async () => {
    clearErrors();
    saveButton.disabled = true;
    try {
      await sendJSON(id ? path : '/api/v1/windows', id ? 'PUT' : 'POST', collect());
      window.location.href = '/windows.html';
    } catch (err) {
      showRefusal(err);
      saveButton.disabled = false;
    }
  });

  el('delete').addEventListener('click', async () => {
    const confirmed = await confirmDialog({
      heading: t('Delete this window?'),
      body: `<p>${escapeHtml(t('Jobs are no longer held to it. If it is the only maintenance window of its nodes, they can be changed at any time.'))}</p>`,
      confirmLabel: t('Delete'),
      danger: true,
    });
    if (!confirmed) return;
    clearErrors();
    try {
      await fetchJSON(path, { method: 'DELETE' });
      window.location.href = '/windows.html';
    } catch (err) {
      showRefusal(err);
    }
  });

  async function load() {
    if (!id) {
      build({});
      return;
    }
    el('heading').textContent = t('Edit window');
    el('breadcrumb-current').textContent = t('Edit window');
    try {
      const w = await fetchJSON(path);
      el('delete').style.display = '';
      build(w);
    } catch (err) {
      el('window-form').innerHTML = `<vox-alert variant="danger">${escapeHtml(err.message)}</vox-alert>`;
    }
  }

  load();
}
