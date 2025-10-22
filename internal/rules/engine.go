package rules

type Error struct {
	Sheet, Column string
	Row           int
	Code, Message string
	Severity      string
	Address       string
	Meta          map[string]any
}

type LookupProvider interface {
	// ตัวอย่าง: preload set จาก DB/ชีตอื่น
	InSet(key string) bool
}

type Context struct {
	SheetName string
	RowIndex  int
	Lookups   map[string]LookupProvider // หลายชุด lookup
	AddrFunc  func(row, col int) string
}

type Engine struct {
	reg     *Registry
	rs      *RuleSet
	lookups map[string]LookupProvider
}

func NewEngine(reg *Registry, rs *RuleSet, lookups map[string]LookupProvider) *Engine {
	return &Engine{reg: reg, rs: rs, lookups: lookups}
}

func (e *Engine) ValidateSheet(sheet string, rows []map[string]any, headers []string) []Error {
	sp, ok := e.rs.Sheets[sheet]
	if !ok {
		return nil
	}
	var out []Error

	// เตรียมโครงช่วย unique (map[string]struct{}) ต่อ column/คอมโพสิท
	uniqTrack := newUniqueTracker(sp)

	for i, row := range rows {
		ctx := &Context{SheetName: sheet, RowIndex: i + 1, Lookups: e.lookups}

		// column-level
		for colName, colSpec := range sp.Columns {
			for _, r := range colSpec.Rules {
				v := e.reg.Get(r.Type)
				if v == nil {
					continue
				}
				cfg := map[string]any{}
				for k, x := range r.Raw {
					cfg[k] = x
				}
				cfg["column"] = colName
				if r.Severity != "" {
					cfg["severity"] = r.Severity
				}
				out = append(out, v.Validate(cfg, row, ctx)...)
			}
		}
		// row-level
		for _, rr := range sp.RowRules {
			v := e.reg.Get(rr.Type)
			if v == nil {
				continue
			}
			cfg := rr.Raw
			if rr.Severity != "" {
				if cfg == nil {
					cfg = map[string]any{}
				}
				cfg["severity"] = rr.Severity
			}
			out = append(out, v.Validate(cfg, row, ctx)...)
		}

		// unique post (ถ้าทำใน-pass ก็ได้)
		out = append(out, uniqTrack.CheckRow(row, ctx)...)
	}
	return out
}
