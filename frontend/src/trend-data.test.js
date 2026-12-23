import test from 'node:test';
import assert from 'node:assert/strict';
import { percentMatching, roundPercent, runs, axisFloor, labelledDays } from './trend-data.js';

const day = (compliant, failed) => ({ counts: { compliant, corrected: 0, pending: 0, failed, not_reporting: 0 } });

test('drift that was corrected counts as matching', () => {
  assert.equal(percentMatching({ compliant: 2, corrected: 1, pending: 0, failed: 0, not_reporting: 1 }), 75);
});

test('a day not recorded, or with no nodes, has no percentage', () => {
  assert.equal(percentMatching(null), null);
  assert.equal(percentMatching(day(0, 0).counts), null);
});

test('one node out of step is never rounded to all of them', () => {
  assert.equal(roundPercent(99.99), 99.9);
  assert.equal(roundPercent(0.01), 0.1);
  assert.equal(roundPercent(100), 100);
  assert.equal(roundPercent(0), 0);
  assert.equal(roundPercent(66.666), 66.7);
});

test('the line breaks at a gap and is not drawn across it', () => {
  assert.deepEqual(runs([day(1, 0), day(1, 1), { counts: null }, day(0, 1), day(0, 0), day(1, 0)]), [
    [[0, 100], [1, 50]],
    [[3, 0]],
    [[5, 100]],
  ]);
  assert.deepEqual(runs([{ counts: null }]), []);
});

test('a benchmark day brings its own percentage', () => {
  assert.deepEqual(runs([{ percent: 80 }, { percent: null }, { percent: 0 }], (d) => d.percent), [[[0, 80]], [[2, 0]]]);
});

test('the axis starts at a round ten below the lowest value', () => {
  assert.equal(axisFloor([[0, 100]]), 90);
  assert.equal(axisFloor([[0, 95], [1, 83.4]]), 80);
  assert.equal(axisFloor([[0, 80]]), 70);
  assert.equal(axisFloor([[0, 0]]), 0);
  assert.equal(axisFloor([]), 90);
});

test('the first and last days are always labelled', () => {
  assert.deepEqual(labelledDays(0, 5), []);
  assert.deepEqual(labelledDays(1, 5), [0]);
  assert.deepEqual(labelledDays(3, 5), [0, 1, 2]);
  assert.deepEqual(labelledDays(90, 4), [0, 30, 59, 89]);
});
