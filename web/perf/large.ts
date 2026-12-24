// A large design for the performance checks: one screen whose root column
// holds `groups` containers of `per` text blocks each, plus the containers.
export function largeDoc(groups: number, per: number) {
  const children = [];
  let n = 0;
  for (let g = 0; g < groups; g++) {
    const kids = [];
    for (let i = 0; i < per; i++) kids.push({ id: `t${n++}`, kind: 'text', props: { text: `Item ${g}.${i}` } });
    children.push({ id: `g${g}`, kind: 'container', name: `Group ${g}`, props: { direction: g % 2 ? 'row' : 'column' }, children: kids });
  }
  return {
    format: 'parfait',
    version: 2,
    name: 'Large',
    screens: [{ id: 's_main', name: 'Main', root: { id: 'root', kind: 'container', props: { width: { mode: 'fill' }, height: { mode: 'fill' } }, children } }],
  };
}
