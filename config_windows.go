//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

func configFile(dir string) string {

	return filepath.Join(dir, "config.json")
}
func initConfig(path string) (Config, error) {
	b, e := os.ReadFile(path)
	if errors.Is(e, os.ErrNotExist) {
		c := defaults()
		if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return c, e
		}
		b, e = json.MarshalIndent(c, "", "  ")
		if e != nil {
			return c, e
		}
		if e = os.WriteFile(path, append(b, '\n'), 0600); e != nil {
			return c, e
		}
		return c, nil
	}
	if e != nil {
		return defaults(), e
	}
	return decodeConfig(b)
}
func watchConfig(path string, dst *atomic.Pointer[Config], done <-chan struct{}) {
	var previous []byte
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	lastErr := ""
	for {
		select {
		case <-done:
			return
		case <-tick.C:
			b, e := os.ReadFile(path)
			if e == nil && bytes.Equal(previous, b) {
				lastErr = ""
				continue
			}
			if e == nil {
				var c Config
				c, e = decodeConfig(b)
				if e == nil {
					previous = b
					dst.Store(&c)
					logConfig(c, path)
					lastErr = ""
					continue
				}
			}
			if e != nil && e.Error() != lastErr {
				lastErr = e.Error()
				log.Printf("config reload rejected (last valid retained): %v", e)
			}
		}
	}
}
