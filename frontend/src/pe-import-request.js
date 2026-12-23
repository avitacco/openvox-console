// What the import page sends, apart from the page so it can be tested.

// The export goes as the text of the file: parsed and written again, a
// large number in it would come out as another one.
export function importBody(exportText, choices, confirmation = {}) {
  const rest = JSON.stringify({ choices, ...confirmation });
  return `{"export":${exportText},${rest.slice(1)}`;
}

// choices with one about a group changed. undefined takes a choice back,
// and a group with none left is not mentioned.
export function withChoice(choices, id, change) {
  const choice = Object.fromEntries(Object.entries({ ...choices.groups?.[id], ...change }).filter(([, value]) => value !== undefined));
  const groups = { ...choices.groups };
  delete groups[id];
  if (Object.keys(choice).length > 0) groups[id] = choice;
  return { ...choices, groups };
}
