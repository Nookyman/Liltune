package model

import "testing"

func TestParseLRC(t *testing.T) {
	text := "[00:01.50]hello\n[00:03]world\n[02:00.250]last line\nplain line\n"
	lines := ParseLRC(text)

	if len(lines) != 4 {
		t.Fatalf("want 4 lines, got %d: %+v", len(lines), lines)
	}
	cases := []struct {
		time float64
		text string
	}{
		{1.5, "hello"},
		{3.0, "world"},
		{120.25, "last line"},
		{0, "plain line"},
	}
	for i, c := range cases {
		if lines[i].Time != c.time || lines[i].Text != c.text {
			t.Errorf("line %d: got {%v, %q}, want {%v, %q}", i, lines[i].Time, lines[i].Text, c.time, c.text)
		}
	}
}

func TestParseLRCEmpty(t *testing.T) {
	if got := ParseLRC(""); got != nil && len(got) != 0 {
		t.Fatalf("empty input should yield no lines, got %+v", got)
	}
	if got := ParseLRC("   \n  "); len(got) != 0 {
		t.Fatalf("whitespace input should yield no lines, got %+v", got)
	}
}

func TestMergeTranslation(t *testing.T) {
	lrc := "[00:01.00]hello world\n[00:02.00]goodbye\n"
	tlyric := "[00:01.00]你好世界\n[00:02.00]再见\n"
	lines := ParseLRC(lrc)
	merged := MergeTranslation(lines, tlyric)
	if len(merged) != 2 {
		t.Fatalf("want 2 lines, got %d", len(merged))
	}
	if merged[0].Translation != "你好世界" {
		t.Errorf("line 0 translation = %q", merged[0].Translation)
	}
	if merged[1].Translation != "再见" {
		t.Errorf("line 1 translation = %q", merged[1].Translation)
	}
}
