package main

import (
	"regexp"
	"strings"
)

type Appearance struct {
	Theme  int
	Colors [5]string
}

var colorPattern = regexp.MustCompile("^#[a-fA-F0-9]{6}$")

func changeTheme(index int, color string) string {
	mu.Lock()
	defer mu.Unlock()
	return themeLocked(index, color)
}
func themeLocked(index int, color string) string {
	if index < 0 || index >= 5 || color != "" && !colorPattern.MatchString(color) {
		return "Нужен цвет в формате #RRGGBB"
	}
	old := options.Appearance
	options.Appearance.Theme = index
	options.Appearance.Colors[index] = strings.ToUpper(color)
	if e := savePrefs(); e != "" {
		options.Appearance = old
		return e
	}
	return ""
}
