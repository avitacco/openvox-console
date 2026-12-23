import test from 'node:test';
import assert from 'node:assert/strict';
import { AGENT_SPECIFIED, OTHER_ENVIRONMENT, choiceFor, nameFor, classEnvironment } from './environment-choice.js';

const known = ['production', 'staging'];

function roundTrip(name) {
  const { selected, typed } = choiceFor(name, known);
  return nameFor(selected, typed);
}

test('every kind of stored environment round-trips through the dropdown', () => {
  for (const name of ['', 'production', AGENT_SPECIFIED, 'feature_x']) {
    assert.equal(roundTrip(name), name);
  }
});

test('agent-specified selects its own option, even when the server lists nothing', () => {
  assert.deepEqual(choiceFor(AGENT_SPECIFIED, known), { selected: AGENT_SPECIFIED, typed: '' });
  assert.deepEqual(choiceFor(AGENT_SPECIFIED, []), { selected: AGENT_SPECIFIED, typed: '' });
});

test('a name the server does not list is Other with the name typed', () => {
  assert.deepEqual(choiceFor('feature_x', known), { selected: OTHER_ENVIRONMENT, typed: 'feature_x' });
});

test('typing agent-specified under Other saves the same value as choosing it', () => {
  assert.equal(nameFor(OTHER_ENVIRONMENT, '  agent-specified '), AGENT_SPECIFIED);
  // and on reload it shows as the option, not as Other
  assert.equal(choiceFor(nameFor(OTHER_ENVIRONMENT, 'agent-specified'), known).selected, AGENT_SPECIFIED);
});

test('classes are looked up in the inherited environment for agent-specified', () => {
  assert.equal(classEnvironment(AGENT_SPECIFIED, 'staging'), 'staging');
  assert.equal(classEnvironment(AGENT_SPECIFIED, ''), 'production');
  assert.equal(classEnvironment('canary', 'staging'), 'canary');
  assert.equal(classEnvironment('', 'staging'), 'staging');
  assert.equal(classEnvironment('', ''), 'production');
});

test('the value for Other survives being written into the page', () => {
  assert.match(OTHER_ENVIRONMENT, /^[\x21-\x7e]+$/);
  assert.doesNotMatch(OTHER_ENVIRONMENT, /^\w+$/, 'could be an environment name');
});
