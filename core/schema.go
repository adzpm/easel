package core

import (
	"encoding/json"
	"slices"

	"github.com/adzpm/parfait/core/doc"
)

// DocumentSchema returns the JSON Schema of parfait documents, with the
// properties of every registered kind. schema/document.schema.json at the
// repository root is this output (TestSchemaIsCurrent keeps it so).
func DocumentSchema(reg *Registry) ([]byte, error) {
	var kinds []string
	var rules []any
	for _, k := range reg.Kinds() {
		kinds = append(kinds, k.Name)
		props := map[string]any{}
		for _, p := range k.Props {
			props[p.Name] = propSchema(p)
		}
		then := map[string]any{
			"properties": map[string]any{
				"props": map[string]any{"type": "object", "properties": props, "additionalProperties": false},
			},
		}
		switch {
		case k.Owns:
			// Its children are its parts: the kinds that name it as their parent.
			var parts []string
			for _, pk := range reg.Kinds() {
				if slices.Contains(pk.Parents, k.Name) {
					parts = append(parts, pk.Name)
				}
			}
			then["properties"].(map[string]any)["children"] = map[string]any{"minItems": 1,
				"items": map[string]any{"properties": map[string]any{"kind": map[string]any{"enum": parts}}}}
		case !k.Container:
			then["properties"].(map[string]any)["children"] = map[string]any{"maxItems": 0}
		}
		if k.Name == "instance" {
			then["required"] = []string{"props"}
			then["properties"].(map[string]any)["props"].(map[string]any)["required"] = []string{"component"}
		}
		rules = append(rules, map[string]any{
			"if":   map[string]any{"properties": map[string]any{"kind": map[string]any{"const": k.Name}}},
			"then": then,
		})
	}
	id := map[string]any{"type": "string", "pattern": `^[A-Za-z][A-Za-z0-9_-]{0,63}$`}
	keys := map[string]any{"type": "array", "items": map[string]any{"$ref": "#/$defs/binding"}}
	s := map[string]any{
		"$schema":     "https://json-schema.org/draft/2020-12/schema",
		"$id":         "https://github.com/adzpm/parfait/schema/document.schema.json",
		"title":       "parfait document",
		"description": "A project of terminal UI screens and reusable components, designed in parfait.",
		"type":        "object",
		"required":    []string{"format", "version", "name", "screens"},
		"properties": map[string]any{
			"format":  map[string]any{"const": doc.Format},
			"version": map[string]any{"type": "integer", "minimum": 1, "maximum": doc.Version},
			"name":    map[string]any{"type": "string"},
			"module":  map[string]any{"type": "string", "description": "Go module path of the export; defaults to the name."},
			"keys":    keys,
			"screens": map[string]any{"type": "array", "minItems": 1, "items": map[string]any{
				"type":                 "object",
				"required":             []string{"id", "name", "root"},
				"additionalProperties": false,
				"properties": map[string]any{
					"id":       id,
					"name":     map[string]any{"type": "string"},
					"root":     map[string]any{"$ref": "#/$defs/node"},
					"overlays": map[string]any{"type": "array", "items": map[string]any{"$ref": "#/$defs/node"}},
					"keys":     keys,
					"focus": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
						"description": "Focus order: paths of widgets (instance IDs, then the widget's ID, joined by /)."},
				},
			}},
			"components": map[string]any{"type": "array", "items": map[string]any{
				"type":                 "object",
				"required":             []string{"id", "name", "root"},
				"additionalProperties": false,
				"properties": map[string]any{
					"id":   id,
					"name": map[string]any{"type": "string"},
					"root": map[string]any{"$ref": "#/$defs/node"},
				},
			}},
		},
		"additionalProperties": false,
		"$defs": map[string]any{
			"binding": map[string]any{
				"description":          "A key binding (keys), or on a screen an event binding (event): what runs the action.",
				"type":                 "object",
				"required":             []string{"id", "action"},
				"oneOf":                []any{map[string]any{"required": []string{"keys"}}, map[string]any{"required": []string{"event"}}},
				"additionalProperties": false,
				"properties": map[string]any{
					"id":   id,
					"name": map[string]any{"type": "string"},
					"keys": map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "string", "minLength": 1}},
					"event": map[string]any{
						"type":                 "object",
						"required":             []string{"path", "name"},
						"additionalProperties": false,
						"properties": map[string]any{
							"path": map[string]any{"type": "string", "minLength": 1, "description": "The widget, or the block with motion: the IDs of the instances that lead to it, then its own, joined by /."},
							"name": map[string]any{"type": "string", "minLength": 1, "description": "The event, one of the widget kind's events, or \"" + doc.EventRest + "\" for a block with motion."},
							"at": map[string]any{"enum": []string{doc.RestHome, doc.RestAway},
								"description": "Where a block's spring came to rest: at its designed value, or away from it; anywhere when left out. Version 5 on: a document of an earlier version that has it is refused."},
						},
					},
					"help":   map[string]any{"type": "string"},
					"action": map[string]any{"enum": doc.Actions},
					"target": map[string]any{"type": "string", "description": "The screen of the screen action, the overlay root of the overlay action, the widget path of the widget action, the path of the block the animate action moves."},
					"verb":   map[string]any{"type": "string", "minLength": 1, "description": "What the widget action tells its widget to do, one of the widget kind's verbs; how the animate action moves the block (to, back, toggle)."},
					"value":  map[string]any{"type": "integer", "minimum": -MaxTerminal, "maximum": MaxTerminal, "description": "The number a verb takes: the cells the animate action moves to, the percent of a progress verb. Version 5 on: a document of an earlier version that has it is refused."},
				},
			},
			"motion": map[string]any{
				"description":          "A spring that moves one number of the block, in cells (github.com/charmbracelet/harmonica). Version 5 on: a document of an earlier version that has it is refused.",
				"type":                 "object",
				"required":             []string{"prop", "frequency", "damping"},
				"additionalProperties": false,
				"properties": map[string]any{
					"prop":      map[string]any{"enum": []string{doc.MoveX, doc.MoveY, doc.MoveWidth, doc.MoveHeight}, "description": "What moves: the offset across or down, or the fixed width or height."},
					"value":     map[string]any{"type": "integer", "minimum": -MaxTerminal, "maximum": MaxTerminal, "description": "The designed offset of x and y."},
					"from":      map[string]any{"type": "integer", "minimum": -MaxTerminal, "maximum": MaxTerminal, "description": "Where the block appears from each time its screen or overlay shows."},
					"frequency": map[string]any{"type": "number", "minimum": MinFrequency, "maximum": MaxFrequency, "description": "The spring's angular frequency: how fast it moves."},
					"damping":   map[string]any{"type": "number", "minimum": MinDamping, "maximum": MaxDamping, "description": "The spring's damping ratio: below 1 it overshoots."},
				},
			},
			"node": map[string]any{
				"type":                 "object",
				"required":             []string{"id", "kind"},
				"additionalProperties": false,
				"properties": map[string]any{
					"id":       id,
					"kind":     map[string]any{"enum": kinds},
					"name":     map[string]any{"type": "string"},
					"props":    map[string]any{"type": "object"},
					"children": map[string]any{"type": "array", "items": map[string]any{"$ref": "#/$defs/node"}},
					"motion":   map[string]any{"$ref": "#/$defs/motion"},
				},
				"allOf": rules,
			},
		},
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func propSchema(p PropSpec) map[string]any {
	s := map[string]any{"title": p.Label}
	if p.Help != "" {
		s["description"] = p.Help
	}
	ints := func() map[string]any {
		m := map[string]any{"type": "integer"}
		if p.Min != nil {
			m["minimum"] = *p.Min
		}
		if p.Max != nil {
			m["maximum"] = *p.Max
		}
		return m
	}
	switch p.Type {
	case TypeString, TypeText, TypeComponent:
		s["type"] = "string"
	case TypeInt:
		for k, v := range ints() {
			s[k] = v
		}
	case TypeBool:
		s["type"] = "boolean"
	case TypeEnum:
		var vals []string
		for _, o := range p.Options {
			vals = append(vals, o.Value)
		}
		s["enum"] = vals
	case TypeColor:
		s["type"] = "string"
		s["pattern"] = `^(|#[0-9a-fA-F]{6}|#[0-9a-fA-F]{3}|[0-9]{1,3})$`
	case TypeSides:
		s["type"] = "array"
		s["items"] = ints()
		s["minItems"], s["maxItems"] = 4, 4
	case TypeEdges:
		s["type"] = "array"
		s["items"] = map[string]any{"type": "boolean"}
		s["minItems"], s["maxItems"] = 4, 4
	case TypeList:
		fields := map[string]any{}
		for _, f := range p.Fields {
			fields[f.Name] = propSchema(f)
		}
		s["type"] = "array"
		s["items"] = map[string]any{"type": "object", "properties": fields, "additionalProperties": false}
		if p.Follows != "" {
			// A value for each item of the followed list, by its id.
			s["description"] = "One text per item of " + p.Follows + ", by the item's id."
			s["items"] = map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string", "maxLength": maxCell}}
		}
		if p.MaxItems > 0 {
			s["maxItems"] = p.MaxItems
		}
	case TypeSize:
		s["type"] = "object"
		s["required"] = []string{"mode"}
		s["additionalProperties"] = false
		s["properties"] = map[string]any{
			"mode":  map[string]any{"enum": []string{Hug, Fixed, Fill}},
			"value": ints(),
		}
	}
	return s
}
