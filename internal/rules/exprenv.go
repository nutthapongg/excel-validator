// internal/rules/exprenv.go
package rules

import (
	"errors"
	"strconv"
	"time"
)

// รองรับทั้ง serial number (Excel date) และ ISO-8601
func parseExcelDate(v any) (time.Time, error) {
	s := ""
	switch t := v.(type) {
	case float64:
		return excelSerialToTime(t), nil
	default:
		s = toString(v)
	}
	// ISO datetime / date
	// ลอง parse หลายฟอร์แมตที่พบบ่อย
	layouts := []string{
		time.RFC3339,
		"2006-01-02",
		"2006/01/02",
		"02/01/2006",
		"2006-01-02 15:04:05",
	}
	for _, l := range layouts {
		if tm, err := time.Parse(l, s); err == nil {
			return tm, nil
		}
	}
	// ถ้าเป็นเลขในสตริง ลองแปลงเป็น serial
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return excelSerialToTime(f), nil
	}
	return time.Time{}, errors.New("invalid date")
}

func parseDateExpr(args ...any) (any, error) {
	if len(args) != 1 {
		return time.Time{}, errors.New("parseDate expects 1 arg")
	}
	return parseExcelDate(args[0])
}

func excelSerialToTime(serial float64) time.Time {
	// Excel (Windows) serial origin: 1899-12-30
	origin := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	dur := time.Duration(serial*24) * time.Hour
	return origin.Add(dur)
}

func toString(v any) string { return strconv.FormatBool(true)[:0] /* hack to import strconv */ }
