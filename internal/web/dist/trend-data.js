// Turns the compliance history into points on a chart: which days have a
// percentage, where the line breaks, and what the axis runs from.

export const STATES = ['compliant', 'corrected', 'pending', 'failed', 'not_reporting'];

/** The share of nodes that match their code, 0 to 100, or null with none. */
export function percentMatching(counts) {
  if (!counts) return null;
  const total = STATES.reduce((sum, s) => sum + (counts[s] || 0), 0);
  return total === 0 ? null : (100 * ((counts.compliant || 0) + (counts.corrected || 0))) / total;
}

/**
 * Rounds so that a fleet with one node out of step never reads as 100%,
 * nor one with a single node in step as 0%.
 */
export function roundPercent(value) {
  if (value > 0 && value < 0.1) return 0.1;
  if (value < 100 && value > 99.9) return 99.9;
  return Math.round(value * 10) / 10;
}

/**
 * Splits the days into unbroken runs of [index, percentage]. A day that
 * was not recorded, or on which there was nothing to count, ends a run:
 * the line is never drawn across it. valueOf is a day's percentage or null.
 */
export function runs(days, valueOf = (day) => percentMatching(day.counts)) {
  const out = [];
  let run = null;
  days.forEach((day, i) => {
    const value = valueOf(day);
    if (value === null) {
      run = null;
      return;
    }
    if (!run) out.push((run = []));
    run.push([i, value]);
  });
  return out;
}

/** Where the axis starts: a round ten below the lowest value, never 100. */
export function axisFloor(points) {
  const lowest = Math.min(100, ...points.map(([, v]) => v));
  return Math.max(0, Math.min(90, Math.floor((lowest - 1) / 10) * 10));
}

/** Up to `most` day indexes to label, first and last among them, evenly. */
export function labelledDays(count, most) {
  if (count <= 1) return count === 1 ? [0] : [];
  const n = Math.min(count, Math.max(2, most));
  return Array.from({ length: n }, (_, k) => Math.round((k * (count - 1)) / (n - 1)));
}
