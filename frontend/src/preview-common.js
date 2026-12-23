// Change previews (add-change-previews): the wording the list and the
// result page share.

import { escapeHtml, t, tn } from './app.js';
import { targetSourceHTML } from './target-picker.js';

/**
 * Text that keeps its own direction inside a sentence. Without it a
 * user name and the date after it run into each other in Arabic.
 */
export function isolate(text) {
  return `\u2068${text}\u2069`;
}

export function previewTitle(preview) {
  return t('{candidate} against {base}', { candidate: isolate(preview.candidate), base: isolate(preview.base) });
}

export function previewBadge(status) {
  const known = {
    queued: ['neutral', t('Waiting for another preview')],
    running: ['info', t('Comparing')],
    finished: ['success', t('Finished')],
    cancelled: ['neutral', t('Cancelled')],
    failed: ['danger', t('Stopped')],
  };
  const [variant, label] = known[status] || ['neutral', status];
  return `<vox-badge variant="${variant}">${escapeHtml(label)}</vox-badge>`;
}

/** What became of nodes, worst first; the names are those of counts. */
export function outcomes() {
  return [
    { key: 'broken', outcome: 'broken', variant: 'danger', label: t('Broken by the change') },
    { key: 'changed', outcome: 'changed', variant: 'warning', label: t('Changed') },
    { key: 'repaired', outcome: 'repaired', variant: 'success', label: t('Repaired by the change') },
    { key: 'failing', outcome: 'failing', variant: 'neutral', label: t('Failing in both') },
    { key: 'notCompared', outcome: 'error', variant: 'neutral', label: t('Not compared') },
    { key: 'unchanged', outcome: 'unchanged', variant: 'neutral', label: t('Unchanged') },
  ];
}

/** "Web", a query, or how many nodes were listed. */
export function sourceHTML(preview) {
  const source = targetSourceHTML(preview.source);
  const nodes = escapeHtml(tn('{count} node', '{count} nodes', preview.counts.total));
  return source ? `${source} <span class="vox-color-text-2">(${nodes})</span>` : nodes;
}
