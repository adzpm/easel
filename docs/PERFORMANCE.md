# Large designs

The editor stays quick on designs of thousands of blocks: the document is a plain object (an edit replaces it, instead of the framework tracking each of its values), the core keeps the document it last checked and renders it without decoding it again, the canvas draws once the browser has shown the edit, the layer tree draws only the rows in view, and boxes travel as arrays. Measured in headless Chromium on a MacBook (one screen of blocks, `npm run perf`):

| Blocks | A key typed in a field shows | The canvas follows | Duplicate a group |
| --- | --- | --- | --- |
| 5000 | 22 ms (was 267 ms) | 177 ms | 187 ms (was 9.4 s) |
| 10000 | 40 ms (was 504 ms) | 360 ms | 344 ms (was 75 s) |
| 19500 | 64 ms (did not load in 2 minutes) | 709 ms | 1.3 s |

The limit stays at 20000 blocks. CI runs the same check with limits several times these.

**Play's frames.** While a spring moves, a step of Play moves the app's clock, runs what came due (a frame of each spring), lays the screen out and draws it, and hands the editor the frame (`perf/play.spec.ts`, the same machine):

| Screen | Steps a second | A step (median, 95th percentile) |
| --- | --- | --- |
| The forms sample, its Markdown viewer's width moved by a spring (Glamour renders its text again at each width) | 64 | 9.4 ms, 15.3 ms |
| 5000 blocks, a sidebar's width moved by a spring | 5.5 | 194 ms, 218 ms |

A frame costs what drawing the screen costs: on 5000 blocks the layout and the grid of the whole screen, every step (the core alone takes 48 ms natively, 3 to 4 times that in WebAssembly, and encoding the frame 8 ms). The spring keeps its time there too: Play catches up by time, so the block arrives when it would in the program, in fewer, larger steps. At rest, Play makes no step at all.
