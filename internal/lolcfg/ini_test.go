package lolcfg

import (
	"bytes"
	"testing"
)

func TestINISetExistingKeyTouchesOnlyThatValue(t *testing.T) {
	data := []byte("[General]\r\nHeight=1080\r\nWidth=1920\r\n")

	f, err := ParseINI(data)
	if err != nil {
		t.Fatalf("ParseINI: %v", err)
	}
	if v, ok := f.Get("General", "Height"); !ok || v != "1080" {
		t.Fatalf("Get = %q, %v; want 1080, true", v, ok)
	}
	if !f.Set("General", "Height", "1440") {
		t.Fatal("Set existing key returned false")
	}
	want := []byte("[General]\r\nHeight=1440\r\nWidth=1920\r\n")
	if got := f.Bytes(); !bytes.Equal(got, want) {
		t.Fatalf("Set changed more than the value\nwant %q\n got %q", want, got)
	}
	if f.Set("General", "Missing", "x") {
		t.Fatal("Set invented a key that the target file does not contain")
	}
}
