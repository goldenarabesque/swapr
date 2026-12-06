package main

// appLang est la langue de l'appli : "fr" ou "en" (fixée au démarrage d'après Windows).
var appLang = "fr"

// version est remplacée au moment de la compilation (-ldflags "-X main.version=v1.0.0").
var version = "dev"

// L renvoie le texte dans la langue de l'appli.
func L(fr, en string) string {
	if appLang == "en" {
		return en
	}
	return fr
}
