package main

import (
	"regexp"
	"strings"
)

type Appearance struct {
	Theme  int
	Colors [5]string
	Custom [5]CustomPalette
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

type CustomPalette struct {
	BG, Panel, Text string
	Radius          int
	Enabled         bool
}

func customTheme(i int, accent string, c CustomPalette) string {
	if i < 0 || i >= 5 || c.Radius < 0 || c.Radius > 32 || !colorPattern.MatchString(accent) || !colorPattern.MatchString(c.BG) || !colorPattern.MatchString(c.Panel) || !colorPattern.MatchString(c.Text) {
		return "Проверь цвета и скругление"
	}
	mu.Lock()
	defer mu.Unlock()
	old := options.Appearance
	options.Appearance.Custom[i] = c
	if !c.Enabled {
		accent = ""
	}
	if err := themeLocked(i, accent); err != "" {
		options.Appearance = old
		return err
	}
	return ""
}
