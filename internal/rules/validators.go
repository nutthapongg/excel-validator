package rules

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/expr-lang/expr"
)

func sev(cfg map[string]any, def string) string {
	if s, ok := cfg["severity"].(string); ok && s != "" {
		return s
	}
	return def
}

type Required struct{}

func (Required) Type() string { return "required" }
func (Required) Validate(cfg map[string]any, row map[string]any, ctx *Context) []Error {
	col := cfg["column"].(string)
	v, ok := row[col]
	if !ok || strings.TrimSpace(fmt.Sprint(v)) == "" {
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
			Code: "REQUIRED", Message: "value is required", Severity: sev(cfg, "error")}}
	}
	return nil
}

type TypeRule struct{}

func (TypeRule) Type() string { return "type" }
func (TypeRule) Validate(cfg map[string]any, row map[string]any, ctx *Context) []Error {
	col := cfg["column"].(string)
	as := strings.ToLower(cfg["as"].(string))
	v := row[col]
	if v == nil {
		return nil
	}
	ok := true
	switch as {
	case "int":
		_, err := strconv.Atoi(fmt.Sprint(v))
		ok = (err == nil)
	case "float":
		_, err := strconv.ParseFloat(fmt.Sprint(v), 64)
		ok = (err == nil)
	case "bool":
		_, err := strconv.ParseBool(fmt.Sprint(v))
		ok = (err == nil)
	case "date":
		_, err := parseExcelDate(v)
		ok = (err == nil)
	}
	if !ok {
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
			Code: "TYPE", Message: fmt.Sprintf("expect %s", as), Severity: sev(cfg, "error")}}
	}
	return nil
}

type LengthRule struct{}

func (LengthRule) Type() string { return "length" }
func (LengthRule) Validate(cfg map[string]any, row map[string]any, ctx *Context) []Error {
	col := cfg["column"].(string)
	s := fmt.Sprint(row[col])
	if min, ok := cfg["min"].(int); ok && len(s) < min {
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
			Code: "LEN_MIN", Message: fmt.Sprintf("min length %d", min), Severity: sev(cfg, "error")}}
	}
	if max, ok := cfg["max"].(int); ok && len(s) > max {
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
			Code: "LEN_MAX", Message: fmt.Sprintf("max length %d", max), Severity: sev(cfg, "error")}}
	}
	return nil
}

type RangeRule struct{}

func (RangeRule) Type() string { return "range" }
func (RangeRule) Validate(cfg map[string]any, row map[string]any, ctx *Context) []Error {
	col := cfg["column"].(string)
	f, err := strconv.ParseFloat(fmt.Sprint(row[col]), 64)
	if err != nil {
		return nil
	}
	if min, ok := cfg["min"].(float64); ok && f < min {
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
			Code: "RANGE_MIN", Message: fmt.Sprintf("min %.2f", min), Severity: sev(cfg, "error")}}
	}
	if max, ok := cfg["max"].(float64); ok && f > max {
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
			Code: "RANGE_MAX", Message: fmt.Sprintf("max %.2f", max), Severity: sev(cfg, "error")}}
	}
	return nil
}

type RegexRule struct{}

func (RegexRule) Type() string { return "regex" }
func (RegexRule) Validate(cfg map[string]any, row map[string]any, ctx *Context) []Error {
	col := cfg["column"].(string)
	p := cfg["pattern"].(string)
	re := regexp.MustCompile(p)
	s := fmt.Sprint(row[col])
	if !re.MatchString(s) {
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
			Code: "REGEX", Message: "pattern not matched", Severity: sev(cfg, "error")}}
	}
	return nil
}

type EnumRule struct{}

func (EnumRule) Type() string { return "enum" }
func (EnumRule) Validate(cfg map[string]any, row map[string]any, ctx *Context) []Error {
	col := cfg["column"].(string)
	vals, _ := cfg["values"].([]any)
	s := fmt.Sprint(row[col])
	for _, v := range vals {
		if s == fmt.Sprint(v) {
			return nil
		}
	}
	return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Column: col,
		Code: "ENUM", Message: "not in allowed values", Severity: sev(cfg, "warning")}}
}

// ตัวอย่าง Expression (cross-field)
type ExprRule struct{}

func (ExprRule) Type() string { return "expression" }
func (ExprRule) Validate(cfg map[string]any, row map[string]any, ctx *Context) []Error {
	program, err := expr.Compile(cfg["expr"].(string), expr.Env(row), expr.Function("parseDate", parseDateExpr))
	if err != nil {
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Code: "EXPR_COMPILE", Message: err.Error(), Severity: "error"}}
	}
	out, err := expr.Run(program, row)
	if err != nil || out == false {
		return []Error{{Sheet: ctx.SheetName, Row: ctx.RowIndex, Code: "EXPR_FAIL",
			Message: "expression evaluated to false", Severity: sev(cfg, "error")}}
	}
	return nil
}
