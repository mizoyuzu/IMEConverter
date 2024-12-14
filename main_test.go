package main

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseEntries(t *testing.T) {
	data := []byte("!header\r\n! another header\nあ\t亜\nあ\t亜\nい\t&<>\n\t\na\tb\tc\nonlyone\n")
	got := parseEntries(data)
	want := []entry{
		{shortcut: "あ", phrase: "亜"},
		{shortcut: "い", phrase: "&<>"},
		{shortcut: "a", phrase: "b"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseEntries() = %#v, want %#v", got, want)
	}
}

func TestSplitext(t *testing.T) {
	cases := []struct {
		path, base, ext string
	}{
		{"output.plist", "output", ".plist"},
		{"foo", "foo", ""},
		{"a.", "a", "."},
		{".plist", ".plist", ""},
		{"...", "...", ""},
		{".a.plist", ".a", ".plist"},
		{"a.b/c", "a.b/c", ""},
		{"a.b/c.d", "a.b/c", ".d"},
	}
	for _, c := range cases {
		base, ext := splitext(c.path)
		if base != c.base || ext != c.ext {
			t.Errorf("splitext(%q) = (%q, %q), want (%q, %q)", c.path, base, ext, c.base, c.ext)
		}
	}
}

func TestWritePlist(t *testing.T) {
	var b strings.Builder
	err := writePlist(&b, []entry{{shortcut: "あ", phrase: "亜&<>\r\nx"}})
	if err != nil {
		t.Fatal(err)
	}
	want := plistHeader +
		"<plist version=\"1.0\">\n" +
		"<array>\n" +
		"\t<dict>\n" +
		"\t\t<key>phrase</key>\n" +
		"\t\t<string>亜&amp;&lt;&gt;\nx</string>\n" +
		"\t\t<key>shortcut</key>\n" +
		"\t\t<string>あ</string>\n" +
		"\t</dict>\n" +
		"</array>\n" +
		"</plist>\n"
	if b.String() != want {
		t.Fatalf("writePlist() =\n%q\nwant\n%q", b.String(), want)
	}
}

func TestWritePlistEmpty(t *testing.T) {
	var b strings.Builder
	if err := writePlist(&b, nil); err != nil {
		t.Fatal(err)
	}
	want := plistHeader + "<plist version=\"1.0\">\n<array/>\n</plist>\n"
	if b.String() != want {
		t.Fatalf("writePlist() = %q, want %q", b.String(), want)
	}
}

func TestWritePlistControlCharacter(t *testing.T) {
	err := writePlist(io.Discard, []entry{{shortcut: "a", phrase: "bad\x01"}})
	if err == nil || err.Error() != "strings can't contain control characters; use bytes instead" {
		t.Fatalf("writePlist() error = %v", err)
	}
}

func TestConvertSplitsFiles(t *testing.T) {
	dir := t.TempDir()
	input := "a\t1\nb\t2\nc\t3\nd\t4\ne\t5\n"
	if err := os.WriteFile(filepath.Join(dir, "msime.txt"), []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}

	if code := convert(dir, "msime.txt", "output.plist", 2); code != 0 {
		t.Fatalf("convert() = %d, want 0", code)
	}

	for name, wantCount := range map[string]int{
		"output_1.plist": 2,
		"output_2.plist": 2,
		"output_3.plist": 1,
	} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("missing split file %s: %v", name, err)
		}
		if got := strings.Count(string(data), "<dict>"); got != wantCount {
			t.Errorf("%s has %d entries, want %d", name, got, wantCount)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "output.plist")); !os.IsNotExist(err) {
		t.Errorf("output.plist should not exist when splitting")
	}
}

func TestConvertSingleFile(t *testing.T) {
	dir := t.TempDir()
	input := "a\t1\nb\t2\nc\t3\n"
	if err := os.WriteFile(filepath.Join(dir, "msime.txt"), []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}

	if code := convert(dir, "msime.txt", "output.plist", 3); code != 0 {
		t.Fatalf("convert() = %d, want 0", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "output.plist")); err != nil {
		t.Errorf("output.plist missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "output_1.plist")); !os.IsNotExist(err) {
		t.Errorf("output_1.plist should not exist when not splitting")
	}
}

func TestConvertMissingInput(t *testing.T) {
	if code := convert(t.TempDir(), "missing.txt", "output.plist", 0); code != 1 {
		t.Fatalf("convert() = %d, want 1", code)
	}
}
