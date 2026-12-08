package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
)

func main() {
	initLog()
	if wantsCLI(os.Args[1:]) {
		os.Exit(runCLI(os.Args[1:]))
	}
	runGUI()
}

func initLog() {
	const logName = "fuck.log"
	path := logName
	if dir, err := os.UserCacheDir(); err == nil {
		dir = filepath.Join(dir, "fuckbaiduyun")
		if mkErr := os.MkdirAll(dir, 0700); mkErr == nil {
			path = filepath.Join(dir, logName)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		log.SetFlags(log.LstdFlags)
		return
	}
	log.SetOutput(io.MultiWriter(os.Stdout, f))
	log.SetFlags(log.LstdFlags)
}
