package main

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"net/http"
)

const (
	sessionCookie = "alpshop_session"
	sessionHours  = 24
)

func sessionToken(r *http.Request) (string, error) {
	id := readCookie(r, sessionCookie)
	if len(id) != 64 {
		return "", nil
	}

	var token string
	err := db.QueryRowContext(r.Context(), `
		SELECT csrf_token FROM sessions WHERE id = ? AND expires_at > UTC_TIMESTAMP()`, id).Scan(&token)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return token, err
}

func pageSession(w http.ResponseWriter, r *http.Request) (string, error) {
	token, err := sessionToken(r)
	if token != "" || err != nil {
		return token, err
	}

	var random [64]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	id := hex.EncodeToString(random[:32])
	token = hex.EncodeToString(random[32:])
	_, err = db.ExecContext(r.Context(), `
		INSERT INTO sessions (id, csrf_token, expires_at)
		VALUES (?, ?, TIMESTAMPADD(HOUR, ?, UTC_TIMESTAMP()))`, id, token, sessionHours)
	if err != nil {
		return "", err
	}
	setCookie(w, r, sessionCookie, id, sessionHours*60*60)
	return token, nil
}

func checkFormToken(w http.ResponseWriter, r *http.Request, submitted string) bool {
	token, err := sessionToken(r)
	if err != nil {
		serverError(w, err)
		return false
	}
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(submitted)) != 1 {
		prefs := readPreferences(r)
		http.Error(w, translations[prefs.Language]["FormExpired"], http.StatusForbidden)
		return false
	}
	return true
}

func readCookie(r *http.Request, name string) string {
	cookie, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func setCookie(w http.ResponseWriter, r *http.Request, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   age,
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
}
