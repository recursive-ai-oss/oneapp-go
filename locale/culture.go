package locale

import (
	"math"
	"strconv"
	"strings"
	"time"
)

type cultureData struct {
	short, medium, long, full, monthYear string
	months, monthsAlone, monthsShort     [12]string
	days, daysShort, daysNarrowest       [7]string
	decimal, group, minus                string
	zero                                 rune
	indian                               bool
	firstDay                             int
}

// Culture is how one language and region writes dates and numbers, from the
// Unicode CLDR. The zero value is English as written in the United States. It
// is safe for concurrent use.
type Culture struct {
	tag  string
	data *cultureData
}

// CultureFor returns the culture closest to a language tag such as "de-CH" or
// "de_CH.UTF-8": the tag itself, else its language, else English.
func CultureFor(tag string) Culture {
	tag, _, _ = strings.Cut(tag, ".")
	tag, _, _ = strings.Cut(tag, "@")
	parts := strings.Split(strings.ReplaceAll(tag, "_", "-"), "-")
	lang := strings.ToLower(parts[0])
	if lang == "no" {
		lang = "nb"
	}
	var script, region string
	for _, p := range parts[1:] {
		switch len(p) {
		case 2:
			region = strings.ToUpper(p)
		case 4:
			script = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
		}
	}
	// Chinese is told apart by its script, which its region implies.
	if lang == "zh" && script != "Hans" && (script == "Hant" || region == "TW" || region == "HK" || region == "MO") {
		return Culture{"zh-Hant", cultures["zh-Hant"]}
	}
	if d := cultures[lang+"-"+region]; d != nil {
		return Culture{lang + "-" + region, d}
	}
	if d := cultures[lang]; d != nil {
		return Culture{lang, d}
	}
	return Culture{}
}

func (c Culture) get() *cultureData {
	if c.data == nil {
		return cultures["en"]
	}
	return c.data
}

// Tag is the tag of the culture in use, "en" for the zero value.
func (c Culture) Tag() string {
	if c.data == nil {
		return "en"
	}
	return c.tag
}

// DateStyle is how much of a date is written.
type DateStyle int

// The date styles, with their form in English (United States).
const (
	DateShort     DateStyle = iota // 12/11/2026
	DateMedium                     // Dec 11, 2026
	DateLong                       // December 11, 2026
	DateFull                       // Friday, December 11, 2026
	DateMonthYear                  // December 2026
)

// Date writes the day t names, in t's own time zone, in the Gregorian
// calendar; Thai counts years of the Buddhist era.
func (c Culture) Date(t time.Time, style DateStyle) string {
	d := c.get()
	pattern := d.short
	switch style {
	case DateMedium:
		pattern = d.medium
	case DateLong:
		pattern = d.long
	case DateFull:
		pattern = d.full
	case DateMonthYear:
		pattern = d.monthYear
	}
	return c.pattern(pattern, t)
}

// pattern expands a CLDR date pattern (UTS #35 part 4).
func (c Culture) pattern(p string, t time.Time) string {
	d := c.get()
	year := t.Year()
	if c.tag == "th" {
		year += 543
	}
	var b strings.Builder
	r := []rune(p)
	for i := 0; i < len(r); {
		ch := r[i]
		if ch == '\'' {
			// Quoted text; two quotes are one.
			for i++; i < len(r) && r[i] != '\''; i++ {
				b.WriteRune(r[i])
			}
			i++
			continue
		}
		n := 1
		for i+n < len(r) && r[i+n] == ch {
			n++
		}
		i += n
		switch ch {
		case 'y':
			// Two-digit years are written in full: a date a person reads
			// back should name its century.
			b.WriteString(c.digits(strconv.Itoa(year)))
		case 'M', 'L':
			m := int(t.Month()) - 1
			switch {
			case n >= 4 && ch == 'L':
				b.WriteString(d.monthsAlone[m])
			case n >= 4:
				b.WriteString(d.months[m])
			case n == 3:
				b.WriteString(d.monthsShort[m])
			default:
				b.WriteString(c.digits(pad(m+1, n)))
			}
		case 'd':
			b.WriteString(c.digits(pad(t.Day(), n)))
		case 'E', 'c':
			if n >= 4 {
				b.WriteString(d.days[t.Weekday()])
			} else {
				b.WriteString(d.daysShort[t.Weekday()])
			}
		case 'G':
			// The era, which dates of this one leave unsaid except in Thai.
			if c.tag == "th" {
				b.WriteString("พ.ศ.")
			}
		default:
			for range n {
				b.WriteRune(ch)
			}
		}
	}
	return b.String()
}

func pad(v, width int) string {
	s := strconv.Itoa(v)
	if len(s) < width {
		return "0" + s
	}
	return s
}

func (c Culture) digits(s string) string {
	zero := c.get().zero
	if zero == '0' {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return zero + r - '0'
		}
		return r
	}, s)
}

// maxDecimals is the most fraction digits Number writes.
const maxDecimals = 20

// Number writes v rounded to the given number of fraction digits (0 to 20),
// with the culture's group and decimal marks and digits. Infinities and NaN
// are written as strconv writes them.
func (c Culture) Number(v float64, decimals int) string {
	d := c.get()
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	s := strconv.FormatFloat(math.Abs(v), 'f', min(max(decimals, 0), maxDecimals), 64)
	whole, frac, _ := strings.Cut(s, ".")
	var groups []string
	size := 3
	for len(whole) > size {
		groups = append(groups, whole[len(whole)-size:])
		whole = whole[:len(whole)-size]
		if d.indian {
			size = 2
		}
	}
	var b strings.Builder
	// A value that rounds to zero has no sign.
	if math.Signbit(v) && strings.Trim(s, "0.") != "" {
		b.WriteString(d.minus)
	}
	b.WriteString(whole)
	for i := len(groups) - 1; i >= 0; i-- {
		b.WriteString(d.group)
		b.WriteString(groups[i])
	}
	if frac != "" {
		b.WriteString(d.decimal)
		b.WriteString(frac)
	}
	return c.digits(b.String())
}

// MonthName is a month's full name as a heading writes it.
func (c Culture) MonthName(m time.Month) string { return c.get().monthsAlone[(int(m)+11)%12] }

// WeekdayName is a day's full name.
func (c Culture) WeekdayName(d time.Weekday) string { return c.get().days[(int(d)%7+7)%7] }

// ShortWeekday is the shortest form of a day's name, for a calendar's column.
func (c Culture) ShortWeekday(d time.Weekday) string { return c.get().daysNarrowest[(int(d)%7+7)%7] }

// FirstWeekday is the day a week starts on in the culture's region.
func (c Culture) FirstWeekday() time.Weekday { return time.Weekday(c.get().firstDay) }

// Culture returns how the language writes dates and numbers.
func (s Strings) Culture() Culture { return CultureFor(s.lang) }

// Date writes a date as the language does; see [Culture.Date].
func (s Strings) Date(t time.Time, style DateStyle) string { return s.Culture().Date(t, style) }

// Number writes a number as the language does; see [Culture.Number].
func (s Strings) Number(v float64, decimals int) string { return s.Culture().Number(v, decimals) }
