package core

import (
	"reflect"
	"strings"

	"charm.land/lipgloss/v2"
)

// Backgrounds inside widgets. A widget draws its view with its own styles,
// each ending with a reset: the background of the box around it stops at
// the first one, and the cells after it show the terminal's. So a widget
// that sits on a background (its own or a container's) gets that
// background in every style of its own that has none: the export sets them
// as a developer would, field by field, and the runtime applies the same
// ops. The fields are read from the real style structs, so a Bubbles
// update that adds a style cannot leave it out.

var styleType = reflect.TypeFor[lipgloss.Style]()

// behind returns the ops that put the background bg behind every style of
// a style struct S that has no background in def (its defaults). prefix is
// the Go of the struct ("s." for the s of stylesOp, fieldTok+".Styles."
// for a widget's field); skip names fields left alone (a nested struct the
// widget copies elsewhere).
func behind[S any](def S, bg, prefix string, skip ...string) []op[S] {
	if bg == "" {
		return nil
	}
	var out []op[S]
	var walk func(v reflect.Value, path string, index []int)
	walk = func(v reflect.Value, path string, index []int) {
		for i := range v.NumField() {
			f := v.Type().Field(i)
			if !f.IsExported() || (path == "" && contains(skip, f.Name)) {
				continue
			}
			idx := append(append([]int(nil), index...), i)
			name := path + f.Name
			switch {
			case f.Type == styleType:
				st := v.Field(i).Interface().(lipgloss.Style)
				if _, none := st.GetBackground().(lipgloss.NoColor); !none {
					continue
				}
				out = append(out, op[S]{
					code: prefix + name + " = " + prefix + name + ".Background(" + colorCode(bg) + ")",
					apply: func(s *S) {
						fv := reflect.ValueOf(s).Elem().FieldByIndex(idx)
						fv.Set(reflect.ValueOf(fv.Interface().(lipgloss.Style).Background(lipgloss.Color(bg))))
					},
				})
			case f.Type.Kind() == reflect.Struct:
				walk(v.Field(i), name+".", idx)
			}
		}
	}
	walk(reflect.ValueOf(def), "", nil)
	return out
}

// onField lifts ops on a struct of a widget (its Styles) to the widget;
// their code already names the field.
func onField[T, S any](ops []op[S], get func(*T) *S) []op[T] {
	out := make([]op[T], len(ops))
	for i, o := range ops {
		out[i] = op[T]{code: o.code, apply: func(t *T) { o.apply(get(t)) }}
	}
	return out
}

func contains(v []string, s string) bool {
	for _, x := range v {
		if x == s {
			return true
		}
	}
	return false
}

// behindCode joins the Go of ops on a style struct, as one statement list.
func behindCode[S any](ops []op[S]) string {
	var lines []string
	for _, o := range ops {
		lines = append(lines, o.code)
	}
	return strings.Join(lines, "\n")
}
