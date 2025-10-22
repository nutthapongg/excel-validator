package main

import (
	"flag"
	"fmt"

	"github.com/nutthapongg/excel-validator/internal/excel"
	"github.com/nutthapongg/excel-validator/internal/rules"
)

func main() {
	var xls, sheet, cfg, outPrefix string
	flag.StringVar(&xls, "xlsx", "sample/sample.xlsx", "excel path")
	flag.StringVar(&sheet, "sheet", "Products", "sheet name")
	flag.StringVar(&cfg, "rules", "config/ruleset.yaml", "rules file (yaml/json)")
	flag.StringVar(&outPrefix, "out", "validation", "output prefix")
	flag.Parse()

	// 1) โหลดกฎ (รองรับ yaml/json)
	rs, err := rules.LoadYAML(cfg)
	if err != nil {
		panic(err)
	}

	// 2) ลงทะเบียน validators มาตรฐาน
	reg := rules.NewRegistry()
	reg.Register(rules.Required{})
	reg.Register(rules.TypeRule{})
	reg.Register(rules.LengthRule{})
	reg.Register(rules.RangeRule{})
	reg.Register(rules.RegexRule{})
	reg.Register(rules.EnumRule{})
	reg.Register(rules.ExprRule{})
	// + unique/ref/lookup/custom … (เพิ่มทีหลังได้)

	// 3) เตรียม lookup sets (จาก DB/ชีตอื่น) — ตัวอย่างปล่อยว่าง
	lookups := map[string]rules.LookupProvider{}

	// 4) อ่าน Excel
	headers, rows, err := excel.ReadSheet(xls, sheet)
	if err != nil {
		panic(err)
	}

	// 5) Validate
	eng := rules.NewEngine(reg, rs, lookups)
	errs := eng.ValidateSheet(sheet, rows, headers)

	// 6) Report JSON/CSV
	// _ = report.WriteJSON(outPrefix+".json", errs)
	// _ = report.WriteCSV(outPrefix+".csv", errs)

	fmt.Printf("✅ Done: %d issues -> %s.json / %s.csv\n", len(errs), outPrefix, outPrefix)
}
