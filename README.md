# goLocalMermaid

A live preview window for [Mermaid](https://mermaid.js.org) diagrams, meant to
sit open on one screen while an AI coding assistant edits the diagram file on
the other.

Point it at a `.mmd` file and it serves the picture at `http://localhost:8844`.
Every time the file is saved the picture redraws, within about a third of a
second. Your zoom level and position stay where you put them, so a redraw does
not throw you back out to the whole diagram.

It is a single Go file with no dependencies outside the standard library.

## Why it exists

Asking an assistant to build a diagram means a lot of small edits in a row. The
usual ways of looking at the result all get in the way of that:

- **Pasting into a web renderer.** You have to re-paste after every edit, and
  your diagram goes to someone else's server. That rules it out entirely for
  anything describing private systems.
- **Rendering to a file.** You get a new file per run and have to keep
  reopening it, and you lose your place in a large diagram every time.
- **An editor preview pane.** Fine for small diagrams, but usually too cramped
  to read a wide one, with no real panning or zooming.

This keeps a full window open on the picture and gets out of the way. The
assistant writes to the file, you watch it change. No re-paste, no reopening,
no losing your place.

Your diagram stays on your machine. The server only listens on `localhost`, and
it only ever reads the file you name. The browser does fetch the Mermaid
library itself from a CDN, but the text of your diagram is never sent anywhere.

## Getting started

You need Go 1.16 or newer.

To install it and use it anywhere:

```sh
go install github.com/thesimpledev/goLocalMermaid@latest
goLocalMermaid my-diagram.mmd
```

`go install` always names the command after the repository. If you would
rather type something shorter, build it yourself and name the result `gomer`
(or anything else you like):

```sh
git clone https://github.com/thesimpledev/goLocalMermaid.git
cd goLocalMermaid
go build -o $(go env GOPATH)/bin/gomer .
gomer my-diagram.mmd
```

This puts the program in your Go bin directory, which is normally already on
your PATH. If `gomer` is not found afterwards, add `$(go env GOPATH)/bin` to
your PATH.

To clone it and try the included example:

```sh
git clone https://github.com/thesimpledev/goLocalMermaid.git
cd goLocalMermaid
go run mermaid-preview.go example.mmd
```

Then open `http://localhost:8844` and leave it open. `example.mmd` is there so
there is something to look at straight away — edit it and watch the picture
change. Point it at your own file the same way.

```
Usage: goLocalMermaid [-port 8844] [file.mmd]
```

With no file named it looks for `diagram.mmd` in the current directory. Use
`-port` if 8844 is taken.

## Working with an assistant

Tell the assistant to edit the file directly. Anything that writes to disk
works — Claude Code, Cursor, Aider, or you in a text editor. There is nothing
to configure and no plug-in to install; the viewer only watches the file's
modification time.

A few things that make the loop smoother:

- **Keep the window on a second screen.** The point is to see the change land
  without switching away from what you are doing.
- **Open the source panel** when you want to talk about a specific line. It
  shows the file with line numbers beside the picture, so you can tell the
  assistant "the arrow on line 94" instead of describing it.
- **A broken diagram will not blank the screen.** If an edit leaves the file
  invalid mid-stream, the last good picture stays up and the error appears in a
  red bar across the top. It clears itself on the next good save.

## Controls

| Action | How |
| --- | --- |
| Pan | Drag, or the arrow keys (hold Shift to move further) |
| Zoom | Mouse wheel, or `+` and `-` |
| Fit the window | `0`, the **Fit** button, or double-click |
| Actual size | `1`, or the **1:1** button |
| Show or hide the source | `s`, or the **Source** button |
| Save as PDF | `Ctrl+P`, or **Export → PDF** |

The wheel zooms toward the pointer, so you can push into a corner of a large
diagram without dragging it back into view first.

## The source panel

Press `s` for the diagram's text beside the picture, with line numbers, colour
for comments, labels, arrows and keywords, and a **Copy** button for the whole
file. Drag the divider to make it wider. It follows the file as it changes,
exactly as the picture does.

## Exporting

The **Export** menu writes the diagram to a file.

| Format | Good for |
| --- | --- |
| **SVG** | Web pages and documents. Stays sharp at any size, and the text can still be selected and searched. |
| **PNG** | Slide decks and chat. Clear background available. |
| **JPG** | Where a smaller file matters more than crisp edges. |
| **PDF** | Printing and sharing. Vector, so it holds up when zoomed. |

Three settings apply to all of them:

- **Colours** — Light, Neutral, Dark, or match the window. Neutral is a
  grey scheme that suits printing and documents.
- **Image size** — 1x to 4x, for PNG and JPG. Higher is sharper and bigger.
- **Clear background** — leaves the background out of SVG and PNG, for putting
  the diagram on a coloured page. JPG cannot do this and always gets a solid
  background.

PDF goes through your browser's print dialog, so choose "Save as PDF" as the
printer. That is what keeps it as vector graphics rather than a photograph of
the diagram.

Exports are drawn fresh rather than copied off the screen, with Mermaid's HTML
labels turned off so every label becomes real SVG text. That is what makes the
text survive into the exported file and stay selectable.

## Things worth knowing

- **It needs an internet connection.** The browser loads Mermaid and the ELK
  layout plug-in from `cdn.jsdelivr.net`. Only the library is fetched; your
  diagram is not uploaded. If you need it to work offline, save those two files
  next to the Go file and point the two `import` lines at them.
- **Very wide diagrams come out small on one page.** The PDF fits the whole
  diagram to a single sheet. For something long and thin, pick a larger paper
  size in the print dialog.
- **Large exports get scaled down.** PNG and JPG are capped at 12000 pixels on
  the long edge, which is a limit browsers place on drawing surfaces. Your
  chosen image size is reduced to fit if a diagram is big enough to hit it.
- **Tested in Chrome.** Other modern browsers should be fine, since nothing
  unusual is used, but Chrome is what it has been checked against.

## Licence

MIT. See [LICENSE](LICENSE).

Mermaid and the ELK layout plug-in are loaded from a CDN rather than bundled
here. Both are MIT licensed and belong to their own projects.
