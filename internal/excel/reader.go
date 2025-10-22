package excel

import "github.com/xuri/excelize/v2"

func ReadSheet(path, sheet string) (headers []string, rows []map[string]any, err error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return
	}
	defer f.Close()
	rs, err := f.Rows(sheet)
	if err != nil {
		return
	}
	i := 0
	for rs.Next() {
		cols, _ := rs.Columns()
		if i == 0 {
			headers = cols
		} else {
			m := map[string]any{}
			for c, h := range headers {
				if c < len(cols) {
					m[h] = cols[c]
				}
			}
			rows = append(rows, m)
		}
		i++
	}
	return
}
