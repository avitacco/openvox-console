// The match rule editor on a node group's page: blocks of conditions,
// inside one another, moved with buttons so that everything can be done
// from the keyboard. rule-tree.js holds the rule itself.
import { sendJSON, escapeHtml, focusControl, t, tn } from './app.js';
import { fromRule, isBlock, locate, move, newBlock, newCondition, problems, remove, toRule } from './rule-tree.js';

const OPERATORS = ['=', '!=', '~', '>', '<', '>=', '<='];

const matchNames = () => ({
  all: t('all of these'),
  any: t('any of these'),
  notall: t('not all of these'),
  none: t('none of these'),
});

function operatorHelp(operator) {
  if (operator === '~') return t('Regular expression (RE2 syntax), found anywhere in the value unless anchored with ^ or $.');
  if (['>', '<', '>=', '<='].includes(operator)) return t('Compared as numbers.');
  if (operator === '!=') return t('Also holds for a node without this fact.');
  return '';
}

const alertHtml = (message, variant = 'danger') => `<vox-alert variant="${variant}">${escapeHtml(message)}</vox-alert>`;

// createRuleEditor draws the editor into the elements of the group page's
// matching section. draft() is the rest of the group as it stands on the
// page, for previewing.
export function createRuleEditor({ builderEl, jsonEl, jsonToggle, errorEl, previewButton, previewEl, announceEl, draft }) {
  let root = newBlock();

  const blockName = (numbers) => (numbers.length === 0 ? t('the whole rule') : t('block {number}', { number: numbers.join('.') }));

  function optionsHtml(choices) {
    return choices.map(([value, label]) => `<option value="${escapeHtml(value)}">${escapeHtml(label)}</option>`).join('');
  }

  function buttonsHtml(name) {
    const button = (action, label, variant = 'alt') =>
      `<vox-button size="sm" variant="${variant}" data-act="${action}"><span>${escapeHtml(label)}<span class="vox-sr-only"> ${escapeHtml(name)}</span></span></vox-button>`;
    return `<div class="rule-buttons">${button('up', t('Move up'))}${button('down', t('Move down'))}${button('remove', t('Remove'), 'danger')}</div>`;
  }

  function conditionHtml(item) {
    return `
      <li class="rule-item rule-condition" data-item="${item.id}">
        <vox-input class="rule-fact-path" label="${escapeHtml(t('Fact path'))}" placeholder="os.family"></vox-input>
        <div class="rule-condition-row">
          <vox-select class="rule-operator" label="${escapeHtml(t('Operator'))}">${optionsHtml(OPERATORS.map((op) => [op, op === '~' ? t('~ (regex)') : op]))}</vox-select>
          <vox-input class="rule-value" label="${escapeHtml(t('Value'))}"></vox-input>
        </div>
        <p class="rule-help vox-ts-sm vox-color-text-2" data-help></p>
        <div data-item-error></div>
        ${buttonsHtml(item.fact || t('condition'))}
      </li>`;
  }

  function blockHtml(item, numbers) {
    const isRoot = item === root;
    let block = 0;
    const items = item.items.map((c) => (isBlock(c) ? blockHtml(c, [...numbers, ++block]) : conditionHtml(c))).join('');
    const label = isRoot ? t('A node must satisfy') : t('Block {number}: a node must satisfy', { number: numbers.join('.') });
    const body = `
      <vox-select class="rule-match" label="${escapeHtml(label)}">${optionsHtml(Object.entries(matchNames()))}</vox-select>
      <div data-item-error></div>
      <ul class="rule-items">${items}</ul>
      <div class="rule-buttons">
        <vox-button size="sm" data-act="add-condition"><span>${escapeHtml(t('Add condition'))}<span class="vox-sr-only"> ${escapeHtml(blockName(numbers))}</span></span></vox-button>
        <vox-button size="sm" data-act="add-block"><span>${escapeHtml(t('Add block'))}<span class="vox-sr-only"> ${escapeHtml(blockName(numbers))}</span></span></vox-button>
      </div>`;
    if (isRoot) return `<div data-item="${item.id}">${body}</div>`;
    return `<li class="rule-item rule-block" data-item="${item.id}" role="group" aria-label="${escapeHtml(blockName(numbers))}">${body}${buttonsHtml(blockName(numbers))}</li>`;
  }

  const itemEl = (id) => builderEl.querySelector(`[data-item="${id}"]`);
  // The part of an item's own markup, not of an item inside it.
  const own = (el, selector) => [...el.querySelectorAll(selector)].find((found) => found.closest('[data-item]') === el);

  function render() {
    builderEl.innerHTML = blockHtml(root, []);
    const wire = (item) => {
      const el = itemEl(item.id);
      if (isBlock(item)) {
        const match = own(el, '.rule-match');
        match.value = item.match;
        match.addEventListener('change', () => {
          item.match = match.value;
          changed();
        });
        item.items.forEach(wire);
        return;
      }
      const [fact, operator, value, help] = ['.rule-fact-path', '.rule-operator', '.rule-value', '[data-help]'].map((s) => own(el, s));
      fact.value = item.fact;
      operator.value = item.operator;
      value.value = item.value;
      help.textContent = operatorHelp(item.operator);
      fact.addEventListener('input', () => {
        item.fact = fact.value;
        changed();
      });
      value.addEventListener('input', () => {
        item.value = value.value;
        changed();
      });
      operator.addEventListener('change', () => {
        item.operator = operator.value;
        help.textContent = operatorHelp(item.operator);
        changed();
      });
    };
    wire(root);
  }

  // A shown preview is of the rule before this change.
  function changed() {
    previewEl.innerHTML = '';
  }

  function focusOn(id, selector) {
    const el = itemEl(id);
    const target = el && own(el, selector);
    if (!target) return;
    focusControl(target);
  }

  // Says where an item now is, for someone who cannot see it move.
  function announcePlace(id) {
    const { parent, index, numbers } = locate(root, id);
    announceEl.textContent = t('Now {position} of {total} in {block}, {match}.', {
      position: index + 1,
      total: parent.items.length,
      block: blockName(numbers),
      match: matchNames()[parent.match],
    });
  }

  builderEl.addEventListener('click', (event) => {
    const button = event.target.closest('[data-act]');
    if (!button) return;
    const id = Number(button.closest('[data-item]').dataset.item);
    const { act } = button.dataset;
    if (act === 'up' || act === 'down') {
      if (move(root, id, act)) {
        render();
        announcePlace(id);
        focusOn(id, `[data-act="${act}"]`);
        changed();
      } else {
        announceEl.textContent = act === 'up' ? t('Already first in the rule.') : t('Already last in the rule.');
      }
      return;
    }
    changed();
    if (act === 'remove') {
      const { parent, index } = locate(root, id);
      remove(root, id);
      render();
      announceEl.textContent = t('Removed.');
      const next = parent.items[Math.min(index, parent.items.length - 1)];
      if (next) focusOn(next.id, '[data-act="remove"]');
      else focusOn(parent.id, '[data-act="add-condition"]');
      return;
    }
    const block = id === root.id ? root : locate(root, id).parent.items[locate(root, id).index];
    const added = act === 'add-block' ? newBlock('any', [newCondition()]) : newCondition();
    block.items.push(added);
    render();
    announcePlace(added.id);
    focusOn(isBlock(added) ? added.items[0].id : added.id, '.rule-fact-path');
  });

  function clearErrors() {
    errorEl.innerHTML = '';
    builderEl.querySelectorAll('[data-item-error]').forEach((el) => {
      el.innerHTML = '';
    });
  }

  function showOn(id, message) {
    const el = itemEl(id);
    if (el) own(el, '[data-item-error]').innerHTML = alertHtml(message);
    return el;
  }

  function parseJson() {
    const raw = jsonEl.value.trim();
    return raw === '' ? null : JSON.parse(raw);
  }

  function showView() {
    const json = Boolean(jsonToggle.checked);
    builderEl.style.display = json ? 'none' : '';
    jsonEl.style.display = json ? '' : 'none';
  }

  // Only the view on screen holds the rule. Going back from JSON can fail,
  // which leaves the text as it was.
  jsonToggle.addEventListener('change', async () => {
    clearErrors();
    changed();
    if (jsonToggle.checked) {
      jsonEl.value = JSON.stringify(toRule(root), null, 2);
      showView();
      return;
    }
    try {
      root = fromRule(parseJson());
    } catch (err) {
      errorEl.innerHTML = alertHtml(
        err instanceof SyntaxError ? t('Invalid JSON: {error}', { error: err.message }) : t('This is not a match rule: use all, any, not and conditions.'),
      );
      // Once the checkbox has drawn itself unticked: set any sooner, it
      // sees no change to draw, and the next click does the wrong thing.
      await jsonToggle.updateComplete;
      jsonToggle.checked = true;
      return;
    }
    render();
    showView();
  });

  // The rule as the API takes it, or undefined after showing what is wrong.
  function collect() {
    clearErrors();
    if (jsonToggle.checked) {
      try {
        const rule = parseJson();
        // A flat list, as the API used to have it, is still understood.
        return Array.isArray(rule) ? toRule(fromRule(rule)) : rule;
      } catch (err) {
        errorEl.innerHTML = alertHtml(t('Invalid JSON: {error}', { error: err.message }));
        return undefined;
      }
    }
    const found = problems(root);
    if (found.size === 0) return toRule(root);
    const messages = {
      empty: t('This block is empty. Add a condition or remove it.'),
      fact: t('A fact path is required.'),
      quotes: t('The quotes in this path do not match. Write a name with dots in it like this: trusted.extensions."1.3.6.1.4.1.34380.1.1.13"'),
    };
    for (const [id, problem] of found) showOn(id, messages[problem]);
    itemEl([...found.keys()][0]).scrollIntoView({ behavior: 'smooth', block: 'center' });
    return undefined;
  }

  // Shows the server's refusal beside the part it names.
  function showRefusal(message) {
    const at = message.indexOf(': ');
    const parts = new Map();
    toRule(root, parts);
    const id = jsonToggle.checked ? undefined : parts.get(message.slice(0, at));
    const reason = message.slice(at + 2);
    const el = id !== undefined && showOn(id, reason.charAt(0).toUpperCase() + reason.slice(1));
    if (!el) errorEl.innerHTML = alertHtml(message);
    (el || errorEl).scrollIntoView({ behavior: 'smooth', block: 'center' });
  }

  async function preview() {
    changed();
    const ruleTree = collect();
    if (ruleTree === undefined) return;
    previewButton.disabled = true;
    try {
      const { nodes, certnames } = await sendJSON('/api/v1/groups/preview', 'POST', { ...draft(), ruleTree });
      const count = tn('{count} node would be in this group.', '{count} nodes would be in this group.', nodes);
      const names = certnames.map((c) => `<li>${escapeHtml(c)}</li>`).join('');
      const more = nodes > certnames.length ? `<p class="vox-m-bottom-none">${escapeHtml(t('The first {count} are shown.', { count: certnames.length }))}</p>` : '';
      previewEl.innerHTML = `<vox-alert variant="info"><strong>${escapeHtml(count)}</strong>${names ? `<ul>${names}</ul>` : ''}${more}</vox-alert>`;
      announceEl.textContent = count;
    } catch (err) {
      if (/^rule[.:[]/.test(err.message)) showRefusal(err.message);
      else previewEl.innerHTML = alertHtml(err.message);
    } finally {
      previewButton.disabled = false;
    }
  }
  previewButton.addEventListener('click', preview);

  render();
  return {
    set(rule) {
      root = fromRule(rule);
      render();
    },
    collect,
    clearErrors,
    showRefusal,
  };
}
