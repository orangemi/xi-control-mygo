package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

type language string

const (
	chinese   language = "zh-CN"
	englishUS language = "en"
)

// Hardware and action handlers also compose status messages from independent
// labels, readings and units. Prefer the longest phrase over shorter labels.
var phrases = func() *strings.Replacer {
	keys := make([]string, 0, len(english))
	for k := range english {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int { return len(b) - len(a) })
	pairs := make([]string, 0, 2*len(keys))
	for _, k := range keys {
		pairs = append(pairs, k, english[k])
	}
	return strings.NewReplacer(pairs...)
}()

func (lang language) tr(s string) string {
	if lang != englishUS {
		return s
	}
	if result, ok := english[s]; ok {
		return result
	}
	return phrases.Replace(s)
}

func (a *panel) palette() palette {
	p := dark
	if a.light.Get() {
		p = bright
	}
	p.language = a.lang.Get()
	return p
}

func (p palette) dynamic(read func() string) ui.Element {
	return ui.Text(func() string { return p.tr(read()) })
}
