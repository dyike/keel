// SPDX-License-Identifier: Unlicense OR MIT

package app

import "testing"

func TestPunycodeToUnicode(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"example.com", "example.com"},
		{"", ""},
		{"xn--bcher-kva.example", "bücher.example"},
		{"XN--BCHER-KVA.example", "BüCHER.example"},
		{"xn--fsqu00a.xn--0zwm56d", "例子.测试"},
		{"xn--r8jz45g.jp", "例え.jp"},
		{"sub.xn--nxasmq6b.com", "sub.βόλοσ.com"},
		{"xn--eckwd4c7c.xn--zckzah", "ドメイン.テスト"},
	}
	for _, tc := range cases {
		got, err := punycodeToUnicode(tc.in)
		if err != nil {
			t.Errorf("punycodeToUnicode(%q) error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("punycodeToUnicode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	for _, bad := range []string{"xn--!", "xn--zzz9999999999999999"} {
		if _, err := punycodeToUnicode(bad); err == nil {
			t.Errorf("punycodeToUnicode(%q) succeeded, want error", bad)
		}
	}
}

func TestNewURLEventPunycode(t *testing.T) {
	ev, err := newURLEvent("https://xn--fsqu00a.xn--0zwm56d/path?q=1")
	if err != nil {
		t.Fatalf("newURLEvent failed: %v", err)
	}
	if ev.URL.Host != "例子.测试" {
		t.Fatalf("Host = %q, want %q", ev.URL.Host, "例子.测试")
	}
	if ev.URL.Path != "/path" {
		t.Fatalf("Path = %q, want %q", ev.URL.Path, "/path")
	}
}
