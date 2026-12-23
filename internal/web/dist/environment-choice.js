// The group page's environment choice: not set, chosen by the agent,
// one the server reports, or "Other" with a typed name. Pure, so the
// mapping between what is stored and what the dropdown shows can be
// tested without a page.

// Stored on a group to leave the environment to the agent. Matches
// classifier.AgentSpecified; the hyphen means no real environment can
// have this name.
export const AGENT_SPECIFIED = 'agent-specified';

// The dropdown value for "Other...", which no environment name can be:
// the hyphens. It is put in the page as HTML, which replaces a control
// character with another, so it must not hold one.
export const OTHER_ENVIRONMENT = '-other-';

/**
 * What the dropdown shows for a stored environment name.
 * @param {string} name the group's environment, '' when not set
 * @param {string[]} known the environments the server reports
 * @returns {{selected: string, typed: string}} the dropdown value, and
 *   the text for the typed-name field (only used with Other)
 */
export function choiceFor(name, known) {
  if (name === '' || name === AGENT_SPECIFIED || known.includes(name)) {
    return { selected: name, typed: '' };
  }
  return { selected: OTHER_ENVIRONMENT, typed: name };
}

/**
 * The environment name to save for what the dropdown shows. A typed
 * `agent-specified` means the same as choosing it.
 * @param {string} selected the dropdown value
 * @param {string} typed the typed-name field
 * @returns {string}
 */
export function nameFor(selected, typed) {
  return selected === OTHER_ENVIRONMENT ? typed.trim() : selected;
}

/**
 * The environment a group's classes are looked up in: its own named
 * one, else the one it inherits, else production. agent-specified names
 * none, as on the server (classifier.EffectiveEnvironment).
 * @param {string} own
 * @param {string} inherited
 * @returns {string}
 */
export function classEnvironment(own, inherited) {
  if (own && own !== AGENT_SPECIFIED) return own;
  return inherited || 'production';
}
