package zstd

import (
	"bytes"
	"io/ioutil"
	"strings"
	"testing"
)

func checksumInput() []byte {
	return []byte(strings.Repeat("checksums are great, ", 200))
}

func TestCompressLevelChecksumEmpty(t *testing.T) {
	out, err := CompressLevelChecksum(nil, []byte{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Same bytes the zstd command line tool produces for an empty file.
	want := []byte{0x28, 0xb5, 0x2f, 0xfd, 0x24, 0x00, 0x01, 0x00, 0x00, 0x99, 0xe9, 0xd8, 0x51}
	if !bytes.Equal(out, want) {
		t.Fatalf("got %#v, want %#v", out, want)
	}
	dec, err := Decompress(nil, out)
	if err != nil {
		t.Fatal(err)
	}
	if len(dec) != 0 {
		t.Fatalf("expected empty output, got %d bytes", len(dec))
	}
}

func TestCompressLevelChecksumRoundTrip(t *testing.T) {
	src := checksumInput()
	plain, err := CompressLevel(nil, src, 3)
	if err != nil {
		t.Fatal(err)
	}
	sum, err := CompressLevelChecksum(nil, src, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(sum) != len(plain)+4 {
		t.Fatalf("checksum frame is %d bytes, plain frame is %d, want a difference of 4", len(sum), len(plain))
	}
	dec, err := Decompress(nil, sum)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dec, src) {
		t.Fatal("round trip mismatch")
	}
}

func TestCompressLevelChecksumDetectsCorruption(t *testing.T) {
	src := checksumInput()
	sum, err := CompressLevelChecksum(nil, src, 3)
	if err != nil {
		t.Fatal(err)
	}
	// The checksum is the last 4 bytes of the frame, so flipping one of them
	// leaves the compressed data intact and only the checksum can catch it.
	sum[len(sum)-1] ^= 0xff
	if _, err := Decompress(nil, sum); err == nil {
		t.Fatal("expected a checksum error from Decompress")
	}
	r := NewReader(bytes.NewReader(sum))
	defer r.Close()
	if _, err := ioutil.ReadAll(r); err == nil {
		t.Fatal("expected a checksum error from the stream reader")
	}
}

func TestCtxCompressLevelChecksum(t *testing.T) {
	src := checksumInput()
	c := NewCtx()

	before, err := c.CompressLevel(nil, src, 3)
	if err != nil {
		t.Fatal(err)
	}
	sum, err := c.CompressLevelChecksum(nil, src, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(sum) != len(before)+4 {
		t.Fatalf("checksum frame is %d bytes, plain frame is %d, want a difference of 4", len(sum), len(before))
	}
	dec, err := c.Decompress(nil, sum)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dec, src) {
		t.Fatal("round trip mismatch")
	}

	// The context must not keep the checksum setting for later calls.
	after, err := c.CompressLevel(nil, src, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("CompressLevel output changed after CompressLevelChecksum")
	}

	sum[len(sum)-1] ^= 0xff
	if _, err := c.Decompress(nil, sum); err == nil {
		t.Fatal("expected a checksum error")
	}
}

func TestStreamSetChecksum(t *testing.T) {
	src := checksumInput()
	compress := func(checksum bool) []byte {
		var buf bytes.Buffer
		w := NewWriterLevel(&buf, 3)
		if checksum {
			if err := w.SetChecksum(true); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := w.Write(src); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}

	plain := compress(false)
	sum := compress(true)
	if len(sum) != len(plain)+4 {
		t.Fatalf("checksum stream is %d bytes, plain stream is %d, want a difference of 4", len(sum), len(plain))
	}

	r := NewReader(bytes.NewReader(sum))
	dec, err := ioutil.ReadAll(r)
	r.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dec, src) {
		t.Fatal("round trip mismatch")
	}

	sum[len(sum)-1] ^= 0xff
	r = NewReader(bytes.NewReader(sum))
	defer r.Close()
	if _, err := ioutil.ReadAll(r); err == nil {
		t.Fatal("expected a checksum error from the stream reader")
	}
	if _, err := Decompress(nil, sum); err == nil {
		t.Fatal("expected a checksum error from Decompress")
	}
}

func TestStreamSetChecksumDisable(t *testing.T) {
	compress := func(toggle bool) []byte {
		var buf bytes.Buffer
		w := NewWriterLevel(&buf, 3)
		if toggle {
			if err := w.SetChecksum(true); err != nil {
				t.Fatal(err)
			}
			if err := w.SetChecksum(false); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := w.Write(checksumInput()); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	if got, want := compress(true), compress(false); !bytes.Equal(got, want) {
		t.Fatalf("disabling the checksum again changed the output: %d bytes, want %d", len(got), len(want))
	}
}
