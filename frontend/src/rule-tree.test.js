import test from 'node:test';
import assert from 'node:assert/strict';
import { formatFact, fromRule, isBlock, locate, move, newBlock, newCondition, parseFact, problems, remove, toRule } from './rule-tree.js';

const c = (fact, value = 'x') => ({ factPath: fact, operator: '=', value });

test('rules survive being opened and saved', () => {
  const same = [
    null,
    { all: [c('a')] },
    { any: [c('a'), c('b')] },
    { all: [c('a'), { any: [c('b'), { all: [c('d')] }] }, { not: c('e') }] },
    { not: { all: [c('a'), c('b')] } },
    { not: { any: [c('a'), { not: { not: c('b') } }] } },
    { all: [{ path: ['trusted', 'extensions', '1.3.6'], operator: '~', value: '' }] },
  ];
  for (const rule of same) assert.deepEqual(toRule(fromRule(rule)), rule);
  // The same meaning, written the shorter or the usual way.
  assert.deepEqual(toRule(fromRule(c('a'))), { all: [c('a')] });
  assert.deepEqual(toRule(fromRule([c('a'), c('b')])), { all: [c('a'), c('b')] });
  assert.deepEqual(toRule(fromRule({ not: { any: [c('a')] } })), { not: c('a') });
});

test('a condition saved without a fact path opens for correcting', () => {
  const root = fromRule({ any: [{ operator: '=', value: 'x' }] });
  assert.deepEqual([...problems(root).values()], ['fact']);
});

test('what is not a rule is not guessed at', () => {
  for (const bad of ['x', 3, {}, { all: 'x' }, { all: [null] }, { all: [], any: [] }, { not: c('a'), operator: '=' }, { any: [{ al: [] }] }]) {
    assert.throws(() => fromRule(bad), JSON.stringify(bad));
  }
});

test('fact paths with dots in a level', () => {
  assert.deepEqual(parseFact(' os.family '), { factPath: 'os.family' });
  const oid = 'trusted.extensions."1.3.6.1.4.1.34380.1.1.13"';
  assert.deepEqual(parseFact(oid), { path: ['trusted', 'extensions', '1.3.6.1.4.1.34380.1.1.13'] });
  for (const path of [['trusted', 'extensions', '1.3.6'], ['a"b.c', 'd'], ['a\\', 'b.c']]) {
    assert.deepEqual(parseFact(formatFact({ path })), { path });
  }
  assert.equal(formatFact({ path: ['trusted', 'certname'] }), 'trusted.certname');
  for (const bad of ['a."b', 'a."b"c', 'a."b".', '"".a', 'a.."b"']) assert.equal(parseFact(bad), null, bad);
});

// The rule as text: a(b c) is a block holding b and c.
const text = (b) => b.items.map((i) => (isBlock(i) ? `(${text(i)})` : i.fact)).join(' ');

test('two directions reach every position', () => {
  const x = newCondition('x');
  const root = newBlock('all', [newCondition('a'), newBlock('any', [newCondition('b'), newBlock('none')]), x]);
  const seen = [text(root)];
  while (move(root, x.id, 'up')) seen.push(text(root));
  assert.deepEqual(seen, ['a (b ()) x', 'a (b () x)', 'a (b (x))', 'a (b x ())', 'a (x b ())', 'a x (b ())', 'x a (b ())']);
  const back = [text(root)];
  while (move(root, x.id, 'down')) back.push(text(root));
  assert.deepEqual(back, seen.reverse());
});

test('a block moves with what is in it, and can be removed', () => {
  const inner = newBlock('any', [newCondition('b')]);
  const root = newBlock('all', [newBlock('all', [newCondition('a')]), inner]);
  assert.deepEqual(locate(root, inner.items[0].id).numbers, [2]);
  move(root, inner.id, 'up');
  assert.equal(text(root), '(a (b))');
  assert.deepEqual(locate(root, inner.items[0].id).numbers, [1, 1]);
  remove(root, inner.id);
  assert.equal(text(root), '(a)');
});

test('refusals are placed on the item they are about', () => {
  const [a, b, d] = [newCondition('a'), newCondition('b'), newCondition('d')];
  const one = newBlock('none', [b]);
  const two = newBlock('notall', [d, newCondition('e')]);
  const parts = new Map();
  toRule(newBlock('any', [a, one, two]), parts);
  assert.equal(parts.get('rule.any[0]'), a.id);
  assert.equal(parts.get('rule.any[1].not'), b.id);
  assert.equal(parts.get('rule.any[2].not'), two.id);
  assert.equal(parts.get('rule.any[2].not.all[0]'), d.id);
});

test('what stops a save', () => {
  const [empty, quoted, block] = [newCondition(' '), newCondition('a."b'), newBlock('any')];
  assert.deepEqual([...problems(newBlock('all', [newCondition('a'), empty, quoted, block]))],
    [[empty.id, 'fact'], [quoted.id, 'quotes'], [block.id, 'empty']]);
  assert.equal(problems(newBlock()).size, 0, 'a group without a rule');
});
