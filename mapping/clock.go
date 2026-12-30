package mapping

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed clock.json
var clockFile []byte

// clocks are how people write an hour. Twelve are the countries where most do it with AM and PM, as CLDR says.
var clocks = func() (out struct {
	Twelve  []string `json:"twelve"`
	AM      []string `json:"am"`
	PM      []string `json:"pm"`
	Minutes []string `json:"minutes"` // what goes between the hour and its minutes
	Around  []string `json:"around"`  // words that only say that it is an hour
}) {
	if err := json.Unmarshal(clockFile, &out); err != nil {
		panic(err) // embedded: the tests read it
	}
	return out
}()

// hourIn is how a country writes an hour: 7:30 PM or 19:30.
func hourIn(country string) string {
	if slices.Contains(clocks.Twelve, country) {
		return "3:04 PM"
	}
	return "15:04"
}

// Hour writes an hour with AM or PM, whatever the country. The function hour of an expression follows the engine's.
func Hour(t time.Time) string { return t.Format("3:04 PM") }

var clockText = func() *regexp.Regexp {
	any := func(list ...[]string) string {
		var out []string
		for _, w := range slices.Concat(list...) {
			out = append(out, regexp.QuoteMeta(w))
		}
		slices.SortFunc(out, func(a, b string) int { return len(b) - len(a) })
		return "(?:" + strings.Join(out, "|") + ")"
	}
	half, around := any(clocks.AM, clocks.PM), any(clocks.Around)
	return regexp.MustCompile(`^(?:` + around + `\.?\s*)?(` + half + `)?\s*(\d{1,2})(?:\s*` + any(clocks.Minutes) + `\s*(\d\d)(?::\d\d(?:\.\d+)?)?)?\s*(?:(` + half + `)\.?)?\s*(?:` + around + `\.?)?$`)
}()

// Minutes reads an hour as people write it, such as 7:30 PM, 7 p. m., 19:30, 19h30, 19.30 or 19:30 Uhr, as the minutes
// since midnight.
func Minutes(s string) (int, bool) {
	m := clockText.FindStringSubmatch(strings.Join(strings.Fields(strings.ToLower(s)), " "))
	if m == nil || m[1] != "" && m[4] != "" {
		return 0, false
	}
	h, _ := strconv.Atoi(m[2])
	past, _ := strconv.Atoi(m[3])
	half := m[1] + m[4]
	if h > 23 || past > 59 || half != "" && (h < 1 || h > 12) {
		return 0, false
	}
	if half != "" {
		h %= 12
	}
	if slices.Contains(clocks.PM, half) {
		h += 12
	}
	return h*60 + past, true
}
