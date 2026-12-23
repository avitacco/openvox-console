// How a change preview's differences are laid out as lines, and what a
// preview's state means. Renders nothing; preview-common.js words it.

/** How many of a preview's nodes have a result. */
export function compared(counts) {
  return counts.total - counts.pending;
}

/** Whether a preview can still change. */
export function isLive(status) {
  return status === 'queued' || status === 'running';
}

/**
 * Whether a choice of nodes can only be previewed as a sample, and
 * whether a sample would be any smaller than the whole.
 */
export function sampleChoice({ count = 0, sampleCount = 0, maxNodes = Infinity }) {
  return { offered: sampleCount > 0 && sampleCount < count, needed: count > maxNodes };
}

// A text is shown as it is; anything else, and a text beside something
// that is not one ("2" against 2), as JSON, so that the two differ.
function show(value, other) {
  if (typeof value === 'string' && (other === undefined || typeof other === 'string')) return value;
  return JSON.stringify(value, null, 2);
}

function linesOf(kind, text) {
  return text.split('\n').map((line) => ({ kind, text: line }));
}

/**
 * The lines showing one changed parameter: "-" as it was, "+" as it
 * would be, "~" for lines left out. Empty for one whose value is not
 * shown (a secret, or too large).
 */
export function paramLines(param) {
  if (param.hidden || param.large) return [];
  if (param.lines) return param.lines.map(({ kind, text = '' }) => ({ kind, text }));
  const lines = [];
  if (param.old !== undefined) lines.push(...linesOf('-', show(param.old, param.new)));
  if (param.new !== undefined) lines.push(...linesOf('+', show(param.new, param.old)));
  return lines;
}
