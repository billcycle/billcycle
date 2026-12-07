// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package utils

import (
	"strconv"
	"strings"
	"time"
)

// Locale is the language a person reads, with the country they read it in
// where that is known: "en", "es-MX", "pt-BR". The language gives the words
// and the country how numbers, amounts and days are written, as Mexico
// writes 1,234.50 where Spain writes 1234,50 in the same Spanish. It is a
// language tag as browsers take one, so that a page given it writes them
// alike.
type Locale string

// English is what BillCycle is written in, and what stands in for a language
// it does not write in.
const English Locale = "en"

// LocaleOf is language as it is read in country, a country's two letters or
// "" for one that is not known. English is written one way everywhere, days
// as Settings › General says, and a language that names its country itself,
// as pt-BR does, is written as it is there.
func LocaleOf(language, country string) Locale {
	switch {
	case language == "":
		return English
	case country == "" || language == string(English) || strings.Contains(language, "-"):
		return Locale(language)
	}
	return Locale(language + "-" + country)
}

// Language is the locale's language alone, by which its words are kept:
// "es" for es-MX, and "pt-BR" for pt-BR.
func (l Locale) Language() string {
	if language, _, ok := strings.Cut(string(l), "-"); ok && (styles[Locale(language)] != nil || language == string(English)) {
		return language
	}
	return string(l)
}

// style is how one language is written, in one country or in every one that
// has no way of its own (locale_table.go).
type style struct {
	// decimal and group are the marks of a number: "," and "." in German.
	// least is how many figures must stand before the first group mark for
	// any to be written: 2 in Spain, which writes 1234,50 and 12.345,50.
	decimal, group string
	least          int
	// moneyDecimal and moneyGroup are the marks of an amount of money,
	// which a few countries write with marks of its own. money is where an
	// amount's sign and its number go, S and N, and below the same for an
	// amount below zero, with its minus; signs are each currency's sign,
	// with the space that parts it from the number.
	moneyDecimal, moneyGroup string
	money, below             string
	signs                    map[string]string
	percent                  string
	// The days, each a pattern of {d}, {m}, {y} and {w}: "9 dic", "9 dic
	// 2026", "9 de diciembre de 2026", "miércoles, 9 de diciembre" and
	// "diciembre de 2026". A month's name may change with what stands beside
	// it, as in Polish.
	short, medium, long, weekday, month       string
	shortMonths, longMonths, months, weekdays []string
	// time is the time of day, a pattern of {h} or {hh}, {mm} and {p}, the
	// half of the day where one is said (halves); at puts a time after a
	// day: "{day} à {time}".
	time   string
	halves []string
	at     string
	// units are the lengths of time by their unit, "second" to "day", each
	// in the forms Form chooses among: "{n} minuta | {n} minuty | {n} minut".
	units map[string]string
}

// style is how l is written, or nil for English, which is written by hand
// (Money, WriteDay), and for a language BillCycle does not write in.
func (l Locale) style() *style {
	if s, ok := styles[l]; ok {
		return s
	}
	return styles[Locale(l.Language())]
}

// number is a whole number of units with so many of its last digits after
// the decimal mark: 123450 with 2 is "1.234,50".
func (s *style) number(n int64, places int, decimal, group string) string {
	digits := strconv.FormatInt(n, 10)
	if len(digits) <= places {
		digits = strings.Repeat("0", places-len(digits)+1) + digits
	}
	whole, part := digits[:len(digits)-places], digits[len(digits)-places:]
	if len(whole) >= 3+s.least {
		for i := len(whole) - 3; i > 0; i -= 3 {
			whole = whole[:i] + group + whole[i:]
		}
	}
	if part == "" {
		return whole
	}
	return whole + decimal + part
}

// Money is an amount in minor units of currency as l writes it: "1.038,69 €"
// in German and "$1,038.69" to a reader of Spanish in the United States,
// with the minus sign (U+2212) the pages write before one below zero, where
// l puts it. A currency BillCycle does not offer is written with its code.
func (l Locale) Money(minor int64, currency string) string {
	s := l.style()
	if s == nil {
		return Money(minor, currency)
	}
	pattern := s.money
	if minor < 0 {
		pattern, minor = s.below, -minor
	}
	sign, ok := s.signs[currency]
	switch {
	case ok:
	case strings.HasPrefix(s.money, "S"):
		sign = currency + "\u00a0"
	default:
		sign = "\u00a0" + currency
	}
	number := s.number(minor, CurrencyPlaces(currency), s.moneyDecimal, s.moneyGroup)
	return strings.NewReplacer("-", "\u2212", "S", sign, "N", number).Replace(pattern)
}

// Thousandths is a number kept in thousandths as l writes it, with the
// places it needs and no more: "2,5", "1.250".
func (l Locale) Thousandths(n int64) string {
	s := l.style()
	if s == nil {
		return Thousandths(n)
	}
	places := 3
	for places > 0 && n%10 == 0 {
		n, places = n/10, places-1
	}
	return s.number(n, places, s.decimal, s.group)
}

// Typed is a number kept as it was typed, in digits with a point ("-3.50"),
// with l's decimal mark in place of the point and every digit as it was:
// "-3,50". Anything else is left as it is.
func (l Locale) Typed(number string) string {
	s := l.style()
	whole, places, parted := strings.Cut(number, ".")
	if _, err := strconv.ParseInt(whole+places, 10, 64); s == nil || !parted || err != nil {
		return number
	}
	return whole + s.decimal + places
}

// Percent is a rate in thousandths of a percent as l writes it: "9,975 %".
func (l Locale) Percent(thousandths int) string {
	s := l.style()
	if s == nil {
		return Percent(thousandths)
	}
	return strings.Replace(s.percent, "N", l.Thousandths(int64(thousandths)), 1)
}

// Day is a day kept as 2026-12-07 with its year, as l writes one: "7 déc.
// 2026". English writes it in format, one of the date formats Settings ›
// General offers; every other language its own way. What is not a day is left
// as it is, as it is by each of the ways below.
func (l Locale) Day(format, day string) string {
	return l.written(day, func(s *style) (string, []string) { return s.medium, s.shortMonths },
		func(day string) string { return WriteDay(format, day) })
}

// LongDay is a day as a letter writes it, with its weekday and without its
// year: "mardi 22 décembre".
func (l Locale) LongDay(day string) string {
	return l.written(day, func(s *style) (string, []string) { return s.weekday, s.longMonths }, LongDay)
}

// FullDay is a day as a letter writes one in the past, with its year and
// without its weekday: "14 novembre 2026".
func (l Locale) FullDay(day string) string {
	return l.written(day, func(s *style) (string, []string) { return s.long, s.longMonths }, FullDay)
}

// MonthDay is a day short and without its year, as a subject line writes it:
// "14 nov.".
func (l Locale) MonthDay(day string) string {
	return l.written(day, func(s *style) (string, []string) { return s.short, s.shortMonths }, MonthDay)
}

// ShortDay is a day short and with its year, as a note beside a document's
// line writes it: "1 janv. 2027".
func (l Locale) ShortDay(day string) string {
	return l.written(day, func(s *style) (string, []string) { return s.medium, s.shortMonths }, ShortDay)
}

// Month is the month on falls in, with its year: "décembre 2026".
func (l Locale) Month(on time.Time) string {
	s := l.style()
	if s == nil {
		return on.Format("January 2006")
	}
	return s.day(s.month, s.months, on)
}

// MonthName is the month on falls in by its name alone: "décembre", and in
// Japanese and Chinese, which number them, "12月".
func (l Locale) MonthName(on time.Time) string {
	s := l.style()
	if s == nil {
		return on.Month().String()
	}
	name := s.months[on.Month()-1]
	if strings.HasSuffix(s.month, "{m}月") {
		name += "月"
	}
	return name
}

// Time is the time of day at reads on the clock it is in: "15:04", or "3:04
// PM" in English.
func (l Locale) Time(at time.Time) string {
	s := l.style()
	if s == nil {
		return at.Format("3:04 PM")
	}
	hour, half := at.Hour(), ""
	if len(s.halves) == 2 {
		half = s.halves[hour/12]
		hour = (hour+11)%12 + 1
	}
	return strings.NewReplacer("{hh}", at.Format("15")[:2-len(strconv.Itoa(hour))]+strconv.Itoa(hour), "{h}", strconv.Itoa(hour),
		"{mm}", at.Format("04"), "{p}", half).Replace(s.time)
}

// At is day and the time at reads, day as one of the ways above wrote it:
// "14 novembre 2026 à 15:04".
func (l Locale) At(day string, at time.Time) string {
	s := l.style()
	if s == nil {
		return day + " at " + l.Time(at)
	}
	return strings.NewReplacer("{day}", day, "{time}", l.Time(at)).Replace(s.at)
}

// written is day, kept as 2026-12-07, by the pattern and the months' names
// of a style that how picks, and in English by english.
func (l Locale) written(day string, how func(*style) (string, []string), english func(string) string) string {
	s := l.style()
	if s == nil {
		return english(day)
	}
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	pattern, months := how(s)
	return s.day(pattern, months, d)
}

// day is on by pattern, its month by its name in months.
func (s *style) day(pattern string, months []string, on time.Time) string {
	return strings.NewReplacer("{d}", strconv.Itoa(on.Day()), "{m}", months[on.Month()-1], "{y}", strconv.Itoa(on.Year()),
		"{w}", s.weekdays[on.Weekday()]).Replace(pattern)
}
