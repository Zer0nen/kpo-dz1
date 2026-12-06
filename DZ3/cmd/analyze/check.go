package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode/utf8"
)

const maxEntries = 500
const maxUncompressed = 20 << 20

func inspect(filename string, data []byte) (bool, []string) {
	if len(data) == 0 {
		return false, []string{"Файл пуст."}
	}
	if strings.EqualFold(path.Ext(filename), ".zip") {
		return inspectZip(data)
	}
	if !sourceName(filename) {
		return false, []string{"Ожидается ZIP или исходник с расширением Go, C, C++, Python, Java, JS, TS, C#, Kotlin, Rust, Ruby или PHP."}
	}
	if !sourceText(data) {
		return false, []string{"В исходнике нет непустого текста UTF-8."}
	}
	return true, []string{"Обнаружен непустой текстовый исходник.", "Эвристика проверяет структуру, синтаксис и зависимости не проверяются."}
}

func inspectZip(data []byte) (bool, []string) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false, []string{"ZIP повреждён или содержит недопустимые пути."}
	}
	if len(reader.File) > maxEntries {
		return false, []string{"В ZIP больше 500 записей."}
	}
	remaining := int64(maxUncompressed)
	files := 0
	sources := 0
	for _, entry := range reader.File {
		name := strings.TrimSuffix(entry.Name, "/")
		if name == "" || name == "." || path.IsAbs(name) || path.Clean(name) != name || name == ".." ||
			strings.HasPrefix(name, "../") || strings.ContainsAny(name, "\\:\x00") {
			return false, []string{"ZIP содержит недопустимые пути."}
		}
		if entry.FileInfo().IsDir() {
			continue
		}
		if !entry.Mode().IsRegular() {
			return false, []string{"ZIP содержит ссылку или специальный файл."}
		}
		if entry.UncompressedSize64 > uint64(remaining) {
			return false, []string{"Объём распакованных данных превышает 20 МиБ."}
		}
		file, err := entry.Open()
		if err != nil {
			return false, []string{"Не удалось прочитать файл из ZIP."}
		}
		limit := io.LimitReader(file, remaining+1)
		var size int64
		if sourceName(name) {
			source, readErr := io.ReadAll(limit)
			size, err = int64(len(source)), readErr
			if sourceText(source) {
				sources++
			}
		} else {
			size, err = io.Copy(io.Discard, limit)
		}
		closeErr := file.Close()
		if err != nil || closeErr != nil {
			return false, []string{"Не удалось проверить целостность ZIP."}
		}
		if size > remaining {
			return false, []string{"Объём распакованных данных превышает 20 МиБ."}
		}
		remaining -= size
		files++
	}
	details := []string{fmt.Sprintf("Файлов в ZIP: %d. Непустых исходников: %d.", files, sources)}
	if sources == 0 {
		return false, append(details, "В архиве нет подходящих файлов с исходным кодом.")
	}
	return true, append(details, "Эвристика проверяет структуру, синтаксис и зависимости не проверяются.")
}

func sourceName(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".go", ".c", ".cc", ".cpp", ".cxx", ".py", ".java", ".js", ".ts", ".cs", ".kt", ".rs", ".rb", ".php":
		return true
	default:
		return false
	}
}

func sourceText(data []byte) bool {
	return utf8.Valid(data) && bytes.IndexByte(data, 0) < 0 && len(bytes.TrimSpace(data)) > 0
}
