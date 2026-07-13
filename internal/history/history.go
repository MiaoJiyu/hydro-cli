package history

import (
	"fmt"
	"os"
	"strconv"

	"hydro-cli/internal/submit"
)

// pageSize is the number of records shown per page in ListRecords.
const pageSize = 10

// ListRecords prints a paginated table of submission history. `page` is
// 1-indexed. If the page is out of range or history is empty, an
// appropriate message is printed and the process exits with status 1
// for out-of-range pages.
func ListRecords(page int) error {
	records, err := submit.LoadHistory()
	if err != nil {
		return err
	}
	if len(records) == 0 {
		fmt.Println("No history records.")
		return nil
	}

	total := len(records)
	totalPages := (total + pageSize - 1) / pageSize
	if page < 1 || page > totalPages {
		fmt.Fprintf(os.Stderr, "page %d out of range (1-%d)\n", page, totalPages)
		os.Exit(1)
	}

	start := (page - 1) * pageSize
	end := start + pageSize
	if end > total {
		end = total
	}
	pageRecords := records[start:end]

	fmt.Printf("%-34s %-8s %-10s\n", "RECORD_ID", "PID", "FILE_SIZE")
	for _, r := range pageRecords {
		fmt.Printf("%-34s %-8s %d Bytes\n", r.RecordID, r.PID, r.FileSize)
	}
	fmt.Printf("Page %d/%d\n", page, totalPages)
	return nil
}

// ShowDetail prints the full details of a single record identified by
// recordID. If the record cannot be found, the process exits with
// status 1.
func ShowDetail(recordID string) error {
	records, err := submit.LoadHistory()
	if err != nil {
		return err
	}
	for _, r := range records {
		if r.RecordID == recordID {
			fmt.Printf("Record ID:      %s\n", r.RecordID)
			fmt.Printf("PID:            %s\n", r.PID)
			fmt.Printf("Judging Status: %s (code %d)\n", r.JudgingStatus, r.StatusCode)
			fmt.Printf("Lang:           %s\n", r.Lang)
			fmt.Printf("File Size:      %d Bytes\n", r.FileSize)
			fmt.Printf("File Path:      %s\n", r.FilePath)
			fmt.Println("File Content:")
			fmt.Printf("---%s---\n", r.FileContent)
			return nil
		}
	}
	fmt.Printf("Record not found: %s\n", recordID)
	os.Exit(1)
	return nil
}

// ParsePageArg converts an arg into a page number. Numeric strings are
// treated as page numbers; non-numeric strings are treated as record IDs
// and trigger ShowDetail. The boolean return is true when the arg was a
// page number (caller should use the returned int), false when it was a
// record ID (caller should use ShowDetail).
func ParsePageArg(arg string) (page int, isPage bool, err error) {
	if arg == "" {
		return 1, true, nil
	}
	if _, perr := strconv.Atoi(arg); perr == nil {
		page, _ := strconv.Atoi(arg)
		return page, true, nil
	}
	return 0, false, nil
}
