package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteSingleLog(t *testing.T) {
	logger := NewFileLogger("test.log", int64(50), 2, false, NewNullLogEventEmitter(), NewNullLocker())
	for i := range 10 {
		fmt.Fprintf(logger, "this is a test %d\n", i)
	}
	logger.Close()
}

// TestChanLoggerDoubleClose verifies that Close() is safe to call multiple
// times. Previously this panicked via a channel double-close.
func TestChanLoggerDoubleClose(t *testing.T) {
	ch := make(chan []byte, 1)
	logger := NewChanLogger(ch)
	logger.Close()
	logger.Close() // must not panic
}

func TestSplitLogFile(t *testing.T) {
	files := splitLogFile(" test1.log, /dev/stdout, test2.log ")
	if len(files) != 3 {
		t.Error("Fail to split log file")
	}
	if files[0] != "test1.log" {
		t.Error("Fail to get first log file")
	}
	if files[1] != "/dev/stdout" {
		t.Error("Fail to get second log file")
	}
	if files[2] != "test2.log" {
		t.Error("Fail to get third log file")
	}

}

// The size of the timestamped file decides when to rotate, not the size of a
// file with the plain name, which may be missing or left from another setting.
func TestTimestampedLogRotation(t *testing.T) {
	tests := []struct {
		name string
		base string // content of the file with the plain name, "" if there is none
	}{
		{"no plain file", ""},
		{"small plain file", "x"},
		{"large plain file", "more than ten bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name := filepath.Join(t.TempDir(), "program.log")
			if tt.base != "" {
				if err := os.WriteFile(name, []byte(tt.base), 0o666); err != nil {
					t.Fatal(err)
				}
			}
			// The logger continues this file, so the next one gets another name.
			first := name + ".2020-01-01T00-00-00"
			if err := os.WriteFile(first, []byte("old\n"), 0o666); err != nil {
				t.Fatal(err)
			}

			l := NewFileLogger(name, 10, 10, true, NewNullLogEventEmitter(), NewNullLocker())
			defer l.Close()
			for _, s := range []string{"fill it up\n", "a\n", "b\n"} {
				if _, err := l.Write([]byte(s)); err != nil {
					t.Fatalf("write %q: %v", s, err)
				}
			}

			files := l.getTimestampedFiles()
			if len(files) != 2 {
				t.Fatalf("got timestamped files %v, want two", files)
			}
			for i, want := range []string{"old\nfill it up\n", "a\nb\n"} {
				got, err := os.ReadFile(files[i])
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != want {
					t.Errorf("%s contains %q, want %q", files[i], got, want)
				}
			}
		})
	}
}
