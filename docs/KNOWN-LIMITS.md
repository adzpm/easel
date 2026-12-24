# Known limits

Of motion and time:

- **Springs only.** Harmonica's projectiles (`harmonica.NewProjectile`, a point with velocity and gravity) are not designable: a block moves on a spring, on one of its offset, width or height.
- **Cursors do not blink** on the canvas or in Play (the exported program's do): a blink waits for time with a context, not `tea.Tick`, and the executor leaves it out.
- **The blocks of a viewport's content cannot move**: a viewport lays the blocks it starts with out once for its width. The viewport itself can.
- **A block whose height a spring brings to 0** draws nothing but still takes one empty line in a column: Lip Gloss joins an empty block as one line. A width brought to 0 takes no cell.
- **A progress bar's spring** is Bubbles' own (frequency 18, damping 1), not designable; a running program fills a bar from 0 to its percent as its screen first shows (Bubbles cannot show a percent without animating to it).
- **A list shorter than its title, help and "No items."** draws only its height: Bubbles v2.2.2 draws those whatever the list's height (charmbracelet/bubbles#1146), and the export and the canvas cut it to its height (`listView`). A list of an earlier design that relied on growing taller loses its last lines; a project from before version 5 says so as it opens.
- **Only springs and progress bars stop on a screen not shown.** Spinners, timers and stopwatches go on there, as in earlier versions: the app passes every message but frames to every screen.
- **Numbers.** A spring's positions differ in their last bits between the browser and a native program, by about 10⁻¹¹ of a cell (measured, not bounded). With a frequency or damping typed with many decimals, a single frame in flight can draw one cell differently in the editor and in the program, never at rest; nothing in the export depends on it (see [Springs in the browser and in the program](INVARIANT.md)).
- **Came to rest fires late on the slowest springs**: a spring comes to rest within a quarter of a cell of its target and slow enough not to draw another cell, so its event fires after its last visible change: 0.07 s for *Snappy*, 0.17 s for *Gentle*, up to about 2.2 s at frequency 2 and damping 0.2 over 1000 cells (1.3 s at damping 2).
- **"Move to" where a block already is** fires no came-to-rest event: nothing moved. A design that sends a block away and closes it once it rests does nothing on a second press while it is still there.
- **A block taller than its designed height** (Lip Gloss's fixed height is a least height) is drawn whole at rest and cut to its height, inside its border, while a spring moves its height; the block says so in the editor.
- **"Start again" from an event does nothing on a form that ended with no key or paste since it started**: a form with nothing to fill in completes as soon as it shows, and starting it again on its own completion (or another such form's) would start it again for ever. The program and Play both leave it ended, and the editor says so on the binding; a key binding still starts it again.
- **Two events at the same instant**, such as two timers timing out on one tick or two blocks coming to rest on one frame, run in a fixed order in Play and in either order in the exported program: when both leave the screen, or both start or stop one widget, the program can end differently from Play; parfait does not refuse such designs.
- **Large screens** draw fewer frames a second in Play (5000 blocks: about five); the springs keep their time.
- **The first visit downloads about 10 MiB**: the core (3.4 MiB) and, for the six-module sample's Markdown, the Markdown renderer (6.7 MiB). The canvas draws once the core arrives, with the Markdown shown as its source until the renderer does: measured, 0.4 s and 0.8 s on a fast connection, 9 s and 23 s at 4 Mbit/s, 23 s and 60 s at 1.5 Mbit/s. The editor works meanwhile.

Where Bubbles writes cells no style reaches, on a widget on a background (`core/behind_test.go` checks every other cell, and fails when one of these stops or another kind starts):

- **list**: `list.Model.View` pads each line of its items to the widest with an unstyled `lipgloss.NewStyle().Height(...)`;
- **text area**: it pads its lines with plain spaces;
- **file picker**: it joins its columns (permissions, size, name) with a plain space;
- **progress**: each cell of the bar is a segment of its own with a foreground only.
- **table**: it draws its rows in its own viewport (an unexported field), which pads every row of a table wider than its columns with plain spaces;
- **help**: its full view joins the key and description columns with a plain space.
- **form**: Huh draws a form with its theme's styles, pads a group's fields in its viewport with plain spaces and joins its parts with plain line breaks;
- **markdown**: Glamour writes a document's margins, its padding and what a line leaves to the wrap width as plain spaces after its own resets.

Of forms and Markdown, in Huh, Bubbles and Glamour, which parfait does not work around:

- A clipboard paste (ctrl+v) into a form's input or text goes in twice: Huh's group passes every message but a key or a terminal paste to its focused field twice (charmbracelet/huh#726). Working around it would mean reading the clipboard in parfait's code in place of the text input's own paste key. A terminal paste (the terminal's own paste, which Bubble Tea gives as one message) goes in once.
- A file picker field offers no checks: Huh clears a picker's error on every message, so no check of it holds the form (charmbracelet/huh#859, fix proposed in charmbracelet/huh#863). They come back once a Huh release has the fix.
- A text field's external editor (ctrl+e, `$EDITOR`) is off in every export (`ExternalEditor(false)`, with a comment): its text comes back through Bubble Tea's `ExecProcess`, whose message no command's return value carries, so it reaches every text field of every form on every screen, and Huh's text field takes it whether it is focused or not (charmbracelet/huh#686, fix proposed in charmbracelet/huh#687). No generated code may hand the terminal to another program: the runtime reports such a command, and the generated tests fail on it.
- Huh's file picker field draws the Bubbles picker inside it, with the same line too many when its files fill its height (the standalone picker is cut to its height; Huh's field draws its picker itself, where parfait cannot reach).
- Timing that Play cannot show: a burst of enters can move the focus past a field whose check failed (Huh moves between fields with commands; the form still refuses to complete), enter-enter in a file picker can open a directory that does not exist, and a bracketed paste holding escape sequences is decoded by Bubble Tea in a way the editor's paste is not. Play and the exported program agree for the same order of messages.
