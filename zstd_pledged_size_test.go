package zstd

import (
	"bytes"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
)

func TestWriterSetPledgedSrcSize(t *testing.T) {
	incompressible := make([]byte, 256*1024)
	_, _ = rand.Read(incompressible)

	for _, tc := range []struct {
		name    string
		payload []byte
	}{
		{"empty", []byte{}},
		{"small", []byte("hello, zstd!\n")},
		{"low-ratio", incompressible},
		{"high-ratio", bytes.Repeat([]byte("datadog-zstd-"), 20000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := NewWriterLevel(&buf, BestSpeed)
			if err := w.SetPledgedSrcSize(int64(len(tc.payload))); err != nil {
				t.Fatalf("SetPledgedSrcSize: %v", err)
			}
			for off := 0; off < len(tc.payload); off += 32 * 1024 {
				if _, err := w.Write(tc.payload[off:min(off+32*1024, len(tc.payload))]); err != nil {
					t.Fatalf("Write: %v", err)
				}
			}
			if err := w.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}

			wantCap := max(len(tc.payload), 1)
			if hint, found := decompressSizeHint(buf.Bytes()); !found || hint != wantCap {
				t.Fatalf("hint = (%d, %v), want (%d, true)", hint, found, wantCap)
			}
			out, err := Decompress(nil, buf.Bytes())
			if err != nil || !bytes.Equal(out, tc.payload) || cap(out) != wantCap {
				t.Fatalf("Decompress: err=%v len=%d cap=%d want len=%d cap=%d", err, len(out), cap(out), len(tc.payload), wantCap)
			}
		})
	}
}

func TestWriterSetPledgedSrcSizeErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pledged int64
		write   []byte
	}{
		{"short", 1024, bytes.Repeat([]byte("a"), 512)},
		{"zero-written", 1024, nil},
		{"long", 100, bytes.Repeat([]byte("a"), 200)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := NewWriterLevel(&buf, BestSpeed)
			if err := w.SetPledgedSrcSize(tc.pledged); err != nil {
				t.Fatalf("SetPledgedSrcSize: %v", err)
			}
			var err error
			if len(tc.write) > 0 {
				_, err = w.Write(tc.write)
			}
			if closeErr := w.Close(); err == nil {
				err = closeErr
			}
			if err == nil || !strings.Contains(err.Error(), "Src size is incorrect") {
				t.Fatalf("err = %v, want Src size is incorrect", err)
			}
		})
	}

	var buf bytes.Buffer
	w := NewWriter(&buf)
	if err := w.SetPledgedSrcSize(-1); err == nil || w.Close() == nil {
		t.Fatal("expected error for negative size")
	}

	w = NewWriter(&buf)
	_, _ = w.Write([]byte("abc"))
	if err := w.SetPledgedSrcSize(3); err == nil || w.Close() == nil {
		t.Fatal("expected error calling SetPledgedSrcSize after Write")
	}

	w = NewWriter(&buf)
	_ = w.Close()
	if err := w.SetPledgedSrcSize(0); !errors.Is(err, errWriterClosed) {
		t.Fatalf("after Close: err = %v, want %v", err, errWriterClosed)
	}
}
