package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// 时间格式与 Spring Boot（jackson-datatype-jsr310，write-dates-as-timestamps=false）一致：
// LocalDate -> 2026-12-07，LocalDateTime -> 2026-12-07T17:38:49。
const (
	DateLayout     = "2006-01-02"
	DateTimeLayout = "2006-01-02T15:04:05"
)

// Date 业务日期（yyyy-MM-dd），按字符串落库与出参。
type Date string

func (d Date) String() string { return string(d) }

func (d Date) IsZero() bool { return strings.TrimSpace(string(d)) == "" }

func ParseDate(value string) (Date, error) {
	t, err := time.Parse(DateLayout, strings.TrimSpace(value))
	if err != nil {
		return "", err
	}
	return Date(t.Format(DateLayout)), nil
}

func DateOf(t time.Time) Date { return Date(t.Format(DateLayout)) }

// Timestamp 本地时间（无时区），序列化成 ISO-8601 字符串。
type Timestamp struct {
	Time time.Time
}

func Stamp(t time.Time) *Timestamp {
	if t.IsZero() {
		return nil
	}
	return &Timestamp{Time: t}
}

func (t Timestamp) MarshalJSON() ([]byte, error) {
	return []byte(`"` + FormatDateTime(t.Time) + `"`), nil
}

// Scan 支持直接扫进 Timestamp（MySQL DATETIME 由驱动给出 time.Time）。
func (t *Timestamp) Scan(value any) error {
	switch typed := value.(type) {
	case nil:
		t.Time = time.Time{}
	case time.Time:
		t.Time = typed
	case []byte:
		parsed, err := time.Parse("2006-01-02 15:04:05", string(typed))
		if err != nil {
			return err
		}
		t.Time = parsed
	default:
		return fmt.Errorf("unsupported Scan, storing driver.Value type %T into type *core.Timestamp", value)
	}
	return nil
}

// Value 让 Timestamp 可直接作为 SQL 参数（写入时通常显式传 .Time，这里只为完整性）。
func (t Timestamp) Value() (any, error) { return t.Time, nil }

// FormatDateTime 与 Java 的 LocalDateTime.toString() 一致：
// 没有小数秒时不输出小数点，有小数秒时去掉末尾的 0（".28" 而不是 ".280"）。
// Java 侧 LocalDateTime.now() 取 System.currentTimeMillis()，精度为毫秒，
// 因此这里统一裁到毫秒，避免出现 6~9 位小数秒。
func FormatDateTime(t time.Time) string {
	return t.Truncate(time.Millisecond).Format("2006-01-02T15:04:05.999999999")
}

func (t *Timestamp) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	parsed, err := time.Parse(DateTimeLayout, s)
	if err != nil {
		parsed, err = time.Parse("2006-01-02T15:04:05.999999999", s)
		if err != nil {
			return err
		}
	}
	t.Time = parsed
	return nil
}

// FlexInt / FlexInt64 兼容 Jackson 的宽松转换：数字或数字字符串都能解析。
type FlexInt int

func (f *FlexInt) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		return nil
	}
	raw := strings.Trim(string(data), `"`)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		// Jackson 允许 "10.0" 这类整数值的小数
		fv, ferr := strconv.ParseFloat(raw, 64)
		if ferr != nil {
			return fmt.Errorf("cannot parse %q as int", raw)
		}
		v = int(fv)
	}
	*f = FlexInt(v)
	return nil
}

func (f FlexInt) MarshalJSON() ([]byte, error) { return []byte(strconv.Itoa(int(f))), nil }

type FlexInt64 int64

func (f *FlexInt64) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		return nil
	}
	raw := strings.Trim(string(data), `"`)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		fv, ferr := strconv.ParseFloat(raw, 64)
		if ferr != nil {
			return fmt.Errorf("cannot parse %q as int64", raw)
		}
		v = int64(fv)
	}
	*f = FlexInt64(v)
	return nil
}

func (f FlexInt64) MarshalJSON() ([]byte, error) { return []byte(strconv.FormatInt(int64(f), 10)), nil }

// Round1 对应 Java 的 Math.round(value * 10) / 10：Math.round(x) = floor(x + 0.5)，
// 所以 .5 一律向上取整（负数也向 +∞），不能直接用 math.Round。
func Round1(value float64) float64 {
	return math.Floor(value*10+0.5) / 10
}

// Rint 对应 Java 的 Math.rint，仅用于「是否整数」的判断。
func Rint(value float64) float64 { return math.RoundToEven(value) }
