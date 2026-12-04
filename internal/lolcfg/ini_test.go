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

func TestINIKeepsBOM(t *testing.T) {
	data := []byte{0xEF, 0xBB, 0xBF}
	data = append(data, []byte("[General]\nHeight=1080\n")...)
	f, err := ParseINI(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Bytes(); !bytes.Equal(got, data) {
		t.Fatalf("BOM was lost or duplicated:\nwant %q\n got %q", data, got)
	}
	if !f.Set("General", "Height", "1440") {
		t.Fatal("Set failed")
	}
	got := f.Bytes()
	if !bytes.HasPrefix(got, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("Set dropped the BOM")
	}
	if !bytes.Contains(got, []byte("Height=1440")) {
		t.Fatalf("Set did not update the value: %q", got)
	}
}

func TestINIGetAndEntriesStripInlineComments(t *testing.T) {
	data := []byte("[General]\nHeight=1080 ; tuned on 1440p\nWidth=1920#1\n")
	f, err := ParseINI(data)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := f.Get("General", "Height"); !ok || v != "1080" {
		t.Fatalf("Get with inline comment = %q, %v; want 1080, true", v, ok)
	}
	// A '#' that is not preceded by whitespace is part of the value.
	if v, ok := f.Get("General", "Width"); !ok || v != "1920#1" {
		t.Fatalf("Get with # in value = %q, %v; want 1920#1, true", v, ok)
	}
	entries := f.Entries()
	if len(entries) != 2 {
		t.Fatalf("Entries = %+v; want two entries", entries)
	}
	if entries[0].Value != "1080" {
		t.Fatalf("Entries value with comment = %q; want 1080", entries[0].Value)
	}
}

func TestINISetKeepsLeadingWhitespaceAndInlineComment(t *testing.T) {
	data := []byte("[General]\r\n  Height =  1080 ; tuned on 1440p\r\nWidth= 1920   \r\n")
	f, err := ParseINI(data)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Set("General", "Height", "1440") {
		t.Fatal("Set failed")
	}
	if !f.Set("General", "Width", "2560") {
		t.Fatal("Set failed")
	}
	want := []byte("[General]\r\n  Height =  1440 ; tuned on 1440p\r\nWidth= 2560   \r\n")
	if got := f.Bytes(); !bytes.Equal(got, want) {
		t.Fatalf("Set did not preserve formatting\nwant %q\n got %q", want, got)
	}
}
