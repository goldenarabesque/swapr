package main

// appLang is the app language: "fr" or "en" (set at startup from Windows).
var appLang = "fr"

// version is replaced at build time (-ldflags "-X main.version=v1.0.0").
var version = "dev"

// L returns the text in the app language.
func L(fr, en string) string {
	if appLang == "en" {
		return en
	}
	return fr
}
