// A trend: one line, a percentage for each day, with a crosshair, keyboard
// reading and a table of the same numbers. A day without a percentage is a
// break in the line. The policy trend is the nodes matching their code; a
// benchmark's is its rules passing, with a mark where its content changed.

import { escapeHtml, formatDate, formatNumber, t } from './app.js';
import { STATES, percentMatching, roundPercent, runs, axisFloor, labelledDays } from './trend-data.js';

const HEIGHT = 240;
const PAD = { top: 16, right: 56, bottom: 28, left: 48 };

// Days are UTC dates, so they are shown as such: a browser west of
// Greenwich would otherwise show each as the day before.
function dayLabel(date, options) {
  return formatDate(`${date}T00:00:00Z`, { timeZone: 'UTC', ...options });
}

export function percentText(value) {
  return formatNumber(roundPercent(value) / 100, { style: 'percent', maximumFractionDigits: 1 });
}

export function stateLabels() {
  return {
    compliant: t('Compliant'),
    corrected: t('Drift corrected'),
    pending: t('Changes pending'),
    failed: t('Failed'),
    not_reporting: t('Not reporting'),
  };
}

function tableHTML(days) {
  const labels = stateLabels();
  const rows = days.toReversed().map((d) => {
    const value = percentMatching(d.counts);
    const cells = d.counts
      ? STATES.map((s) => `<td>${formatNumber(d.counts[s] || 0)}</td>`).join('')
      : `<td colspan="${STATES.length}">${t('Not recorded')}</td>`;
    return `<tr><th scope="row">${escapeHtml(dayLabel(d.date))}</th><td>${value === null ? '—' : percentText(value)}</td>${cells}</tr>`;
  }).join('');
  return `
    <div class="vox-table-wrap trend-table">
      <table class="vox-table vox-table--striped">
        <thead><tr><th scope="col">${t('Day')}</th><th scope="col">${t('Match their code')}</th>${STATES.map((s) => `<th scope="col">${labels[s]}</th>`).join('')}</tr></thead>
        <tbody>${rows}</tbody>
      </table>
    </div>`;
}

function draw(plot, days, view) {
  const width = Math.max(280, plot.clientWidth);
  const lines = runs(days, view.value);
  const points = lines.flat();
  const floor = axisFloor(points);
  const right = width - PAD.right;
  const bottom = HEIGHT - PAD.bottom;
  const x = (i) => (days.length === 1 ? (PAD.left + right) / 2 : PAD.left + (i * (right - PAD.left)) / (days.length - 1));
  const y = (v) => bottom - ((v - floor) * (bottom - PAD.top)) / (100 - floor);

  const ticks = [floor, (floor + 100) / 2, 100];
  const grid = ticks.map((v) => `
    <line class="trend-grid" x1="${PAD.left}" x2="${right}" y1="${y(v)}" y2="${y(v)}"></line>
    <text class="trend-text" x="${PAD.left - 8}" y="${y(v) + 4}" text-anchor="end">${escapeHtml(percentText(v))}</text>`).join('');
  const labelled = labelledDays(days.length, Math.floor(width / 140));
  const dates = labelled.map((i, k) => {
    const anchor = labelled.length === 1 ? 'middle' : k === 0 ? 'start' : k === labelled.length - 1 ? 'end' : 'middle';
    return `<text class="trend-text" x="${x(i)}" y="${HEIGHT - 6}" text-anchor="${anchor}">${escapeHtml(dayLabel(days[i].date, { month: 'short', day: 'numeric' }))}</text>`;
  }).join('');
  // A day recorded between two gaps has no line to be part of.
  const marks = lines.map((run) => (run.length === 1
    ? `<circle class="trend-dot" cx="${x(run[0][0])}" cy="${y(run[0][1])}" r="4"></circle>`
    : `<path class="trend-line" d="M${run.map(([i, v]) => `${x(i).toFixed(1)},${y(v).toFixed(1)}`).join('L')}"></path>`)).join('');
  const changes = days.map((d, i) => (view.marked?.(d)
    ? `<line class="trend-mark" x1="${x(i)}" x2="${x(i)}" y1="${PAD.top}" y2="${bottom}"></line>` : '')).join('');
  const last = points.at(-1);
  const end = last ? `
    <circle class="trend-dot" cx="${x(last[0])}" cy="${y(last[1])}" r="4"></circle>
    <text class="trend-end" x="${x(last[0]) + 8}" y="${y(last[1]) + 4}">${escapeHtml(percentText(last[1]))}</text>` : '';

  plot.innerHTML = `
    <svg width="${width}" height="${HEIGHT}" viewBox="0 0 ${width} ${HEIGHT}" aria-hidden="true">
      ${grid}${dates}${changes}${marks}${end}
      <line class="trend-cross" y1="${PAD.top}" y2="${bottom}" hidden></line>
      <circle class="trend-dot trend-hover" r="5" hidden></circle>
    </svg>
    <div class="trend-tip" role="status" hidden></div>`;

  const cross = plot.querySelector('.trend-cross');
  const dot = plot.querySelector('.trend-hover');
  const tip = plot.querySelector('.trend-tip');
  let shown = -1;
  const hide = () => {
    shown = -1;
    for (const el of [cross, dot]) el.setAttribute('hidden', '');
    tip.hidden = true;
  };
  const show = (i) => {
    if (i === shown) return;
    shown = i;
    const { date } = days[i];
    const value = view.value(days[i]);
    cross.setAttribute('x1', x(i));
    cross.setAttribute('x2', x(i));
    cross.removeAttribute('hidden');
    if (value === null) {
      dot.setAttribute('hidden', '');
    } else {
      dot.setAttribute('cx', x(i));
      dot.setAttribute('cy', y(value));
      dot.removeAttribute('hidden');
    }
    tip.innerHTML = `<div class="vox-color-text-2">${escapeHtml(dayLabel(date))}</div>${value === null ? '' : `<strong>${escapeHtml(percentText(value))}</strong>`}${view.detail(days[i]).map((line) => `<div>${escapeHtml(line)}</div>`).join('')}`;
    tip.hidden = false;
    // Beside the crosshair, on whichever side has room.
    const left = x(i) + 12 + tip.offsetWidth > width ? x(i) - 12 - tip.offsetWidth : x(i) + 12;
    tip.style.left = `${Math.max(0, left)}px`;
  };
  const nearest = (event) => {
    const at = event.clientX - plot.getBoundingClientRect().left;
    const i = Math.round(((at - PAD.left) / (right - PAD.left)) * (days.length - 1));
    return Math.min(days.length - 1, Math.max(0, i || 0));
  };
  plot.onpointermove = (event) => show(nearest(event));
  plot.onpointerdown = plot.onpointermove;
  plot.onpointerleave = hide;
  plot.onblur = hide;
  plot.onfocus = () => { if (shown < 0) show(days.length - 1); };
  plot.onkeydown = (event) => {
    const from = shown < 0 ? days.length - 1 : shown;
    const to = { ArrowLeft: from - 1, ArrowRight: from + 1, Home: 0, End: days.length - 1 }[event.key];
    if (event.key === 'Escape') hide();
    if (to === undefined) return;
    event.preventDefault();
    show(Math.min(days.length - 1, Math.max(0, to)));
  };
}

// How the policy trend reads its days.
const policyView = {
  value: (d) => percentMatching(d.counts),
  detail: (d) => {
    const labels = stateLabels();
    if (!d.counts) return [t('Not recorded')];
    const lines = STATES.filter((state) => d.counts[state] > 0).map((state) => `${labels[state]}: ${formatNumber(d.counts[state])}`);
    return lines.length > 0 ? lines : [t('No nodes')];
  },
};

// The table is newest first, as the line's end is what is read first.
function benchmarkTableHTML(days) {
  const rows = days.toReversed().map((d) => `
    <tr><th scope="row">${escapeHtml(dayLabel(d.date))}</th><td>${d.percent === null ? '—' : percentText(d.percent)}</td>
      <td>${formatNumber(d.nodes)}</td><td>${formatNumber(d.passed)}</td><td>${formatNumber(d.failed)}</td>
      <td>${escapeHtml((d.content || []).join(', '))}</td></tr>`).join('');
  return `
    <div class="vox-table-wrap trend-table">
      <table class="vox-table vox-table--striped">
        <thead><tr><th scope="col">${t('Day')}</th><th scope="col">${t('Rules passed')}</th><th scope="col">${t('Nodes scanned')}</th>
          <th scope="col">${t('Passes')}</th><th scope="col">${t('Failures')}</th><th scope="col">${t('Content changed to')}</th></tr></thead>
        <tbody>${rows}</tbody>
      </table>
    </div>`;
}

const benchmarkView = {
  value: (d) => d.percent,
  marked: (d) => (d.content || []).length > 0,
  detail: (d) => {
    const lines = [t('Nodes scanned: {count}', { count: formatNumber(d.nodes) }), t('Failures: {count}', { count: formatNumber(d.failed) })];
    if (d.content?.length) lines.push(t('Content changed to {version}', { version: d.content.join(', ') }));
    return lines;
  },
};

let observer;

function render(el, days, view, { summary, notes, table }) {
  // Time runs left to right in every language, as in any chart.
  el.innerHTML = `
    <div class="trend-plot" dir="ltr" tabindex="0" role="group" aria-label="${escapeHtml(summary)}"></div>
    <p class="vox-ts-sm vox-color-text-2 vox-m-top-sm">${escapeHtml(notes.join(' '))}</p>
    <vox-disclosure summary="${escapeHtml(t('Show as a table'))}">${table}</vox-disclosure>`;
  const plot = el.querySelector('.trend-plot');
  let drawn = 0;
  observer = new ResizeObserver(() => {
    if (plot.clientWidth === drawn) return;
    drawn = plot.clientWidth;
    draw(plot, days, view);
  });
  observer.observe(plot);
}

/** Draws the policy trend response into el, and again whenever el is resized. */
export function renderTrend(el, trend) {
  observer?.disconnect();
  if (trend.days.length === 0) {
    el.innerHTML = `<p class="vox-color-text-2">${t('No day has been recorded yet. The first is recorded within a few minutes of the console starting.')}</p>`;
    return;
  }
  const notes = [trend.since === trend.today
    ? t('The history starts today, and grows by a day at a time. Earlier days cannot be worked out.')
    : t('The history starts on {date}. A break in the line is a day that was not recorded.', { date: dayLabel(trend.since) })];
  if (trend.group) notes.push(t('Past days show the nodes that are in the group now.'));
  const latest = runs(trend.days).at(-1)?.at(-1);
  const summary = latest
    ? t('{percent} of nodes matched their code on {date}. Use the arrow keys to read each day.', { percent: percentText(latest[1]), date: dayLabel(trend.days[latest[0]].date) })
    : t('No nodes');
  render(el, trend.days, policyView, { summary, notes, table: tableHTML(trend.days) });
}

/** Draws a benchmark's trend response into el. */
export function renderBenchmarkTrend(el, trend) {
  observer?.disconnect();
  if (trend.days.length === 0) {
    el.innerHTML = `<p class="vox-color-text-2">${t('No scan has finished in this period.')}</p>`;
    return;
  }
  const days = trend.days.map((d) => ({ ...d, date: d.day }));
  const notes = [t('Each day counts the last scan of every node, up to 35 days old, without regard to exceptions.')];
  if (days.some(benchmarkView.marked)) notes.push(t('A dashed line is a day on which nodes were first scanned with other content, whose rules can differ.'));
  if (trend.group) notes.push(t('Past days show the nodes that are in the group now.'));
  const latest = runs(days, benchmarkView.value).at(-1)?.at(-1);
  const summary = latest
    ? t('{percent} of rules passed on {date}. Use the arrow keys to read each day.', { percent: percentText(latest[1]), date: dayLabel(days[latest[0]].date) })
    : t('No nodes');
  render(el, days, benchmarkView, { summary, notes, table: benchmarkTableHTML(days) });
}
