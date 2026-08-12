package emailinput

import "testing"

func TestDecodedHeaderDecodesNonDefaultCharsetEncodedWords(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  string
	}{
		{name: "GB2312Subject", value: "=?gb2312?B?zbO8xtTCsag=?=", want: "统计月报"},
		{name: "GB2312DisplayName", value: "=?gb2312?B?1cXI/Q==?= <zhangsan@example.com>", want: "张三 <zhangsan@example.com>"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := decodedHeader(testCase.value)
			if got != testCase.want {
				t.Fatalf("decodedHeader(%q) = %q, want %q", testCase.value, got, testCase.want)
			}
		})
	}
}

func TestDecodedHeaderKeepsEncodedWordWithUnknownCharset(t *testing.T) {
	value := "=?x-not-a-charset?B?zbO8xtTCsag=?="

	got := decodedHeader(value)
	if got != value {
		t.Fatalf("decodedHeader(%q) = %q, want %q", value, got, value)
	}
}
