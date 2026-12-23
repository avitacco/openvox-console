import test from 'node:test';
import assert from 'node:assert/strict';
import { compared, isLive, sampleChoice, paramLines } from './preview-lines.js';

test('progress counts every node that has a result, whatever it is', () => {
  assert.equal(compared({ total: 10, pending: 3, broken: 1 }), 7);
  assert.equal(isLive('queued') && isLive('running'), true);
  assert.equal(isLive('finished') || isLive('cancelled') || isLive('failed'), false);
});

test('a sample is offered when it is smaller, and needed past the limit', () => {
  assert.deepEqual(sampleChoice({ count: 10, sampleCount: 3, maxNodes: 2000 }), { offered: true, needed: false });
  assert.deepEqual(sampleChoice({ count: 3, sampleCount: 3, maxNodes: 2000 }), { offered: false, needed: false });
  assert.deepEqual(sampleChoice({ count: 2001, sampleCount: 40, maxNodes: 2000 }), { offered: true, needed: true });
  assert.deepEqual(sampleChoice({}), { offered: false, needed: false });
});

test('a changed parameter shows the old value, then the new one', () => {
  assert.deepEqual(paramLines({ old: 'running', new: 'stopped' }), [{ kind: '-', text: 'running' }, { kind: '+', text: 'stopped' }]);
  assert.deepEqual(paramLines({ new: true }), [{ kind: '+', text: 'true' }]);
  assert.deepEqual(paramLines({ old: false, new: 0 }), [{ kind: '-', text: 'false' }, { kind: '+', text: '0' }]);
});

test('a text and a number that look alike are told apart', () => {
  assert.deepEqual(paramLines({ old: '2', new: 2 }), [{ kind: '-', text: '"2"' }, { kind: '+', text: '2' }]);
});

test('lists are spread over lines, and a text difference is used as it came', () => {
  assert.deepEqual(paramLines({ old: ['a'] }).map((l) => l.text), ['[', '  "a"', ']']);
  assert.deepEqual(paramLines({ lines: [{ kind: '-', text: 'x' }, { kind: '~' }] }), [{ kind: '-', text: 'x' }, { kind: '~', text: '' }]);
});

test('a value that is not shown has no lines', () => {
  assert.deepEqual(paramLines({ hidden: true }), []);
  assert.deepEqual(paramLines({ large: true }), []);
});
