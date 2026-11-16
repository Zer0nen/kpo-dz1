package adapters

import (
	"encoding/csv"
	"os"
	"strconv"

	"pos/app"
)

func ExportCSV(path string, rows []app.ReportRow) error {
	records := [][]string{{"student_id", "name", "score", "mode", "complete", "missing"}}
	for _, row := range rows {
		records = append(records, []string{
			strconv.Itoa(row.StudentID), row.Name, strconv.FormatFloat(row.Result.Score, 'f', 2, 64),
			row.Mode, strconv.FormatBool(row.Result.Complete), strconv.Itoa(row.Result.Missing),
		})
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	err = csv.NewWriter(file).WriteAll(records)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}
