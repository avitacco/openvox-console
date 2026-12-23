// A node group's match rule as the editor holds it, and the conversions
// to and from the API's ruleTree (add-nested-group-rules). No DOM here:
// rule-editor.js draws it.
//
// The editor works in blocks, each asking for all, any, not all or none
// of its items, where the API has all, any and a separate not. An item is
// a block or a condition. Every item has an id, for finding it again after
// the rule has been redrawn.

let lastId = 0;

export function newCondition(fact = '', operator = '=', value = '') {
  return { id: ++lastId, fact, operator, value };
}

export function newBlock(match = 'all', items = []) {
  return { id: ++lastId, match, items };
}

export const isBlock = (item) => Array.isArray(item.items);

// A fact path as typed: levels separated by dots, with double quotes round
// a level that has dots of its own, as in
// trusted.extensions."1.3.6.1.4.1.34380.1.1.13". Returns the API's fields
// for it, or null when the quotes do not work out.
export function parseFact(text) {
  const fact = text.trim();
  if (!/(^|\.)"/.test(fact)) return { factPath: fact };
  const level = /^(?:"((?:[^"\\]|\\.)*)"|([^".]+))(?:\.(?=.)|$)/;
  const path = [];
  let rest = fact;
  while (rest !== '') {
    const m = level.exec(rest);
    if (!m) return null;
    path.push(m[1] === undefined ? m[2] : m[1].replace(/\\(.)/g, '$1'));
    rest = rest.slice(m[0].length);
  }
  return path.includes('') ? null : { path };
}

export function formatFact(rule) {
  if (!rule.path) return rule.factPath ?? '';
  return rule.path.map((l) => (/[."\\]/.test(l) || l.trim() !== l ? `"${l.replace(/["\\]/g, '\\$&')}"` : l)).join('.');
}

function itemFrom(rule) {
  if (rule === null || typeof rule !== 'object' || Array.isArray(rule)) throw new Error('not a rule');
  const kinds = ['all', 'any', 'not'].filter((k) => rule[k] !== undefined);
  if (kinds.length === 0) {
    // An empty path is let in to be corrected: older versions saved them.
    if (rule.factPath === undefined && rule.path === undefined && rule.operator === undefined) throw new Error('not a rule');
    return newCondition(formatFact(rule), rule.operator ?? '=', String(rule.value ?? ''));
  }
  // The server refuses these too; here nothing may be dropped unseen.
  if (kinds.length > 1 || rule.operator !== undefined) throw new Error('more than one thing');
  const [kind] = kinds;
  if (kind !== 'not') {
    if (!Array.isArray(rule[kind])) throw new Error('not a list');
    return newBlock(kind, rule[kind].map(itemFrom));
  }
  const inner = itemFrom(rule.not);
  if (isBlock(inner) && (inner.match === 'all' || inner.match === 'any')) {
    return newBlock(inner.match === 'all' ? 'notall' : 'none', inner.items);
  }
  return newBlock('none', [inner]);
}

// The editor's root block for a ruleTree, or for the older flat list of
// conditions, all of which must hold. Throws when it is neither.
export function fromRule(rule) {
  if (rule === null || rule === undefined) return newBlock();
  const item = itemFrom(Array.isArray(rule) ? { all: rule } : rule);
  return isBlock(item) ? item : newBlock('all', [item]);
}

// The ruleTree for a root block: null when it is empty. parts, when given,
// is filled with where each item went, as the server names it in a
// refusal ("rule.all[1].not"), against the item's id.
export function toRule(root, parts = new Map()) {
  if (root.items.length === 0) return null;
  const convert = (item, part) => {
    parts.set(part, item.id);
    if (!isBlock(item)) return { ...parseFact(item.fact), operator: item.operator, value: item.value };
    const list = (kind, at) => ({ [kind]: item.items.map((c, i) => convert(c, `${at}.${kind}[${i}]`)) });
    if (item.match === 'all' || item.match === 'any') return list(item.match, part);
    if (item.items.length === 1) return { not: convert(item.items[0], `${part}.not`) };
    parts.set(`${part}.not`, item.id);
    return { not: list(item.match === 'notall' ? 'all' : 'any', `${part}.not`) };
  };
  return convert(root, 'rule');
}

// Where an item is: the block holding it, its index there, and the block
// numbers leading to that block, which name it: [] for the root.
export function locate(root, id, numbers = []) {
  let block = 0;
  for (let i = 0; i < root.items.length; i++) {
    const item = root.items[i];
    if (isBlock(item)) block++;
    if (item.id === id) return { parent: root, index: i, numbers };
    if (isBlock(item)) {
      const found = locate(item, id, [...numbers, block]);
      if (found) return found;
    }
  }
  return null;
}

export function remove(root, id) {
  const at = locate(root, id);
  if (at) at.parent.items.splice(at.index, 1);
}

// Moves an item one place up or down as the rule reads on screen. Past a
// block it goes into it, and past the end of its own block it goes out, so
// that two buttons reach every position. False when it is already at that
// end of the rule.
export function move(root, id, direction) {
  const { parent, index } = locate(root, id);
  const item = parent.items[index];
  const up = direction === 'up';
  const neighbour = parent.items[index + (up ? -1 : 1)];
  if (!neighbour) {
    if (parent === root) return false;
    const outer = locate(root, parent.id);
    parent.items.splice(index, 1);
    outer.parent.items.splice(outer.index + (up ? 0 : 1), 0, item);
    return true;
  }
  parent.items.splice(index, 1);
  if (isBlock(neighbour)) {
    if (up) neighbour.items.push(item);
    else neighbour.items.unshift(item);
  } else {
    parent.items.splice(index + (up ? -1 : 1), 0, item);
  }
  return true;
}

// What stops the rule being saved, by item id: 'empty' for a block with
// nothing in it, 'fact' for a missing fact path and 'quotes' for one whose
// quotes do not match. The server checks everything else.
export function problems(root) {
  const found = new Map();
  const check = (item) => {
    if (isBlock(item)) {
      if (item.items.length === 0 && item !== root) found.set(item.id, 'empty');
      item.items.forEach(check);
    } else if (item.fact.trim() === '') {
      found.set(item.id, 'fact');
    } else if (!parseFact(item.fact)) {
      found.set(item.id, 'quotes');
    }
  };
  check(root);
  return found;
}
