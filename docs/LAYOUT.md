# The layout model

A screen is what Lip Gloss can express:

| Block | Lip Gloss |
| --- | --- |
| Container (row or column, gap, alignment) | `lipgloss.JoinHorizontal` / `JoinVertical` inside a `Style` |
| Padding, margin, border, colors, bold, italic… | `lipgloss.Style` |
| Width / height: hug, fixed, fill | `Style.Width` / `Height`, computed from `tea.WindowSizeMsg` for fill |
| Overlay | `lipgloss.NewLayer` / `NewCompositor`, placed by anchor and offset; shown or hidden by a key |
| Text input, text area, file picker | `bubbles/textinput`, `textarea`, `filepicker`: a field of the screen model |
| List, table, paginator, viewport | `bubbles/list` (items with a title and a description, filtering, pages, status bar, its own help), `table`, `paginator`, `viewport` |
| Spinner, progress, timer, stopwatch, help | `bubbles/spinner`, `progress`, `timer`, `stopwatch`, `help` |
| Background | a container with a background fills it across its gaps and around shorter children (`joinRow`, `joinColumn` in `layout.go`) |
| Key binding | a `key.Binding` field of a key map (`bubbles/key`) |
| Event binding | a check where the event happens (enter on a list, a timer's `TimeoutMsg`, a picker's `DidSelectFile`), and a handler method for your code |
| Form | `huh.Form` with its groups (`huh.NewGroup`) and fields (`huh.NewInput`, `NewText`, `NewSelect[string]`, `NewMultiSelect[string]`, `NewConfirm`, `NewNote`, `NewFilePicker`), a field of the screen model with its key map and its values |
| Markdown | `glamour.NewTermRenderer`, built for the block's width, its text rendered again only when that width changes |
| Motion | a `motion` field of the model (`motion.go`): a `harmonica.Spring` built once, position and velocity; a width or height as `Width(m.sidebarWidth.cells())`, an offset as `shiftBlock(...)`, an overlay's as `cutToScreen(...)` |
| Your components | a Go function each (`renderCard`), or a model type (`cardModel`) when it holds widgets or springs |

Fill blocks share the space their container leaves after the other blocks, so a screen adapts to the terminal: switch the preview between 80×24, 100×30, 120×40 or any size to see it.

The palette keeps Lip Gloss's blocks apart from the widgets: a *Static list* or *Static table* only draws (`lipgloss/list`, `lipgloss/table`); a *List* or *Table* under Widgets is one the user moves through.
