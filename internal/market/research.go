package market

import "time"

// ResearchCalendar parses the public weekly JSON calendar used by quote cards.
func ResearchCalendar(body []byte, from, until time.Time) ([]MacroEvent, bool) {
	return parseWeeklyCalendar(body, from, until)
}

func EconomicCalendarURL(from, until time.Time) string {
	return "https://economic-calendar.tradingview.com" + macroCalendarPath(from, until)
}

func ParseEconomicCalendar(body []byte, from, until time.Time) ([]MacroEvent, bool) {
	return parseMacroCalendar(body, from, until)
}
