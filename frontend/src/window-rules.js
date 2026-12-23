// What the maintenance window pages work out for themselves
// (add-maintenance-windows). No page and no translation here, so that it
// can be tested on its own.

const UNITS = [['day', 24 * 60], ['hour', 60], ['minute', 1]];

/** A length in minutes as the largest unit that states it exactly. */
export function splitDuration(minutes) {
  for (const [unit, size] of UNITS) {
    if (minutes > 0 && minutes % size === 0) return { count: minutes / size, unit };
  }
  return { count: minutes, unit: 'minute' };
}

/** The reverse of splitDuration. */
export function joinDuration(count, unit) {
  const size = UNITS.find(([name]) => name === unit)?.[1] ?? 1;
  return Math.round(Number(count) * size);
}

/**
 * Whether a one-off maintenance window is over. Its nodes are still held
 * to it, so nothing else opens them until it is changed or deleted.
 */
export function isSpent(w) {
  return w.kind === 'maintenance' && w.recurrence === 'once' && !w.active && !w.next;
}

/** Whether windows hold a plan: not when every step is a no-op run. */
export function planIsHeld(steps) {
  return !(steps || []).every((s) => s.kind !== 'task' && Boolean((s.options || s.runOptions)?.noop));
}

/**
 * What a dialog says about the closed nodes of a choice. Nodes given by
 * name are refused together; a query or group goes ahead on the rest.
 *
 * @returns {'none'|'refused'|'narrowed'}
 */
export function closedEffect(closed, count, named) {
  if (!closed || closed.length === 0) return 'none';
  return named || closed.length >= count ? 'refused' : 'narrowed';
}

/** The days of a week in the order a calendar in this language shows them. */
export function weekOrder(language) {
  let first = 1;
  try {
    const locale = new Intl.Locale(language);
    first = (locale.getWeekInfo?.() ?? locale.weekInfo)?.firstDay ?? 1;
  } catch {
    // An unknown language: Monday first.
  }
  return [0, 1, 2, 3, 4, 5, 6].map((i) => (first + i) % 7);
}
