// internal/rules/engine_unique.go
package rules

import (
	"fmt"
	"strings"
)

type uniqueTracker struct {
	// unique ต่อคอลัมน์: colName -> set(value)
	colSets map[string]map[string]struct{}
	// unique composite: "a|b|c" -> set(joinedKey)
	composites map[string]map[string]struct{}
	// mapping: compositeID -> []columns
	compositeCols map[string][]string
	severityCol   map[string]string // colName -> severity
	severityComp  map[string]string // compositeID -> severity
}

func newUniqueTracker(sp SheetSpec) *uniqueTracker {
	ut := &uniqueTracker{
		colSets:       map[string]map[string]struct{}{},
		composites:    map[string]map[string]struct{}{},
		compositeCols: map[string][]string{},
		severityCol:   map[string]string{},
		severityComp:  map[string]string{},
	}

	// 1) สแกนหา unique ต่อคอลัมน์
	for col, spec := range sp.Columns {
		for _, r := range spec.Rules {
			if strings.EqualFold(r.Type, "unique") {
				if _, ok := ut.colSets[col]; !ok {
					ut.colSets[col] = map[string]struct{}{}
				}
				if sev, ok := r.Raw["severity"].(string); ok && sev != "" {
					ut.severityCol[col] = sev
				}
				if r.Severity != "" {
					ut.severityCol[col] = r.Severity
				}
			}
		}
	}

	// 2) สแกนหา uniqueComposite ที่ rowRules
	for _, rr := range sp.RowRules {
		if strings.EqualFold(rr.Type, "uniqueComposite") {
			colsAny, ok := rr.Raw["columns"]
			if !ok {
				continue
			}
			cols := anyToStringSlice(colsAny)
			if len(cols) == 0 {
				continue
			}
			id := strings.Join(cols, "|") // identity
			ut.composites[id] = map[string]struct{}{}
			ut.compositeCols[id] = cols
			if sev, ok := rr.Raw["severity"].(string); ok && sev != "" {
				ut.severityComp[id] = sev
			}
			if rr.Severity != "" {
				ut.severityComp[id] = rr.Severity
			}
		}
	}
	return ut
}

func (ut *uniqueTracker) CheckRow(row map[string]any, ctx *Context) []Error {
	var out []Error

	// คอลัมน์เดี่ยว
	for col := range ut.colSets {
		key := fmt.Sprint(row[col])
		if key == "" {
			continue // ปล่อยว่างผ่าน (ถ้าต้องการให้ห้ามว่าง ให้ใช้ required ร่วม)
		}
		if _, dup := ut.colSets[col][key]; dup {
			out = append(out, Error{
				Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
				Code: "UNIQUE_DUP", Message: "duplicate value",
				Severity: orDefault(ut.severityCol[col], "error"),
			})
		} else {
			ut.colSets[col][key] = struct{}{}
		}
	}

	// composite
	for id, set := range ut.composites {
		cols := ut.compositeCols[id]
		keys := make([]string, 0, len(cols))
		for _, c := range cols {
			keys = append(keys, fmt.Sprint(row[c]))
		}
		joined := strings.Join(keys, "||")
		if _, dup := set[joined]; dup {
			out = append(out, Error{
				Sheet: ctx.SheetName, Row: ctx.RowIndex,
				Code:     "UNIQUE_COMPOSITE_DUP",
				Message:  "duplicate composite key: " + strings.Join(cols, ", "),
				Severity: orDefault(ut.severityComp[id], "error"),
			})
		} else {
			set[joined] = struct{}{}
		}
	}
	return out
}

// helpers
func orDefault(s, d string) string {
	if s != "" {
		return s
	}
	return d
}

func anyToStringSlice(v any) []string {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			out = append(out, fmt.Sprint(x))
		}
		return out
	default:
		return []string{fmt.Sprint(v)}
	}
}
