package figma

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/OneXeor-Dev/plumb/internal/canon"
)

// Variables maps a Figma variable name to its canonical value. The REST API
// gives a bound property only the variable's id; the name comes from a file
// the caller saves, e.g. the Figma MCP server's get_variable_defs output:
//
//	{"Surface/Raised": "#F4F6F8", "spacing/sm": "8"}
type Variables map[string]string

// LoadVariables reads a JSON object of name -> value. Colours are #RRGGBB or
// #RRGGBBAA, numbers are plain; other values (text styles, effects) are
// ignored.
func LoadVariables(path string) (Variables, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	if err := json.Unmarshal(src, &raw); err != nil {
		return nil, fmt.Errorf("figma: variables file %s: %v", path, err)
	}
	vars := Variables{}
	for name, v := range raw {
		if c, ok := variableValue(v); ok {
			vars[name] = c
		}
	}
	return vars, nil
}

func variableValue(v any) (string, bool) {
	switch x := v.(type) {
	case float64:
		return canon.Num(x), true
	case string:
		s := strings.TrimSpace(x)
		if strings.HasPrefix(s, "#") {
			return figmaHex(s)
		}
		if n, ok := canon.ParseNumber(s); ok {
			return canon.Num(n), true
		}
	}
	return "", false
}

// figmaHex reads a Figma colour: #RRGGBB or #RRGGBBAA (alpha last).
func figmaHex(s string) (string, bool) {
	h := strings.ToUpper(strings.TrimPrefix(s, "#"))
	for _, c := range h {
		if !strings.ContainsRune("0123456789ABCDEF", c) {
			return "", false
		}
	}
	switch len(h) {
	case 6:
		return "#" + h + "FF", true
	case 8:
		return "#" + h, true
	}
	return "", false
}

// Name gives a property bound to a variable the name of the one variable of
// the same kind whose value equals the property's. A property with no bound
// variable keeps no name (its value was typed in, not taken from a variable),
// and two variables with that value leave it unnamed. It returns how many
// properties were named.
func (vars Variables) Name(els []Element) int {
	byValue := map[string][]string{}
	for name, v := range vars {
		byValue[v] = append(byValue[v], name)
	}
	named := 0
	for i := range els {
		for j := range els[i].Props {
			p := &els[i].Props[j]
			if p.FigmaName != "" || p.VariableID == "" || !nameable(p.Prop) {
				continue
			}
			if names := byValue[p.Value]; len(names) == 1 {
				p.FigmaName = names[0]
				named++
			}
		}
	}
	return named
}

// nameable reports the properties a single variable sets: colours and
// lengths. Type is set by several variables at once.
func nameable(prop string) bool {
	switch prop {
	case "fill", "stroke", "gap", "radius", "padding_top", "padding_right", "padding_bottom", "padding_left":
		return true
	}
	return false
}
