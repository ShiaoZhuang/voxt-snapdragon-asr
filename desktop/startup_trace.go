package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Startup diagnostics bypass the app log's UI subscribers, even if the UI
// thread is itself the one that is stalled. The launcher owns the log path.
var startupStage = func(string) {}

func traceWindowsStartup() func() {
	path := os.Getenv("VOXT_WINDOWS_STARTUP_LOG")
	if runtime.GOOS != "windows" || !filepath.IsAbs(path) {
		return func() {}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return func() {}
	}
	os.Stderr = file
	log.SetOutput(file)
	sink := log.New(file, "", log.Ldate|log.Ltime|log.Lmicroseconds)
	startupStage = func(stage string) { sink.Printf("startup stage=%s", stage) }
	sink.Printf("Voxt desktop started, pid %d", os.Getpid())
	watchdog := time.AfterFunc(8*time.Second, func() {
		stack := make([]byte, 256<<10)
		n := runtime.Stack(stack, true)
		sink.Printf("startup watchdog: UI initialization pending; goroutines (%d bytes):\n%s", n, stack[:n])
	})
	return func() { watchdog.Stop() }
}
