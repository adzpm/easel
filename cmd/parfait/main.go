// Command parfait renders and exports parfait documents from the command line:
//
//	parfait render [-screen id] [-size 80x24] design.json   print a screen as a terminal shows it
//	parfait export [-o dir] design.json                     write the Go project
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/adzpm/parfait/core"
	"github.com/adzpm/parfait/core/doc"
	"github.com/adzpm/parfait/core/markdown"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "parfait:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: parfait render|export [flags] design.json")
	}
	switch args[0] {
	case "render":
		fs := flag.NewFlagSet("render", flag.ContinueOnError)
		screen := fs.String("screen", "", "screen ID (default: the first)")
		size := fs.String("size", "80x24", "terminal size, columns x rows")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		d, err := load(fs.Arg(0))
		if err != nil {
			return err
		}
		var w, h int
		if _, err := fmt.Sscanf(*size, "%dx%d", &w, &h); err != nil {
			return fmt.Errorf("bad -size %q", *size)
		}
		id := *screen
		if id == "" {
			id = d.Screens[0].ID
		}
		r, err := core.Render(core.Builtin, d, core.RenderRequest{Screen: id, Width: w, Height: h, Renderer: renderMarkdown})
		if err != nil {
			return err
		}
		fmt.Println(r.View)
		for _, w := range r.Warnings {
			fmt.Fprintf(os.Stderr, "warning: %s: %s\n", w.ID, w.Message)
		}
		return nil
	case "export":
		fs := flag.NewFlagSet("export", flag.ContinueOnError)
		out := fs.String("o", ".", "output directory")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		d, err := load(fs.Arg(0))
		if err != nil {
			return err
		}
		ex, err := core.Generate(core.Builtin, d)
		if err != nil {
			return err
		}
		for _, f := range ex.Files {
			p := filepath.Join(*out, f.Path)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(p, []byte(f.Content), 0o644); err != nil {
				return err
			}
		}
		fmt.Printf("wrote %d files to %s\n", len(ex.Files), *out)
		return nil
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func load(path string) (*doc.Document, error) {
	if path == "" {
		return nil, errors.New("missing design.json")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return doc.Parse(b)
}

// renderMarkdown renders Markdown blocks with Glamour, as the editor's
// second WebAssembly binary does in the browser.
func renderMarkdown(r core.ExternalRequest) (string, bool) {
	if r.Module != markdown.Module {
		return "", false
	}
	return markdown.RenderArgs(r.Args), true
}
