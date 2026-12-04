package main

import (
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	nameCookie     = "alpshop_name"
	themeCookie    = "alpshop_theme"
	languageCookie = "alpshop_language"
	preferencesAge = 30 * 24 * 60 * 60
)

type preferences struct {
	Name     string
	Theme    string
	Language string
}

func readPreferences(r *http.Request) preferences {
	name, err := url.QueryUnescape(readCookie(r, nameCookie))
	if err != nil || !validDisplayName(name) {
		name = ""
	}
	theme := readCookie(r, themeCookie)
	if theme != "dark" {
		theme = "light"
	}
	language := readCookie(r, languageCookie)
	if language != "en" {
		language = "ru"
	}
	return preferences{Name: name, Theme: theme, Language: language}
}

func validDisplayName(name string) bool {
	return utf8.ValidString(name) && utf8.RuneCountInString(name) <= 40 &&
		strings.IndexFunc(name, unicode.IsControl) == -1
}

func preferencesHandler(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	prefs := readPreferences(r)
	message := translations[prefs.Language]["InvalidPreferences"]
	if err := r.ParseForm(); err != nil {
		http.Error(w, message, http.StatusBadRequest)
		return
	}
	if !checkFormToken(w, r, r.PostForm.Get("csrf_token")) {
		return
	}

	name := strings.TrimSpace(r.PostForm.Get("name"))
	theme := r.PostForm.Get("theme")
	language := r.PostForm.Get("language")
	if !validDisplayName(name) || (theme != "light" && theme != "dark") || (language != "ru" && language != "en") {
		http.Error(w, message, http.StatusBadRequest)
		return
	}
	nameAge := preferencesAge
	if name == "" {
		nameAge = -1
	}
	setCookie(w, r, nameCookie, url.QueryEscape(name), nameAge)
	setCookie(w, r, themeCookie, theme, preferencesAge)
	setCookie(w, r, languageCookie, language, preferencesAge)
	http.Redirect(w, r, "/#preferences", http.StatusSeeOther)
}
