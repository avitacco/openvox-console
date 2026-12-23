import test from 'node:test';
import assert from 'node:assert/strict';
import { importBody, withChoice } from './pe-import-request.js';

test('the export is sent as it was written', () => {
  const body = importBody('[{"id":"a","n":12345678901234567890}]', { groups: {} }, { digest: 'd', confirm: true });
  assert.ok(body.includes('12345678901234567890'));
  assert.deepEqual(Object.keys(JSON.parse(body)), ['export', 'choices', 'digest', 'confirm']);
  assert.deepEqual(JSON.parse(importBody('[]', {})), { export: [], choices: {} });
});

test('a choice is added to the others about a group, and taken back', () => {
  const first = withChoice({ parentId: 4 }, 'a', { name: 'New' });
  const both = withChoice(first, 'a', { include: false });
  assert.deepEqual(both, { parentId: 4, groups: { a: { name: 'New', include: false } } });
  assert.deepEqual(first.groups.a, { name: 'New' });
  assert.deepEqual(withChoice(both, 'a', { name: undefined, include: undefined }), { parentId: 4, groups: {} });
});

test('a rule replaced by none is still a choice', () => {
  assert.deepEqual(withChoice({}, 'a', { rule: null }).groups, { a: { rule: null } });
});
