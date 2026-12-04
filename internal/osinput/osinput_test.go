package osinput

import "testing"

func TestParsePointerReadsRegistryStrings(t *testing.T) {
	got, err := parsePointer("12", "0")
	if err != nil {
		t.Fatal(err)
	}
	if got.Speed != 12 || got.Accel {
		t.Fatalf("got %+v; want speed 12 without acceleration", got)
	}

	got, err = parsePointer("10", "1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Speed != 10 || !got.Accel {
		t.Fatalf("got %+v; want speed 10 with acceleration", got)
	}
}

func TestParsePointerRejectsOutOfRange(t *testing.T) {
	for _, speed := range []string{"", "0", "21", "fast"} {
		if _, err := parsePointer(speed, "0"); err == nil {
			t.Fatalf("accepted MouseSensitivity %q", speed)
		}
	}
}
