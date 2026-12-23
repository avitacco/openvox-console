// Maintenance windows and blackouts (add-maintenance-windows): how one is
// worded, and the part of a start dialog that says which nodes are closed
// and asks for the reason that overrides it.

import { sendJSON, escapeHtml, hasPermission, formatDateTime, language, t, tn } from './app.js';
import { splitDuration, closedEffect } from './window-rules.js';

// How many closed nodes are named before the rest are counted.
const PREVIEW = 5;

/** A moment in a window's own zone, with the zone named. */
export function formatInZone(value, timeZone) {
  const options = { weekday: 'short', year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', timeZoneName: 'short' };
  try {
    return formatDateTime(value, { ...options, timeZone });
  } catch {
    return formatDateTime(value, options); // a zone this browser does not know
  }
}

/** A weekday's name in the console's language; 0 is Sunday. */
export function weekdayName(day, width = 'long') {
  // 4 January 1970 was a Sunday.
  return new Intl.DateTimeFormat(language(), { weekday: width, timeZone: 'UTC' }).format(new Date(Date.UTC(1970, 0, 4 + day)));
}

export function durationText(minutes) {
  const { count, unit } = splitDuration(minutes);
  switch (unit) {
    case 'day':
      return tn('{count} day', '{count} days', count);
    case 'hour':
      return tn('{count} hour', '{count} hours', count);
    default:
      return tn('{count} minute', '{count} minutes', count);
  }
}

/** Which of a weekday in the month a monthly window falls on. */
export function weekText(week, day) {
  const names = {
    1: t('First {day} of the month', { day }),
    2: t('Second {day} of the month', { day }),
    3: t('Third {day} of the month', { day }),
    4: t('Fourth {day} of the month', { day }),
    '-1': t('Last {day} of the month', { day }),
  };
  return names[week] || day;
}

/** "Sun, Wed at 02:00 for 4 hours (Europe/Berlin)". */
export function recurrenceText(w) {
  let days;
  if (w.recurrence === 'weekly') {
    days = (w.weekdays || []).length === 7 ? t('Every day') : (w.weekdays || []).map((d) => weekdayName(d, 'short')).join(', ');
  } else if (w.recurrence === 'monthly') {
    days = weekText(w.week, weekdayName(w.weekdays[0]));
  } else {
    days = formatDateTime(`${w.date}T00:00:00Z`, { dateStyle: 'medium', timeZone: 'UTC' });
  }
  return t('{days} at {time} for {duration} ({zone})', { days, time: w.startTime, duration: durationText(w.durationMinutes), zone: w.timeZone });
}

export function kindBadge(w) {
  return w.kind === 'blackout'
    ? `<vox-badge variant="danger">${escapeHtml(t('Blackout'))}</vox-badge>`
    : `<vox-badge variant="tip">${escapeHtml(t('Maintenance window'))}</vox-badge>`;
}

/** Why a node is closed and when it opens, as a sentence without its name. */
export function closedReason(c) {
  const why = c.blackout
    ? t('In the blackout "{window}".', { window: c.window })
    : t('Outside the maintenance window "{window}".', { window: c.window });
  const opens = c.opensAt
    ? t('Next open: {when}.', { when: formatInZone(c.opensAt, c.timeZone) })
    : t('It does not open in the next year.');
  return `${why} ${opens}`;
}

/** Closed nodes as a list, the first few by name. */
export function closedListHTML(closed, limit = PREVIEW) {
  const items = closed.slice(0, limit).map((c) => `<li><strong>${escapeHtml(c.certname)}</strong>: ${escapeHtml(closedReason(c))}</li>`);
  if (closed.length > limit) items.push(`<li>${escapeHtml(tn('and {count} more', 'and {count} more', closed.length - limit))}</li>`);
  return `<ul class="closed-nodes">${items.join('')}</ul>`;
}

/**
 * The part of a start dialog about windows: empty until a node of the
 * choice is closed, then which, why and until when, and - for someone who
 * may override - a field for the reason.
 *
 * @param {HTMLElement} root
 */
export function createWindowNotice(root) {
  root.innerHTML = '<div data-window-closed></div><div data-window-reason class="vox-m-top-md" style="display: none"></div>';
  const closedEl = root.querySelector('[data-window-closed]');
  const reasonEl = root.querySelector('[data-window-reason]');
  const canOverride = hasPermission('windows:override');
  reasonEl.innerHTML = `
    <vox-textarea data-override-reason rows="2" label="${escapeHtml(t('Reason for overriding the window'))}"
      note="${escapeHtml(t('Kept with the job and in the audit log.'))}"></vox-textarea>
    <div data-override-error></div>`;
  const input = reasonEl.querySelector('[data-override-reason]');
  const errorEl = reasonEl.querySelector('[data-override-error]');
  let effect = 'none';
  let exempt = false;

  function update() {
    root.style.display = exempt ? 'none' : '';
    reasonEl.style.display = effect !== 'none' && canOverride ? '' : 'none';
    errorEl.innerHTML = '';
  }

  /** Shows what a preview of the choice said; named is whether its nodes were listed. */
  function show({ closed, count = Infinity, windowsError } = {}, named = true) {
    effect = closedEffect(closed, count, named);
    let html = '';
    if (windowsError) {
      html = `<vox-alert variant="warning">${escapeHtml(t('Maintenance windows could not be checked, so the job would be refused: {error}', { error: windowsError }))}</vox-alert>`;
    } else if (effect === 'refused') {
      html = `<vox-alert variant="warning">${escapeHtml(tn('{count} node is closed, so nothing would start.', '{count} nodes are closed, so nothing would start.', closed.length))}${closedListHTML(closed)}</vox-alert>`;
    } else if (effect === 'narrowed') {
      html = `<vox-alert variant="info">${escapeHtml(tn('{count} node is closed and would be left out.', '{count} nodes are closed and would be left out.', closed.length))}${closedListHTML(closed)}${
        canOverride ? escapeHtml(t('To run on them as well, give a reason below.')) : ''}</vox-alert>`;
    }
    closedEl.innerHTML = html;
    update();
  }

  function showError(message) {
    errorEl.innerHTML = `<vox-alert variant="danger">${escapeHtml(message)}</vox-alert>`;
    reasonEl.scrollIntoView({ block: 'nearest' });
  }

  return {
    show,
    /** Asks which of a choice's nodes are closed now, and shows them. */
    async check(target, { patching = false } = {}) {
      try {
        show(await sendJSON('/api/v1/orchestrator/targets/resolve', 'POST', { ...target, patching }), Boolean(target.targets));
      } catch {
        // Only advice: starting the job checks again and says why not.
      }
    },
    /** A no-op or dry run is not held to windows. */
    setExempt(value) {
      exempt = value;
      update();
    },
    /**
     * Adds the reason to a request. Returns false, having said so, when
     * the job cannot start without one.
     */
    apply(request) {
      errorEl.innerHTML = '';
      if (exempt || effect === 'none' || !canOverride) return true;
      const reason = (input.value || '').trim();
      if (reason) {
        request.overrideReason = reason;
        return true;
      }
      if (effect === 'refused') {
        showError(t('Give a reason to run on closed nodes.'));
        return false;
      }
      return true;
    },
    /** Shows a refusal that is about windows; false if err is not one. */
    showRefusal(err) {
      if (err.field === 'overrideReason' && reasonEl.style.display !== 'none') {
        showError(err.message.charAt(0).toUpperCase() + err.message.slice(1));
        return true;
      }
      if (err.reason !== 'window-closed' || !err.closed) return false;
      show({ closed: err.closed });
      root.scrollIntoView({ block: 'nearest' });
      return true;
    },
  };
}
