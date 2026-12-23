// Carries a half-filled run or task from a dialog to the schedule form
// ("Schedule instead"). The draft lives in sessionStorage for the one
// navigation: it holds what was typed, which can include a task's
// sensitive value, so it is removed as soon as the form has read it and
// is never put in the URL.

const KEY = 'console.scheduleDraft';

/**
 * Opens the schedule form filled in with draft.
 *
 * @param {object} draft the fields of a schedule that are known so far:
 *   kind, and any of options, task, environment, params, timeoutSeconds,
 *   targets, query, group.
 */
export function scheduleInstead(draft) {
  try {
    sessionStorage.setItem(KEY, JSON.stringify(draft));
  } catch {
    // Without storage the form simply opens empty.
  }
  window.location.href = '/schedule-edit.html?draft=1';
}

/** Returns the draft left by scheduleInstead, once, or null. */
export function takeDraft() {
  try {
    const raw = sessionStorage.getItem(KEY);
    sessionStorage.removeItem(KEY);
    return raw ? JSON.parse(raw) : null;
  } catch {
    return null;
  }
}

const WARNING_KEY = 'console.scheduleWarning';

/**
 * Carries what the console warned of when a schedule was saved - that a
 * coming start would be skipped - to the page it is then shown on.
 */
export function leaveWarning(id, text) {
  try {
    if (text) sessionStorage.setItem(WARNING_KEY, JSON.stringify({ id, text }));
    else sessionStorage.removeItem(WARNING_KEY);
  } catch {
    // Without storage the skipped start still shows once it happens.
  }
}

/** Returns the warning left for this schedule, once, or ''. */
export function takeWarning(id) {
  try {
    const left = JSON.parse(sessionStorage.getItem(WARNING_KEY));
    sessionStorage.removeItem(WARNING_KEY);
    return left && String(left.id) === String(id) ? left.text : '';
  } catch {
    return '';
  }
}
