// internal/rules/validators_ref_lookup.go
package rules

import "fmt"

// RefRule: cross-sheet อ้างอิงค่าในอีกชีตหนึ่ง
type RefRule struct{}

func (RefRule) Type() string { return "ref" }
func (RefRule) Validate(cfg map[string]any, row map[string]any, ctx *Context) []Error {
	col := cfg["column"].(string)
	sheet := fmt.Sprint(cfg["sheet"])
	refcol := fmt.Sprint(cfg["column"]) // ใน YAML เราใช้ key "column" ซ้ำ—แนะนำใช้ "refColumn"
	if r, ok := cfg["refColumn"]; ok {
		refcol = fmt.Sprint(r)
	}

	// lookup key: ใช้รูปแบบ sheet.column
	key := sheet + "." + refcol
	lp := ctx.Lookups[key]
	if lp == nil {
		// ถ้าไม่เตรียม lookup มา ให้ข้าม/หรือถือเป็น warning ก็ได้
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
			Code: "REF_LOOKUP_MISSING", Message: "lookup not available for " + key, Severity: sev(cfg, "warning")}}
	}
	val := fmt.Sprint(row[col])
	if val == "" {
		return nil
	}
	if !lp.InSet(val) {
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
			Code: "REF_NOT_FOUND", Message: "value not found in " + key, Severity: sev(cfg, "error")}}
	}
	return nil
}

// LookupRule: อ้างอิงเซ็ตค่าจาก DB/API (preloaded)
type LookupRule struct{}

func (LookupRule) Type() string { return "lookup" }
func (LookupRule) Validate(cfg map[string]any, row map[string]any, ctx *Context) []Error {
	col := cfg["column"].(string)

	source := fmt.Sprint(cfg["source"]) // "db", "api", "cache" ฯลฯ—เราให้ engine/ctx เตรียมให้แล้ว
	name := fmt.Sprint(cfg["name"])     // ระบุชื่อชุด lookup เช่น "suppliers.active.codes"

	key := source + ":" + name
	lp := ctx.Lookups[key]
	if lp == nil {
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
			Code: "LOOKUP_MISSING", Message: "lookup not available: " + key, Severity: sev(cfg, "warning")}}
	}
	val := fmt.Sprint(row[col])
	if val == "" {
		return nil
	}
	if !lp.InSet(val) {
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
			Code: "LOOKUP_NOT_FOUND", Message: "value not allowed", Severity: sev(cfg, "error")}}
	}
	return nil
}
