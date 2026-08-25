# Excel Validator Engine — เอกสารออกแบบ (Design Document)

> Config-driven validation engine สำหรับไฟล์ Excel
> กฎทั้งหมดถูกนิยามด้วย YAML — เพิ่ม/แก้กฎได้โดยไม่ต้อง compile ใหม่

---

## 1. เป้าหมายและขอบเขต

### 1.1 ปัญหาที่แก้
ระบบที่รับไฟล์ Excel จากผู้ใช้ (import พนักงาน, งบประมาณ, master data, รายการธุรกรรม)
มักเขียนโค้ด validate แบบ hard-code ต่อ template หนึ่งไฟล์ ทำให้:

- เพิ่ม template ใหม่ = เขียนโค้ดใหม่ + deploy ใหม่
- กฎกระจายทั่ว codebase ตรวจสอบ/รีวิวยาก
- Business user แก้เกณฑ์เองไม่ได้ ต้องรอ dev
- Error message ไม่สม่ำเสมอ ผู้ใช้ไม่รู้ว่าต้องแก้แถวไหน ช่องไหน

### 1.2 เป้าหมาย

| เป้าหมาย | ตัวชี้วัด |
|---|---|
| Declarative | กฎ 100% อยู่ใน YAML ไม่มี business rule ใน Go |
| Extensible | เพิ่ม validator ใหม่ = implement interface + register 1 บรรทัด |
| Streaming | ไฟล์ 500k แถว ใช้ RAM คงที่ (ไม่โหลดทั้งไฟล์) |
| Complete feedback | เก็บ error ทุกจุดในรอบเดียว ไม่หยุดที่ error แรก |
| Actionable | ทุก error ระบุ sheet / row / column / cell address / ค่าที่ผิด / เหตุผล |
| Safe | YAML ที่ผิดพลาดต้อง fail ตอน load ไม่ใช่ตอน validate แถวที่ 400,000 |

### 1.3 นอกขอบเขต (Non-goals)
- ไม่ทำ data transformation / ETL (validate อย่างเดียว — แต่คืน normalized value ให้ caller ใช้ต่อได้)
- ไม่รองรับ `.xls` (BIFF ยุคเก่า) — ให้แปลงเป็น `.xlsx` ก่อน
- ไม่ประเมินสูตร Excel ใหม่ (ใช้ cached value ที่ Excel คำนวณไว้)

---

## 2. หลักการออกแบบ (Design Principles)

### P1 — Rule คือ Data ไม่ใช่ Code
กฎถูก serialize เป็น YAML → parse → **compile เป็น executable plan** ตอน startup
ไม่ตีความ YAML ซ้ำทุกแถว (regex/expression ถูก compile ครั้งเดียว)

### P2 — แยก "โครงสร้าง" ออกจาก "กติกา"
- **Schema layer** — sheet มีไหม, header ตรงไหม, คอลัมน์ครบไหม, ชนิดข้อมูลอะไร
- **Rule layer** — ค่าอยู่ในช่วงไหม, ซ้ำไหม, สอดคล้องกับคอลัมน์อื่นไหม

ถ้า schema พัง (ไม่พบ sheet / header ไม่ตรง) → หยุดทันที ไม่ต้องไล่ 500k แถวเพื่อ error เดียวกันซ้ำ ๆ

### P3 — Validator เป็นฟังก์ชันบริสุทธิ์
```
Validate(ctx, value) → []Issue
```
ไม่มี global state, ไม่ mutate input → ทดสอบง่าย, ขนานได้ปลอดภัย

### P4 — Registry / Plugin Pattern
`type` ใน YAML → lookup ใน registry → factory สร้าง validator instance พร้อม params
เพิ่มชนิดใหม่ไม่ต้องแตะ engine

### P5 — Scope Hierarchy ชัดเจน
กฎทุกข้อสังกัด scope เดียวเท่านั้น → engine รู้ว่าต้องรันเฟสไหน
```
Cell → Row → Column(aggregate) → Sheet → Workbook
```

### P6 — Fail-soft, Collect-all
เก็บทุก issue พร้อม `severity` (error/warning/info) มี `max_errors` กันระเบิด
ผู้ใช้แก้ไฟล์รอบเดียวจบ ไม่ใช่แก้ทีละบรรทัดแล้ว upload ใหม่ 50 รอบ

### P7 — Config ต้องถูก validate เอง
Ruleset YAML มี **meta-schema (JSON Schema)** ของตัวเอง + คำสั่ง `validate-config`
พิมพ์ `type: reqired` ผิด → error ตอน load ไม่ใช่เงียบ ๆ ข้ามกฎนั้นไป

---

## 3. โมเดลเชิงแนวคิด

### 3.1 ลำดับชั้นของ Scope

| Scope | รู้อะไร | ตัวอย่างกฎ | เฟสที่รัน |
|---|---|---|---|
| **Cell** | ค่าเดียว | required, regex, range, enum, date format | streaming |
| **Row** | ทั้งแถว | `end_date > start_date`, required_if, mutually_exclusive | streaming |
| **Column** | ทุกค่าในคอลัมน์ | unique, sum = 100, count > 0 | post-pass (aggregate) |
| **Sheet** | ทั้งชีต | unique_composite, group_by having, min/max rows | post-pass |
| **Workbook** | ทุกชีต | foreign key ข้ามชีต, ยอดรวมชีต A = ชีต B | post-pass |

> กฎ scope `Cell`/`Row` = O(1) ต่อแถว → streaming ได้
> กฎ scope `Column`/`Sheet`/`Workbook` = ต้องใช้ **Aggregator** (feed ทีละแถว, finalize ตอนจบ) เพื่อคุม memory

### 3.2 Entity หลัก

```
Ruleset
├── Settings          (นโยบายระดับ engine)
├── Definitions       (ชิ้นส่วนใช้ซ้ำ: custom types, lookups, message templates)
└── Sheets[]
    ├── Match         (ระบุชีตด้วยชื่อ / index / regex)
    ├── Header        (แถวหัวตาราง, โหมด strict/lenient/positional)
    ├── Data          (ช่วงข้อมูล, การข้ามแถวว่าง)
    ├── Columns[]
    │   ├── Binding   (header text / alias / letter / index)
    │   ├── Type      (การ coerce ชนิดข้อมูล)
    │   └── Rules[]   ← scope: Cell / Column
    ├── RowRules[]    ← scope: Row
    └── SheetRules[]  ← scope: Sheet
```

---

## 4. สถาปัตยกรรมและโครงสร้างโปรเจกต์

```
excel-validator/
├── cmd/
│   └── excel-validator/        CLI: validate, validate-config, explain, doctor
├── pkg/
│   └── validator/              Public API (ใช้เป็น library ในบริการอื่น)
│       ├── validator.go        New(), Validate(), Options
│       └── types.go            Report, Issue, Severity (public contract)
├── internal/
│   ├── config/
│   │   ├── loader.go           อ่าน YAML + resolve include/extends + env vars
│   │   ├── schema.go           meta-schema (JSON Schema) ของ ruleset
│   │   ├── model.go            struct ของ ruleset (mirror YAML 1:1)
│   │   └── compile.go          Ruleset → ExecutionPlan (compile regex/expr)
│   ├── source/
│   │   ├── source.go           interface RowSource { Sheets(), Rows(sheet) }
│   │   ├── xlsx.go             excelize streaming reader
│   │   ├── csv.go              รองรับ CSV ด้วย spec เดียวกัน
│   │   └── cell.go             RawCell → typed Value (coercion)
│   ├── engine/
│   │   ├── plan.go             ExecutionPlan: sheet → phases → validators
│   │   ├── engine.go           orchestrator 6 เฟส
│   │   ├── binder.go           map header → column spec (alias, fuzzy, positional)
│   │   ├── collector.go        รวม Issue, จำกัดจำนวน, จัดลำดับ
│   │   └── worker.go           worker pool + batch dispatch
│   ├── rule/
│   │   ├── registry.go         map[string]Factory + Register()
│   │   ├── contract.go         CellValidator / RowValidator / Aggregator
│   │   ├── presence.go         required, required_if, forbidden_if
│   │   ├── text.go             regex, length, enum, charset, case
│   │   ├── number.go           range, precision, multiple_of
│   │   ├── datetime.go         date_range, format, weekday
│   │   ├── set.go              unique, unique_composite, lookup/exists_in
│   │   ├── crossfield.go       compare, required_together, mutually_exclusive
│   │   ├── aggregate.go        sum/avg/count + group_by + having
│   │   └── expression.go       expr — ทางออกสุดท้ายสำหรับกฎแปลก ๆ
│   ├── expr/
│   │   ├── env.go              context ที่เปิดให้ expression เห็น
│   │   ├── funcs.go            built-in function (thai_id_checksum, ...)
│   │   └── sandbox.go          timeout + จำกัด operation
│   ├── report/
│   │   ├── json.go             JSON / JSONL
│   │   ├── console.go          ตารางสีสำหรับ terminal
│   │   ├── annotate.go         export .xlsx ที่ระบายสีเซลล์ผิด + ใส่ comment
│   │   └── summary.go          สถิติรวม
│   └── apperr/
│       ├── code.go             error code คงที่ (VAL_REQUIRED, VAL_RANGE, ...)
│       └── i18n/               th.yaml, en.yaml — message template
├── configs/
│   └── rulesets/               ตัวอย่าง ruleset
├── testdata/                   fixture .xlsx + golden report
└── docs/
    ├── design.md               ← ไฟล์นี้
    ├── ruleset-spec.md         สเปก YAML ฉบับเต็ม
    └── rules.md                catalog ของ rule ทุกชนิด
```

**เหตุผลของการแยก layer**
- `source` แยกจาก `engine` → รองรับ CSV / Google Sheets / stream ในอนาคตด้วย ruleset เดิม
- `rule` ไม่รู้จัก excelize → unit test rule ไม่ต้องมีไฟล์ Excel
- `config` ไม่รู้จัก engine → validate config ได้โดยไม่ต้องมีไฟล์ข้อมูล

---

## 5. Execution Pipeline

```
┌─ Phase 0: LOAD & COMPILE ─────────────────────────────────┐
│ อ่าน YAML → meta-schema validate → resolve extends/vars    │
│ → compile regex, compile expression, resolve lookup ref     │
│ → สร้าง ExecutionPlan                                       │
│ ล้มเหลวที่นี่ = ConfigError (ยังไม่แตะไฟล์ Excel)            │
└────────────────────────────────────────────────────────────┘
                          ↓
┌─ Phase 1: OPEN & STRUCTURE ───────────────────────────────┐
│ เปิด workbook → หา sheet ตาม match rule                     │
│ ตรวจ: sheet ที่ required มีครบไหม, sheet แปลกปลอมไหม        │
│ ล้มเหลว = StructureError → หยุด (ไม่ scan ต่อ)              │
└────────────────────────────────────────────────────────────┘
                          ↓
┌─ Phase 2: BIND HEADER ────────────────────────────────────┐
│ อ่านแถว header → normalize (trim, lower, ตัดช่องว่างซ้อน)   │
│ จับคู่ header ↔ column spec (ชื่อ / alias / ตำแหน่ง)         │
│ รายงาน: คอลัมน์ที่หายไป, คอลัมน์เกิน, ลำดับผิด               │
│ ผลลัพธ์ = ColumnBinding: columnIndex → ColumnSpec           │
└────────────────────────────────────────────────────────────┘
                          ↓
┌─ Phase 3: PRE-PASS (เท่าที่จำเป็น) ────────────────────────┐
│ สร้าง index สำหรับ lookup ข้ามชีต                           │
│ (อ่านชีตอ้างอิงก่อน เก็บเป็น set ใน memory / disk-backed)    │
└────────────────────────────────────────────────────────────┘
                          ↓
┌─ Phase 4: ROW SCAN (streaming, ขนานได้) ──────────────────┐
│ ต่อ 1 แถว:                                                  │
│   1. อ่าน raw cells                                         │
│   2. ข้ามถ้าเป็นแถวว่างทั้งแถว (ตาม settings)                │
│   3. coerce ชนิดข้อมูล → TypedRow (+ TypeError ถ้าแปลงไม่ได้)│
│   4. รัน CellValidator ทีละคอลัมน์                          │
│   5. รัน RowValidator (cross-field)                         │
│   6. feed ค่าเข้า Aggregator ทุกตัว                          │
│ ส่ง Issue เข้า collector ผ่าน channel                        │
└────────────────────────────────────────────────────────────┘
                          ↓
┌─ Phase 5: POST-PASS ──────────────────────────────────────┐
│ Finalize ทุก Aggregator → unique / sum / group_by having    │
│ ตรวจกฎระดับ workbook (foreign key, ยอดรวมข้ามชีต)           │
└────────────────────────────────────────────────────────────┘
                          ↓
┌─ Phase 6: REPORT ─────────────────────────────────────────┐
│ จัดลำดับ (sheet → row → column) → i18n message → output    │
└────────────────────────────────────────────────────────────┘
```

**จุดสำคัญ:** เฟส 0–3 ทำครั้งเดียว ราคาถูก และดักปัญหาส่วนใหญ่ก่อนเข้าลูปหนัก
เฟส 4 เป็นจุดเดียวที่ scale ตามจำนวนแถว จึงต้อง lock-free และไม่ allocate เกินจำเป็น

---

## 6. โครงสร้างไฟล์ YAML

### 6.1 โครงร่างระดับบน

```yaml
version: "1.0"                  # เวอร์ชันของสเปก ruleset (ใช้ migrate ในอนาคต)
name: employee-import
description: ตรวจไฟล์นำเข้าข้อมูลพนักงาน

settings:
  locale: th                    # ภาษาของ message
  stop_on: never                # never | structure_error | first_error
  max_errors: 5000              # กันไฟล์เละจนรายงานระเบิด
  trim_space: true              # trim ทุกค่าที่เป็น string ก่อน validate
  empty_as_null: true           # "" → null
  case_sensitive_header: false
  date_formats:                 # รูปแบบวันที่ที่ยอมรับทั้งไฟล์ (fallback)
    - "2006-01-02"
    - "02/01/2006"

params:                         # ค่าที่ caller ส่งเข้ามาตอน runtime
  fiscal_year:
    type: int
    required: true
  max_headcount:
    type: int
    default: 500
```

### 6.2 Definitions — ชิ้นส่วนใช้ซ้ำ

```yaml
definitions:
  # ชนิดข้อมูลกำหนดเอง = ชุดกฎที่ตั้งชื่อไว้
  types:
    thai_citizen_id:
      base: string
      rules:
        - type: regex
          pattern: '^\d{13}$'
          message_key: invalid_citizen_id_format
        - type: expr
          expr: 'thai_id_checksum(value)'
          message_key: invalid_citizen_id_checksum

    thai_mobile:
      base: string
      normalize: [trim, remove_dashes]
      rules:
        - type: regex
          pattern: '^0[689]\d{8}$'

  # แหล่งข้อมูลอ้างอิงสำหรับกฎ lookup
  lookups:
    departments:
      from: sheet
      sheet: Departments
      column: code
    valid_currencies:
      from: inline
      values: [THB, USD, EUR, JPY]
    country_codes:
      from: file
      path: ./configs/data/iso3166.csv
      column: alpha2

  # ข้อความที่ใช้ซ้ำหลายที่
  messages:
    invalid_citizen_id_format:
      th: "เลขบัตรประชาชนต้องเป็นตัวเลข 13 หลัก (พบ: {{.value}})"
      en: "Citizen ID must be 13 digits (got: {{.value}})"
```

### 6.3 Sheet Specification

```yaml
sheets:
  - id: employees
    match:
      name: "Employees"         # หรือ name_regex: "^Emp.*$" / index: 0
    required: true

    header:
      row: 1
      mode: strict              # strict     = ต้องครบและตรง
                                # lenient    = ขาดได้ถ้าคอลัมน์นั้นไม่ required
                                # positional = ไม่สนชื่อ ใช้ตำแหน่ง
      allow_extra_columns: false
      normalize: [trim, collapse_space, lower]

    data:
      start_row: 2
      end_row: auto             # auto = จนกว่าจะเจอแถวว่างต่อเนื่อง N แถว
      stop_after_empty_rows: 5
      skip_blank_rows: true
      min_rows: 1
      max_rows: 100000
```

### 6.4 Column Specification

```yaml
    columns:
      - id: employee_id
        header: "รหัสพนักงาน"
        aliases: ["Employee ID", "emp_id", "รหัสพนง."]
        type: string
        required: true
        rules:
          - type: regex
            pattern: '^EMP\d{5}$'
            message: "รหัสพนักงานต้องขึ้นต้นด้วย EMP ตามด้วยตัวเลข 5 หลัก"
          - type: unique
            scope: sheet

      - id: full_name
        header: "ชื่อ-นามสกุล"
        type: string
        required: true
        rules:
          - type: length
            min: 3
            max: 120
          - type: charset
            allow: [thai, latin, space, dot]

      - id: citizen_id
        header: "เลขบัตรประชาชน"
        type: thai_citizen_id       # ← custom type จาก definitions
        required: true
        rules:
          - type: unique

      - id: email
        header: "อีเมล"
        type: string
        required: true
        rules:
          - type: email
          - type: unique
          - type: suffix
            any_of: ["@company.co.th", "@company.com"]
            severity: warning       # เตือน ไม่บล็อก

      - id: department_code
        header: "รหัสแผนก"
        type: string
        required: true
        rules:
          - type: lookup
            ref: departments        # ← FK ข้ามชีต
            message: "ไม่พบรหัสแผนก '{{.value}}' ในชีต Departments"

      - id: employment_type
        header: "ประเภทการจ้าง"
        type: string
        required: true
        rules:
          - type: enum
            values: [permanent, contract, intern]
            case_insensitive: true

      - id: salary
        header: "เงินเดือน"
        type: decimal
        required: true
        rules:
          - type: range
            min: 15000
            max: 500000
          - type: precision
            decimal_places: 2
          - type: expr
            when: "row.employment_type == 'intern'"
            expr: "value <= 20000"
            message: "เงินเดือนนักศึกษาฝึกงานต้องไม่เกิน 20,000 บาท"

      - id: start_date
        header: "วันเริ่มงาน"
        type: date
        formats: ["2006-01-02", "02/01/2006"]
        required: true
        rules:
          - type: date_range
            min: "2000-01-01"
            max: "${today}"
          - type: expr
            expr: "value.Year() == params.fiscal_year"
            severity: warning

      - id: end_date
        header: "วันสิ้นสุดสัญญา"
        type: date
        required_if: "row.employment_type == 'contract'"

      - id: allocation_pct
        header: "สัดส่วน (%)"
        type: decimal
        rules:
          - type: range
            min: 0
            max: 100
```

### 6.5 Row Rules — กฎข้ามคอลัมน์ในแถวเดียว

```yaml
    row_rules:
      - id: end_after_start
        when: "row.end_date != nil"
        expr: "row.end_date > row.start_date"
        message: "วันสิ้นสุดสัญญาต้องหลังวันเริ่มงาน"
        target: end_date            # ระบายสีที่คอลัมน์นี้เวลา annotate

      - id: manager_needs_dept
        type: required_together
        columns: [manager_id, department_code]

      - id: exclusive_allowance
        type: mutually_exclusive
        columns: [housing_allowance, company_housing]
        severity: warning
```

### 6.6 Sheet Rules — กฎรวมทั้งชีต

```yaml
    sheet_rules:
      - id: no_duplicate_person
        type: unique_composite
        columns: [full_name, citizen_id]

      - id: allocation_must_total_100
        type: aggregate
        function: sum
        column: allocation_pct
        group_by: [employee_id]
        having: "value == 100"
        message: "พนักงาน {{.group.employee_id}} มีสัดส่วนรวม {{.value}}% (ต้องเท่ากับ 100%)"

      - id: headcount_cap
        type: aggregate
        function: count
        having: "value <= params.max_headcount"
        message: "จำนวนพนักงานเกินโควตา ({{.value}} > {{.params.max_headcount}})"
```

### 6.7 Workbook Rules — กฎข้ามชีต

```yaml
workbook_rules:
  - id: budget_matches_summary
    type: cross_sheet_aggregate
    left:  { sheet: employees, function: sum, column: salary }
    right: { sheet: Summary,   cell: "B10" }
    expr: "abs(left - right) < 0.01"
    message: "ผลรวมเงินเดือนไม่ตรงกับยอดในชีตสรุป"
```

---

## 7. Rule Catalog

### 7.1 Presence (การมีอยู่)

| type | params | ความหมาย |
|---|---|---|
| `required` | — | ห้ามว่าง |
| `required_if` | `expr` | บังคับกรอกเมื่อเงื่อนไขเป็นจริง |
| `forbidden_if` | `expr` | ห้ามกรอกเมื่อเงื่อนไขเป็นจริง |
| `required_together` | `columns[]` | กรอกช่องใดช่องหนึ่ง ต้องกรอกครบทุกช่อง |
| `mutually_exclusive` | `columns[]` | กรอกได้อย่างมากหนึ่งช่อง |
| `at_least_one` | `columns[]` | ต้องกรอกอย่างน้อยหนึ่งช่อง |

### 7.2 Type & Format

| type | params |
|---|---|
| `type` (implicit) | `string, int, decimal, bool, date, datetime, duration` |
| `format` | `email, url, uuid, ipv4, json, base64` |
| `precision` | `decimal_places`, `total_digits` |
| `date_format` | `formats[]` |

### 7.3 Text

| type | params |
|---|---|
| `length` | `min, max, exact` |
| `regex` | `pattern, flags` |
| `enum` | `values[], case_insensitive` |
| `not_in` | `values[]` |
| `prefix` / `suffix` / `contains` | `any_of[], all_of[]` |
| `charset` | `allow: [thai, latin, digit, space, ...]`, `deny[]` |
| `case` | `upper, lower, title` |

### 7.4 Numeric & Date

| type | params |
|---|---|
| `range` | `min, max, exclusive_min, exclusive_max` |
| `compare` | `op: gt/gte/lt/lte/eq/ne`, `to: <column or literal or expr>` |
| `multiple_of` | `value` |
| `date_range` | `min, max` (รองรับ `${today}`, `${today-30d}`) |
| `weekday` | `allow: [mon..fri]` |

### 7.5 Set & Relational

| type | params |
|---|---|
| `unique` | `scope: sheet/workbook`, `ignore_empty` |
| `unique_composite` | `columns[]` |
| `lookup` / `exists_in` | `ref: <definitions.lookups key>` |
| `not_exists_in` | `ref` |

### 7.6 Aggregate

| type | params |
|---|---|
| `aggregate` | `function: sum/count/avg/min/max/count_distinct`, `column`, `group_by[]`, `having` |

### 7.7 Structure

| type | params |
|---|---|
| `sheet_required` / `sheet_forbidden` | — |
| `row_count` | `min, max` |
| `no_merged_cells` | `range` |
| `no_formula_errors` | — (ตรวจ `#REF!`, `#N/A`, `#DIV/0!`) |
| `column_order` | `strict` |

### 7.8 Escape Hatch

| type | params | หมายเหตุ |
|---|---|---|
| `expr` | `expr`, `when` | เขียนเงื่อนไขอิสระด้วย expression language |
| `func` | `name`, `args` | เรียก Go function ที่ register ไว้ (สำหรับกฎที่ซับซ้อนเกิน expression) |

---

## 8. กลไกความยืดหยุ่น (Dynamic Mechanisms)

### M1 — Expression Engine
ใช้ [expr-lang/expr](https://github.com/expr-lang/expr) — type-safe, compile ล่วงหน้า, sandbox ได้, ไม่ใช่ Turing-complete

**Context ที่ expression มองเห็น:**
```go
{
  "value":   <ค่าปัจจุบันของเซลล์ (typed)>,
  "raw":     <ค่าดิบเป็น string>,
  "row":     <map[columnID]typedValue ของทั้งแถว>,
  "rowNum":  <เลขแถวจริงในไฟล์>,
  "col":     <column id>,
  "cell":    <"C15">,
  "sheet":   <ชื่อชีต>,
  "params":  <ค่าที่ caller ส่งเข้ามา>,
  "vars":    <ตัวแปรที่คำนวณระดับชีต เช่น rowCount>,
  "today":   <time.Time>,
}
```

**Built-in functions:** `len, upper, lower, trim, abs, round, contains, matches, thai_id_checksum, luhn, mod11, parse_date, days_between`

### M2 — Custom Type = ชุดกฎที่ตั้งชื่อ
นิยาม `thai_citizen_id` ครั้งเดียว → ใช้ซ้ำได้ทุกคอลัมน์ทุก ruleset

### M3 — Conditional Activation
ทุก rule ใส่ `when:` ได้ → เปิด/ปิดกฎตามข้อมูลในแถวเดียวกันหรือ runtime param

### M4 — Severity Levels
`error` (บล็อก) / `warning` (ผ่านแต่เตือน) / `info` (บันทึกไว้)
→ policy ตัดสินใจที่ caller ว่าจะยอมรับไฟล์ที่มี warning หรือไม่

### M5 — Runtime Parameters
`params:` ประกาศพร้อม type + default → caller ส่งค่าจริงตอน `Validate()`
ทำให้ ruleset เดียวใช้ได้หลายบริบท (ปีงบประมาณ, โควตา, threshold ต่างกัน)

### M6 — Composition: extends + include
```yaml
extends: ./base/common-employee.yaml   # merge แบบ deep, ลูกทับพ่อ
includes:
  - ./fragments/address-columns.yaml
```

### M7 — Header Alias & Fuzzy Binding
คอลัมน์เดียวรับหัวตารางได้หลายแบบ (ไทย/อังกฤษ/ตัวย่อ) + โหมด `fuzzy` (Levenshtein threshold)
แก้ปัญหาผู้ใช้พิมพ์หัวตารางเพี้ยนเล็กน้อย

### M8 — Function Registry (compile-in plugin)
```go
v := validator.New(rs,
    validator.WithRule("thai_bank_account", myFactory),
    validator.WithFunc("check_credit", myCheckFunc),
)
```
ไม่ใช้ Go `plugin` package (portable ต่ำ) — ใช้ registry แบบ compile เข้าไป

---

## 9. Go Interfaces หลัก

```go
// ---------- สัญญาของ validator ----------

// Factory สร้าง validator จาก params ใน YAML (เรียกครั้งเดียวตอน compile)
type Factory func(p Params) (any, error)

type CellValidator interface {
    ValidateCell(ctx *CellContext) []Issue
}

type RowValidator interface {
    ValidateRow(ctx *RowContext) []Issue
}

// Aggregator สำหรับกฎที่ต้องเห็นข้อมูลทั้งชีต โดยไม่เก็บทั้งชีตไว้ใน memory
type Aggregator interface {
    Feed(ctx *RowContext)
    Merge(other Aggregator) error   // รองรับการรันขนาน
    Finalize() []Issue
}

// ---------- Context ----------

type CellContext struct {
    Value  Value            // ค่าที่ coerce แล้ว
    Raw    string
    Row    *TypedRow
    Sheet  string
    RowNum int
    Col    ColumnRef        // ID, Header, Index, Letter
    Params map[string]any
}

type Value struct {
    Kind Kind               // Null, String, Int, Decimal, Bool, Date, Error
    S    string
    I    int64
    D    decimal.Decimal
    B    bool
    T    time.Time
}

// ---------- ผลลัพธ์ ----------

type Issue struct {
    Severity Severity          // error | warning | info
    Code     string            // VAL_RANGE, VAL_REQUIRED, ...
    RuleID   string            // id ที่ตั้งใน YAML
    Sheet    string
    Row      int               // เลขแถวจริงใน Excel (1-based)
    Column   string            // column id
    Header   string
    Cell     string            // "C15"
    Value    string            // ค่าที่ผิด (truncate)
    Message  string            // ข้อความที่ render แล้ว
    Params   map[string]any    // param ของกฎ ใช้ render ซ้ำในภาษาอื่นได้
}

type Report struct {
    Ruleset   string
    File      string
    StartedAt time.Time
    Duration  time.Duration
    Stats     Stats            // rowsScanned, errors, warnings, byRule, bySheet
    Issues    []Issue
    Truncated bool             // ถูกตัดเพราะชน max_errors
}
```

**Registry**
```go
var registry = map[string]Factory{}

func Register(name string, f Factory) { registry[name] = f }

func init() {
    Register("required", newRequired)
    Register("regex",    newRegex)
    Register("range",    newRange)
    // ...
}
```

---

## 10. Error Model และ i18n

### 10.1 Error Code คงที่
`Message` เปลี่ยนได้ตามภาษา แต่ `Code` ห้ามเปลี่ยน — ระบบปลายทางใช้ code ตัดสินใจ

```
VAL_REQUIRED, VAL_TYPE, VAL_REGEX, VAL_RANGE, VAL_LENGTH,
VAL_ENUM, VAL_UNIQUE, VAL_LOOKUP, VAL_EXPR, VAL_AGGREGATE
STRUCT_SHEET_MISSING, STRUCT_HEADER_MISMATCH, STRUCT_COLUMN_MISSING
CONFIG_INVALID_YAML, CONFIG_UNKNOWN_RULE, CONFIG_BAD_REGEX, CONFIG_BAD_EXPR
```

### 10.2 ลำดับความสำคัญของ Message
```
rule.message  >  rule.message_key → definitions.messages  >  i18n/<locale>.yaml (default)
```
Template ใช้ `text/template` มีตัวแปร `{{.value}} {{.min}} {{.max}} {{.row}} {{.column}} {{.header}}`

### 10.3 การจัดกลุ่มผลลัพธ์
รายงานจัดกลุ่มได้ 3 มุม: **ตามแถว** (ผู้ใช้แก้ไฟล์), **ตามกฎ** (หาปัญหาเชิงระบบ),
**ตามคอลัมน์** (ดูว่าคอลัมน์ไหนคุณภาพแย่)

---

## 11. Output / Report

| Format | ใช้เมื่อ |
|---|---|
| `json` | API response, เก็บลง DB |
| `jsonl` | ไฟล์ error ขนาดใหญ่ อ่านแบบ stream |
| `console` | CLI — ตารางสี + สรุปท้าย |
| `xlsx` | **คืนไฟล์ต้นฉบับที่ระบายสีเซลล์ผิดสีแดง + ใส่ comment อธิบาย + เพิ่มชีต `_Errors`** |
| `summary` | สรุปสั้นสำหรับ dashboard |

> รูปแบบ `xlsx` คือสิ่งที่ business user ต้องการจริง ๆ — เปิดไฟล์แล้วเห็นเลยว่าต้องแก้ตรงไหน

---

## 12. Concurrency & Performance

### 12.1 โมเดลการขนาน
```
reader goroutine (1 ตัว/ชีต — excelize streaming ไม่ thread-safe)
      │ ส่ง batch (เช่น 500 แถว)
      ▼
  worker pool (N = GOMAXPROCS)
      │ แต่ละ worker มี Aggregator ชุดของตัวเอง (shard)
      ▼
  collector goroutine → รวม Issue + Merge Aggregator ตอนจบ
```
- Cell/Row validator เป็น stateless → ขนานได้ปลอดภัย
- Aggregator ใช้ pattern **shard-then-merge** ตัดปัญหา lock contention

### 12.2 เทคนิคคุม Memory

| ปัญหา | วิธีแก้ |
|---|---|
| โหลดทั้งไฟล์ | ใช้ `excelize.Rows()` แบบ streaming |
| `unique` บนไฟล์ล้านแถว | เก็บ **hash 64-bit** แทนค่าเต็ม + ถ้าเกิน threshold ใช้ disk-backed set |
| Issue สะสมไม่จำกัด | `max_errors` + `Truncated` flag |
| Allocation ต่อแถว | `sync.Pool` สำหรับ row buffer, reuse slice |

### 12.3 เป้าหมายประสิทธิภาพ

| ขนาดไฟล์ | เป้าหมาย |
|---|---|
| 10k แถว × 20 คอลัมน์ | < 1 วินาที |
| 500k แถว × 20 คอลัมน์ | < 30 วินาที, RAM < 500 MB |

---

## 13. ความปลอดภัย และกับดักของ Excel

### 13.1 Security

| ความเสี่ยง | มาตรการ |
|---|---|
| **ReDoS** จาก regex ใน YAML | จำกัดความยาว pattern, ทดสอบ pattern กับ input สังเคราะห์ตอน compile, ใช้ timeout ต่อแถว |
| **Expression หนีขอบเขต** | expr-lang sandbox: ไม่มี I/O, ไม่มี reflection, กำหนด timeout + จำกัด node count |
| **Zip bomb / XML bomb** | จำกัดขนาดไฟล์, จำกัด decompressed size ratio, ปิด XXE |
| **YAML bomb** (billion laughs) | จำกัดความลึก alias, จำกัดขนาด YAML |
| **Path traversal** ใน `includes` / `lookups.from: file` | จำกัดให้อยู่ใน base directory ที่กำหนด |
| **PII ใน log** | Issue ตัดค่าที่ผิดเหลือ N ตัวอักษร, มี option `mask_values` |

### 13.2 กับดักของข้อมูล Excel (สำคัญมาก)

| ปัญหา | การจัดการ |
|---|---|
| วันที่เก็บเป็น serial number (45000) | ตรวจ number format ของเซลล์ → แปลงด้วย excelize `ExcelDateToTime` |
| ระบบวันที่ 1900 vs 1904 | อ่าน workbook property มาใช้ |
| ตัวเลขเก็บเป็น text (`" 1,234.50 "`) | normalize: trim, ตัด `,`, ตัด space พิเศษ (U+00A0) |
| เลขศูนย์นำหน้าหาย (`00123` → `123`) | column type `string` + เตือนถ้า number format ไม่ใช่ Text |
| Float precision (`0.1+0.2`) | ใช้ `shopspring/decimal` สำหรับเงิน ห้ามใช้ `float64` |
| Merged cells | ค่าอยู่ที่เซลล์ซ้ายบน เซลล์อื่นว่าง → มีกฎ `no_merged_cells` และ option `fill_merged` |
| สูตรที่ error (`#N/A`) | อ่าน cached value → เป็น `Kind: Error` → กฎ `no_formula_errors` |
| แถวว่างซ่อนท้ายไฟล์ (dimension เกินจริง) | `stop_after_empty_rows` |
| ช่องว่างซ่อน (non-breaking space, zero-width) | normalize ตอน trim |
| Boolean หลายรูป (`TRUE/ใช่/Y/1`) | coercion table ปรับได้ใน settings |

---

## 14. Testing & Config Governance

### 14.1 กลยุทธ์การทดสอบ

| ระดับ | วิธี |
|---|---|
| Rule | Table-driven test ต่อ validator — ไม่ต้องมีไฟล์ Excel |
| Compile | YAML ผิด → ต้องได้ error code ที่ถูกต้อง |
| Integration | fixture `.xlsx` + **golden report JSON** เทียบทั้งไฟล์ |
| Property | สุ่มค่า → กฎที่ผ่านต้องผ่านเสมอ (invariant) |
| Benchmark | ไฟล์ 100k/500k แถว วัด time + alloc ทุก PR |

### 14.2 Governance ของ Ruleset
- **`excel-validator validate-config <file>`** — ตรวจ YAML โดยไม่ต้องมีไฟล์ข้อมูล (ใช้ใน CI)
- **`excel-validator explain <file>`** — พิมพ์กฎทั้งหมดในรูปแบบอ่านง่าย ให้ business user ตรวจทาน
- **`excel-validator doctor <xlsx>`** — วิเคราะห์ไฟล์ตัวอย่าง แล้ว **generate ruleset ตั้งต้น** ให้แก้ต่อ
- **Ruleset test** — ผูก fixture + expected issues ไว้กับ ruleset แล้วรันใน CI
- Ruleset อยู่ใน git แยก repo ได้ → review ผ่าน PR เหมือนโค้ด

---

## 15. Public API

```go
import "github.com/nutthapongg/excel-validator/pkg/validator"

// โหลดครั้งเดียวตอน startup (compile แล้ว reuse ได้ ปลอดภัยต่อ goroutine)
rs, err := validator.LoadRuleset("configs/rulesets/employee-import.yaml")
if err != nil { /* ConfigError — ruleset พัง */ }

v := validator.New(rs,
    validator.WithLocale("th"),
    validator.WithMaxErrors(5000),
    validator.WithFunc("check_credit", checkCredit),
)

report, err := v.ValidateFile(ctx, "upload/employees.xlsx",
    validator.WithParams(map[string]any{"fiscal_year": 2026}),
)

if report.Stats.Errors > 0 {
    _ = report.ExportAnnotated("upload/employees_errors.xlsx")
}
```

**CLI**
```bash
excel-validator validate  --rules ruleset.yaml --file data.xlsx --format console
excel-validator validate  --rules ruleset.yaml --file data.xlsx --format xlsx --out errors.xlsx
excel-validator validate-config ruleset.yaml
excel-validator explain   ruleset.yaml
excel-validator doctor    sample.xlsx --out draft-ruleset.yaml
```

---

## 16. แผนพัฒนา (Roadmap)

| Phase | ขอบเขต | ผลลัพธ์ |
|---|---|---|
| **1. Core** | config loader + meta-schema, source/xlsx streaming, engine 6 เฟส, registry, rule พื้นฐาน (required/type/regex/range/enum/length), report json+console | validate ไฟล์จริงได้ครบวงจร |
| **2. Relational** | unique, unique_composite, lookup ข้ามชีต, aggregate + group_by, row_rules | ครอบคลุมเคสธุรกิจส่วนใหญ่ |
| **3. Dynamic** | expression engine + sandbox, custom types, `when`, params, severity, i18n | ยืดหยุ่นเต็มรูปแบบ |
| **4. UX** | annotated xlsx export, `doctor`, `explain`, CLI สมบูรณ์ | business user ใช้เองได้ |
| **5. Scale** | worker pool, shard-merge aggregator, disk-backed unique set, benchmark | รองรับไฟล์ระดับล้านแถว |
| **6. Ops** | HTTP service mode, metrics, ruleset registry/versioning | ใช้เป็น shared service |

---

## 17. การตัดสินใจเชิงเทคนิคที่สำคัญ

| ประเด็น | ทางเลือก | ตัดสิน | เหตุผล |
|---|---|---|---|
| Excel library | excelize / tealeg xlsx | **excelize v2** | streaming API, maintained, รองรับ style สำหรับ annotate |
| Expression | expr-lang / CEL / Lua / Starlark | **expr-lang/expr** | Go-native, compile-time type check, sandbox, เร็ว, ไม่ต้อง cgo |
| ตัวเลขทศนิยม | float64 / decimal | **shopspring/decimal** | ข้อมูลการเงินห้ามมี float error |
| Meta-schema | เขียนเอง / JSON Schema | **JSON Schema** | มี tooling พร้อม, ให้ editor autocomplete YAML ได้ |
| Plugin | Go plugin / registry | **Registry (compile-in)** | Go plugin ผูกกับ build environment เข้มงวดเกินไป |
| Config format | YAML / JSON / HCL | **YAML** | มี comment ได้, anchor ใช้ซ้ำ, business user อ่านออก |

---

## 18. ตัวอย่างผลลัพธ์

```
✗ Employees — 4 errors, 1 warning (สแกน 1,204 แถว ใน 0.34s)

 แถว  เซลล์  คอลัมน์            ปัญหา
────────────────────────────────────────────────────────────────────
   15  C15   เลขบัตรประชาชน     เลขบัตรประชาชนต้องเป็นตัวเลข 13 หลัก (พบ: 110250012)
   27  F27   เงินเดือน           ค่าต้องอยู่ระหว่าง 15,000 ถึง 500,000 (พบ: 9,500)
   42  E42   รหัสแผนก           ไม่พบรหัสแผนก 'IT-99' ในชีต Departments
   88  H88   วันสิ้นสุดสัญญา     วันสิ้นสุดสัญญาต้องหลังวันเริ่มงาน
  103  D103  อีเมล          ⚠ อีเมลควรลงท้ายด้วย @company.co.th

สรุป: 4 errors, 1 warning · กฎที่ผิดบ่อยสุด: lookup (1), range (1)
```
