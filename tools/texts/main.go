// Command texts keeps the message catalog and texts.csv in sync.
//
//	go run ./tools/texts export [texts.csv]
//	go run ./tools/texts import [texts.csv]
package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"sort"
	"strconv"

	"nvt/internal/nvt"
)

const (
	defaultCSV      = "texts.csv"
	defaultMessages = "internal/nvt/messages.go"
)

func main() {
	command := "export"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	path := defaultCSV
	if len(os.Args) > 2 {
		path = os.Args[2]
	}

	var err error
	switch command {
	case "export":
		err = export(path)
	case "import":
		err = importCSV(path)
	default:
		err = fmt.Errorf("unknown command %q (use export or import)", command)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "texts:", err)
		os.Exit(1)
	}
}

func export(path string) error {
	catalog := nvt.Messages()
	ids := make([]string, 0, len(catalog))
	for id := range catalog {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	if err := w.Write([]string{"id", "zh-hans", "en"}); err != nil {
		return err
	}
	for _, id := range ids {
		msg := catalog[id]
		if err := w.Write([]string{id, msg.ZH, msg.EN}); err != nil {
			return err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	fmt.Printf("exported %d messages to %s\n", len(ids), path)
	return nil
}

func importCSV(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.FieldsPerRecord = 3
	rows, err := r.ReadAll()
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return fmt.Errorf("%s is empty", path)
	}
	if got := rows[0]; got[0] != "id" || got[1] != "zh-hans" || got[2] != "en" {
		return fmt.Errorf("unexpected header: expected id,zh-hans,en, got %v", got)
	}

	seen := map[string]bool{}
	entries := make([][3]string, 0, len(rows)-1)
	for i, row := range rows[1:] {
		id := row[0]
		if id == "" {
			return fmt.Errorf("line %d: empty id", i+2)
		}
		if seen[id] {
			return fmt.Errorf("line %d: duplicate id %q", i+2, id)
		}
		seen[id] = true
		entries = append(entries, [3]string{id, row[1], row[2]})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i][0] < entries[j][0] })

	var out []byte
	out = append(out, "package nvt\n\n"...)
	out = append(out, "// message holds both translations of a UI string.\n"...)
	out = append(out, "type message struct {\n\tZH string\n\tEN string\n}\n\n"...)
	out = append(out, "// messages is the message catalog. texts.csv is generated from it;\n"...)
	out = append(out, "// edit texts.csv and regenerate with: go run ./tools/texts import\n"...)
	out = append(out, "var messages = map[string]message{\n"...)
	for _, entry := range entries {
		out = append(out, fmt.Sprintf("\t%s: {ZH: %s, EN: %s},\n",
			strconv.Quote(entry[0]), strconv.Quote(entry[1]), strconv.Quote(entry[2]))...)
	}
	out = append(out, "}\n"...)

	if err := os.WriteFile(defaultMessages, out, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %d messages to %s\n", len(entries), defaultMessages)
	return nil
}
