package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxPDFSize       = 8 * 1024 * 1024
	maxPDFUploadSize = maxPDFSize + 64*1024 // место для полей и заголовков multipart
)

type productPDF struct {
	ID       int64
	FileName string
}

func listProductPDFs(ctx context.Context, productID int) ([]productPDF, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, file_name FROM product_pdfs WHERE product_id = ? ORDER BY id DESC`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []productPDF
	for rows.Next() {
		var file productPDF
		if err := rows.Scan(&file.ID, &file.FileName); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

func uploadPDFHandler(w http.ResponseWriter, r *http.Request) {
	labels := translations[readPreferences(r).Language]
	productID, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || productID <= 0 {
		http.Error(w, labels["InvalidProduct"], http.StatusBadRequest)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxPDFUploadSize)
	if err := r.ParseMultipartForm(maxPDFSize); err != nil {
		var sizeError *http.MaxBytesError
		if errors.As(err, &sizeError) {
			http.Error(w, labels["PDFTooLarge"], http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, labels["InvalidUpload"], http.StatusBadRequest)
		return
	}
	defer r.MultipartForm.RemoveAll()
	if !checkFormToken(w, r, r.PostForm.Get("csrf_token")) {
		return
	}

	file, header, err := r.FormFile("pdf")
	if err != nil {
		http.Error(w, labels["InvalidPDF"], http.StatusBadRequest)
		return
	}
	defer file.Close()
	if header.Size > maxPDFSize {
		http.Error(w, labels["PDFTooLarge"], http.StatusRequestEntityTooLarge)
		return
	}

	name := path.Base(strings.ReplaceAll(header.Filename, `\`, "/"))
	content, err := io.ReadAll(file)
	if err != nil {
		serverError(w, err)
		return
	}
	if !validPDF(name, content) {
		http.Error(w, labels["InvalidPDF"], http.StatusBadRequest)
		return
	}

	result, err := db.ExecContext(r.Context(), `
		INSERT INTO product_pdfs (product_id, file_name, content)
		SELECT id, ?, ? FROM products WHERE id = ?`, name, content, productID)
	if err != nil {
		serverError(w, err)
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		serverError(w, err)
		return
	}
	if count == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/product?id=%d#documents", productID), http.StatusSeeOther)
}

func validPDF(name string, content []byte) bool {
	return utf8.ValidString(name) && utf8.RuneCountInString(name) <= 255 &&
		strings.IndexFunc(name, unicode.IsControl) == -1 && strings.EqualFold(path.Ext(name), ".pdf") &&
		http.DetectContentType(content) == "application/pdf" &&
		bytes.HasSuffix(bytes.TrimRight(content, "\x00\t\n\f\r "), []byte("%%EOF"))
}

func downloadPDFHandler(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}

	var name string
	var content []byte
	err = db.QueryRowContext(r.Context(), "SELECT file_name, content FROM product_pdfs WHERE id = ?", id).
		Scan(&name, &content)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(content))
}
