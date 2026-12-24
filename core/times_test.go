package core

import (
	"encoding/json"
	"os"
	"sync"
	"testing"
	"time"
)

// PARFAIT_TIMES=<file> appends, for every export the invariant checks, how
// long each of its steps took (one JSON object per line: test, step,
// seconds), to tell where a seed's time goes.
var timesFile struct {
	sync.Mutex
	f *os.File
}

// stepTimer starts a step of the test and returns the function that ends it.
func stepTimer(t *testing.T, step string) func() {
	path := os.Getenv("PARFAIT_TIMES")
	if path == "" {
		return func() {}
	}
	start := time.Now()
	return func() {
		line, _ := json.Marshal(struct {
			Test    string  `json:"test"`
			Step    string  `json:"step"`
			Seconds float64 `json:"seconds"`
		}{t.Name(), step, time.Since(start).Seconds()})
		timesFile.Lock()
		defer timesFile.Unlock()
		if timesFile.f == nil {
			f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
			if err != nil {
				t.Errorf("PARFAIT_TIMES: %v", err)
				return
			}
			timesFile.f = f
		}
		_, _ = timesFile.f.Write(append(line, '\n'))
	}
}
