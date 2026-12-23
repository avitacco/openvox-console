import test from 'node:test';
import assert from 'node:assert/strict';
import { splitDuration, joinDuration, isSpent, planIsHeld, closedEffect, weekOrder } from './window-rules.js';

test('a duration is shown in the largest exact unit, and comes back the same', () => {
  assert.deepEqual(splitDuration(240), { count: 4, unit: 'hour' });
  assert.deepEqual(splitDuration(2880), { count: 2, unit: 'day' });
  assert.deepEqual(splitDuration(90), { count: 90, unit: 'minute' });
  for (const minutes of [15, 60, 90, 1440, 10080]) {
    const { count, unit } = splitDuration(minutes);
    assert.equal(joinDuration(count, unit), minutes);
  }
});

test('a one-off maintenance window that is over is spent; a blackout never is', () => {
  const once = { kind: 'maintenance', recurrence: 'once', active: false };
  assert.equal(isSpent(once), true);
  assert.equal(isSpent({ ...once, next: {} }), false);
  assert.equal(isSpent({ ...once, active: true }), false);
  assert.equal(isSpent({ ...once, kind: 'blackout' }), false);
  assert.equal(isSpent({ ...once, recurrence: 'weekly' }), false);
});

test('only a plan made wholly of no-op runs is not held', () => {
  const noop = { kind: 'run', options: { noop: true } };
  assert.equal(planIsHeld([noop, noop]), false);
  assert.equal(planIsHeld([noop, { kind: 'run' }]), true);
  assert.equal(planIsHeld([noop, { kind: 'task', taskName: 'a::b' }]), true);
});

test('named nodes are refused together, a group only when all are closed', () => {
  assert.equal(closedEffect([], 3, true), 'none');
  assert.equal(closedEffect(undefined, 3, false), 'none');
  assert.equal(closedEffect([{}], 3, true), 'refused');
  assert.equal(closedEffect([{}], 3, false), 'narrowed');
  assert.equal(closedEffect([{}, {}, {}], 3, false), 'refused');
});

test('every day appears once whatever day a week starts on', () => {
  for (const language of ['en', 'de', 'ar', 'not a language']) {
    assert.deepEqual([...weekOrder(language)].sort(), [0, 1, 2, 3, 4, 5, 6]);
  }
});
