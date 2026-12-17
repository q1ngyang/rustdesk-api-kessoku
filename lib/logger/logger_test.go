package logger

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestFileRetentionDefaults(t *testing.T) {
	name := filepath.Join(t.TempDir(), "app.log")
	writer := fileLogger(Config{Path: name})
	defer writer.Close()
	if writer.MaxSize != 20 || writer.MaxBackups != 5 || writer.MaxAge != 14 {
		t.Fatalf("unsafe defaults %+v", writer)
	}
	info, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatalf("log readable outside owner %v", info.Mode())
	}
}

func TestLogRetentionAndRotation(t *testing.T) {
	dir := t.TempDir()
	expired := filepath.Join(dir, "app-2000-01-01T00-00-00.000.log")
	unrelated := filepath.Join(dir, "other.log")
	for _, name := range []string{expired, unrelated} {
		if err := os.WriteFile(name, []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writer := fileLogger(Config{Path: filepath.Join(dir, "app.log"), MaxSizeMB: 1, MaxBackups: 2, MaxAgeDays: 1, Compress: true})
	defer writer.Close()
	block := bytes.Repeat([]byte{'x'}, 600<<10)
	for range 6 {
		if _, err := writer.Write(block); err != nil {
			t.Fatal(err)
		}
		// Archive names have millisecond resolution.
		time.Sleep(4 * time.Millisecond)
	}
	until := time.Now().Add(5 * time.Second)
	for {
		archives, _ := filepath.Glob(filepath.Join(dir, "app-*.log*"))
		compressed, _ := filepath.Glob(filepath.Join(dir, "app-*.log.gz"))
		if len(compressed) == 2 && len(archives) == 2 {
			break
		}
		if time.Now().After(until) {
			t.Fatalf("expected two compressed backups, got %v", archives)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(expired); !os.IsNotExist(err) {
		t.Fatalf("expired log still present: %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(writer.Filename)
	if err != nil || info.Size() != int64(len(block)) {
		t.Fatalf("unexpected current block: %v %v", info, err)
	}
}
