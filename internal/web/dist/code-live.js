import { fetchJSON, escapeHtml, t } from './app.js';

// Whether deployed code is live: shared by the deploy history, the
// repositories and the banner above both.

const GUIDE = 'https://avitacco.github.io/openvox-console/guides/deploy-code.html#when-deployed-code-is-not-live';

function guideLink() {
  return `<a href="${GUIDE}" target="_blank" rel="noopener">${escapeHtml(t('How to fix this'))}</a>`;
}

// What kept a deploy from going live, one sentence per cause. Built from
// the results rather than the server's own error text, which is English
// and names endpoints; that text is kept only where it is the
// information, such as why a connection failed.
export function liveReasons(detail) {
  if (!detail) return [];
  if (detail.notConfigured) {
    return [t('Whether it is live is not known: no Puppet server is configured ({setting}).', { setting: detail.notConfigured })];
  }
  const reasons = [];
  for (const s of detail.servers ?? []) {
    if (s.result === 'refused') reasons.push(t('{server} does not allow the console to make new code live.', { server: s.server }));
    if (s.result === 'unreachable') reasons.push(t('{server} could not be reached: {reason}', { server: s.server, reason: s.reason }));
  }
  if (detail.lookupError) {
    reasons.push(t('Other Puppet servers could not be looked up, so they were not told: {reason}', { reason: detail.lookupError }));
  }
  return reasons;
}

export function liveReasonsHTML(detail) {
  return liveReasons(detail)
    .map((reason) => `<div class="live-reason">${escapeHtml(reason)}</div>`)
    .join('');
}

// The badge of a deploy that succeeded. Worded, not only colored.
export function liveBadge(activation) {
  if (activation === 'not_live') return `<vox-badge variant="warning">${escapeHtml(t('Deployed, not live'))}</vox-badge>`;
  if (activation === 'live') return `<vox-badge variant="tip">${escapeHtml(t('Live'))}</vox-badge>`;
  return `<vox-badge variant="tip">${escapeHtml(t('Deployed'))}</vox-badge>`;
}

// What to say right after a deploy or a retry. Nothing for a deploy that
// is live or whose state is not known: the history shows those.
export function notLiveAlert(deploy) {
  if (deploy?.activation !== 'not_live') return '';
  return `
    <vox-alert variant="warning">
      <strong>${escapeHtml(t('{environment} is deployed, but not live: nodes keep getting the previous code.', { environment: deploy.environment }))}</strong>
      ${liveReasonsHTML(deploy.activationDetail)}
      ${guideLink()}
    </vox-alert>`;
}

// The banner above the tabs: what the last access check found, one alert
// per cause. Nothing when every server allows the console, when no check
// has finished, and when it cannot be read - it is a warning about
// deploys, not something to fail the page over.
export async function loadAccessBanner() {
  const banner = document.getElementById('access-banner');
  if (!banner) return;
  let access;
  try {
    access = await fetchJSON('/api/v1/code-deploys/access');
  } catch {
    return;
  }
  const causes = [];
  if (access.checkedAt) {
    if (access.notConfigured) {
      causes.push(t('Deployed code will not go live until the Puppet servers restart: the console has no Puppet server to tell about it ({setting} is not set).', { setting: access.notConfigured }));
    }
    for (const s of access.servers ?? []) {
      if (s.result === 'refused') causes.push(t('Deployed code will not go live on {server}: it does not allow the console to clear its environment cache.', { server: s.server }));
      if (s.result === 'unreachable') causes.push(t('{server} could not be reached: {reason}', { server: s.server, reason: s.reason }));
    }
    if (access.lookupError) {
      causes.push(t('Other Puppet servers could not be looked up, so they were not told: {reason}', { reason: access.lookupError }));
    }
  }
  banner.innerHTML = causes
    .map((cause) => `<vox-alert variant="warning" class="vox-m-bottom-md">${escapeHtml(cause)} ${guideLink()}</vox-alert>`)
    .join('');
}
