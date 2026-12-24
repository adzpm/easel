# The document

A design is JSON with a `format` and `version` (now 5), its screens with their key and event bindings and focus order, the app's key bindings and your components; [`schema/document.schema.json`](../schema/document.schema.json) describes it. An event binding has an `event` (`{"path": "<widget>", "name": "chosen"}`) where a key binding has `keys`. A block with motion has a `motion` (`{"prop": "width", "from": 0, "frequency": 12, "damping": 1}`; `value` is the designed offset of `x` and `y`); a binding that animates it has the action `animate`, its path as `target`, a `verb` (`to`, `back`, `toggle`) and a `value` in cells; a binding that tells a progress bar something has a `value` in percent; the came-to-rest event is `{"path": "<block>", "name": "rest", "at": "away"}` (`at` is `home`, `away` or left out). A table's `rows` follow its `columns`: each row holds a text for each column, by the column's `id`, so renaming or moving a column keeps the cells.

Older documents open as they are, migrated by the core; the editor keeps the stored text in this browser before it saves the migrated project, and says what changed.
- Version 1 (stage 1) gets the q / ctrl+c quit binding its exports had.
- Version 2 (stage 2a) changes nothing in the file, but its look changes on purpose: a container with a background now fills it across its gaps and around shorter children, where version 2 drew holes (cells in the terminal's own background). Containers without a background draw exactly as before.

- Version 3 (stage 2b) changes nothing: version 4 adds forms and Markdown blocks. A form is a node whose children are its groups, a group's children its fields (the schema says which kinds each takes).
- Version 4 (stage 3) changes nothing in the file: version 5 adds motion and the values of verbs. Its progress bars change on purpose: they draw where their spring is (`View`), so a running program fills them from 0 to their percent as their screen first shows; the canvas shows them at their percent, as before. A version 4 file that holds a field of version 5 is refused: it is not what version 4 wrote.

From version 4 on, a document with a field parfait does not know is refused, with a message to update parfait, instead of being read without it: a parfait that adds a field to the format writes a newer version, so an older one that opens the file (a tab left open across a deploy) says it is newer rather than dropping what it cannot see, and saving over it.

Every block kind, with its properties, defaults, rendering, code generation and, for widgets, its state, commands, events, key map and the package-level declarations its code needs, is one entry of the registry in `core/` (`kinds.go`, `kinds_data.go`, `kinds_bubbles.go`, `kinds_bubbles2.go`, `kinds_huh.go`, `kinds_glamour.go`); the editor builds its palette and properties panel from it. A kind that *owns* its children (a form, a group) builds its widget from them: every walk of the layout (the fields of a model, the focus order, sizes, events, backgrounds) stops at it.

## When parfait is updated

The site's files are named after their content. A page that stays open across a deploy asks for files the deploy removed (the Markdown renderer, loaded later, makes this likely): the editor then says that parfait was updated and offers a reload, with the project saved in this browser. A stale `index.html` whose scripts are gone says the same instead of a blank page.
