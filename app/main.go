package main

import (
	"database/sql"
	"embed"
	"html/template"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	_ "github.com/go-sql-driver/mysql" // драйвер MySQL (подключается "сам", поэтому через _)
)

type Product struct {
	ID          int
	Name        string
	Category    string
	Price       int
	Description string
}

// Шаблоны HTML лежат в папке templates и "вшиваются" прямо в программу
// при компиляции — благодаря этому не нужно отдельно копировать их в контейнер.
//
//go:embed templates/*.html
var templatesFS embed.FS

var (
	db        *sql.DB
	templates = template.Must(template.New("").Option("missingkey=error").ParseFS(templatesFS, "templates/*.html"))
)

func main() {
	dsn := os.Getenv("DB_USER") + ":" + os.Getenv("DB_PASSWORD") +
		"@tcp(" + os.Getenv("DB_HOST") + ":3306)/" + os.Getenv("DB_NAME") +
		"?charset=utf8mb4"

	var err error
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}

	for i := 1; i <= 30; i++ {
		if err = db.Ping(); err == nil {
			break
		}
		log.Println("жду базу данных...", err)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		log.Fatal("не удалось подключиться к базе: ", err)
	}
	log.Println("подключились к базе")
	if err := initSchema(); err != nil {
		log.Fatal("не удалось подготовить таблицы: ", err)
	}

	http.HandleFunc("GET /{$}", catalogHandler)
	http.HandleFunc("GET /product", productHandler)
	http.HandleFunc("POST /preferences", preferencesHandler)
	http.HandleFunc("POST /product/pdf", uploadPDFHandler)
	http.HandleFunc("GET /product/pdf/{id}", downloadPDFHandler)

	log.Println("сервер запущен на порту 8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func catalogHandler(w http.ResponseWriter, r *http.Request) {
	rows, err := db.QueryContext(r.Context(), "SELECT id, name, category, price, description FROM products ORDER BY id")
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()

	var products []Product
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.Price, &p.Description); err != nil {
			serverError(w, err)
			return
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}

	render(w, r, "catalog.html", products)
}

func productHandler(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil {
		http.Error(w, translations[readPreferences(r).Language]["InvalidProduct"], http.StatusBadRequest)
		return
	}

	var data struct {
		Product
		PDFs []productPDF
	}
	err = db.QueryRowContext(r.Context(), "SELECT id, name, category, price, description FROM products WHERE id = ?", id).
		Scan(&data.ID, &data.Name, &data.Category, &data.Price, &data.Description)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	data.PDFs, err = listProductPDFs(r.Context(), id)
	if err != nil {
		serverError(w, err)
		return
	}
	render(w, r, "product.html", data)
}

// render подставляет данные в HTML-шаблон и отправляет страницу клиенту.
// Заодно передаём в шаблон заголовки, которые добавил NGINX, —
// по ним на странице видно, что запрос действительно прошёл через прокси.
func render(w http.ResponseWriter, r *http.Request, name string, data any) {
	csrfToken, err := pageSession(w, r)
	if err != nil {
		serverError(w, err)
		return
	}
	prefs := readPreferences(r)
	page := struct {
		Data        any
		Preferences preferences
		Text        map[string]string
		CSRFToken   string
		RealIP      string
		Forwarded   string
	}{
		Data:        data,
		Preferences: prefs,
		Text:        translations[prefs.Language],
		CSRFToken:   csrfToken,
		RealIP:      r.Header.Get("X-Real-IP"),
		Forwarded:   r.Header.Get("X-Forwarded-For"),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := templates.ExecuteTemplate(w, name, page); err != nil {
		log.Println(err)
	}
}

func serverError(w http.ResponseWriter, err error) {
	log.Println(err)
	http.Error(w, "ошибка сервера", http.StatusInternalServerError)
}
