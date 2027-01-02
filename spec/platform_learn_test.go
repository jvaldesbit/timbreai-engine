package spec

import "testing"

func TestPlatformLearnCheck(t *testing.T) {
	good := "https://HOST/find?q={query}"
	for _, l := range []*PlatformLearn{nil, {}, {Signs: []string{"made by x"}, Search: []string{good}}} {
		if err := l.Check(); err != nil {
			t.Error(l, err)
		}
	}
	for _, l := range []*PlatformLearn{
		{Signs: []string{"made by x"}},
		{Search: []string{good}},
		{Signs: []string{"  x "}, Search: []string{good}},
		{Signs: []string{"made by x"}, Search: []string{"https://HOST/find"}},
		{Signs: []string{"made by x"}, Search: []string{"https://other.example/find?q={query}"}},
		{Signs: []string{"made by x"}, Search: []string{"https://HOST.other.example/find?q={query}"}},
	} {
		if l.Check() == nil {
			t.Errorf("accepted %+v", l)
		}
	}
}
