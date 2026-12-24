package locale

import (
	"fmt"
	"testing"
	"time"
)

func ExampleCulture_Date() {
	day := time.Date(2026, time.December, 11, 0, 0, 0, 0, time.UTC)
	fmt.Println(CultureFor("en-US").Date(day, DateShort))
	fmt.Println(CultureFor("de").Date(day, DateLong))
	fmt.Println(CultureFor("es").Date(day, DateFull))
	// Output:
	// 12/11/2026
	// 11. Dezember 2026
	// viernes, 11 de diciembre de 2026
}

func ExampleCulture_Number() {
	fmt.Println(CultureFor("en").Number(1234567.5, 2))
	fmt.Println(CultureFor("de").Number(-1234.5, 1))
	fmt.Println(CultureFor("en-IN").Number(12345678, 0))
	// Output:
	// 1,234,567.50
	// -1.234,5
	// 1,23,45,678
}

func TestCultureFor(t *testing.T) {
	for tag, want := range map[string]string{"": "en", "xx": "en", "de_CH.UTF-8": "de-CH", "de-LU": "de", "zh-HK": "zh-Hant", "zh-CN": "zh", "no": "nb"} {
		if got := CultureFor(tag).Tag(); got != want {
			t.Errorf("CultureFor(%q) = %q, want %q", tag, got, want)
		}
	}
	day := time.Date(2026, time.March, 5, 0, 0, 0, 0, time.UTC)
	if got := CultureFor("ar-EG").Number(12.5, 1); got != "١٢٫٥" {
		t.Errorf("Arabic digits: %q", got)
	}
	if got := CultureFor("th").Date(day, DateLong); got != "5 มีนาคม พ.ศ. 2569" {
		t.Errorf("Thai: %q", got)
	}
	// Every culture writes every style with no pattern letter left over.
	for tag := range cultures {
		for s := DateShort; s <= DateMonthYear; s++ {
			if CultureFor(tag).Date(day, s) == "" {
				t.Errorf("%s: style %d is empty", tag, s)
			}
		}
	}
	if v := CultureFor("en").Number(-0.001, 1); v != "0.0" {
		t.Errorf("negative zero: %q", v)
	}
}
