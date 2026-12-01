package job

import (
	"bufio"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func saveDone(output, ss string) error {
	name := filepath.Join(output, doneName)
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer file.Close()

	if _, err := file.WriteString(filepath.Clean(ss) + "\n"); err != nil {
		return err
	}
	log.Printf("save Done %s", ss)
	return nil
}

func delDone(output string) error {
	err := os.Remove(filepath.Join(output, doneName))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func loadDone(output string, done map[string]struct{}) error {
	if err := os.MkdirAll(output, 0755); err != nil {
		return err
	}

	name := filepath.Join(output, doneName)
	file, err := os.Open(name)
	if err != nil {
		if os.IsNotExist(err) {
			f, cerr := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
			if cerr != nil {
				return cerr
			}
			return f.Close()
		}
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		item := filepath.Clean(strings.TrimSpace(scanner.Text()))
		if item == "" {
			continue
		}
		done[item] = struct{}{}
		log.Printf("load Done %s", item)
	}
	return scanner.Err()
}
