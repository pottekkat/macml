package fm

import "testing"

func TestWithStreamDefault(t *testing.T) {
	tests := []struct{ in, want string }{
		{`{"model":"system"}`, `{"model":"system","stream":false}`},
		{` {"model":"system"} `, `{"model":"system","stream":false}`},
		{`{}`, `{"stream":false}`},
		{`{"stream":true,"model":"system"}`, `{"stream":true,"model":"system"}`},
		{`{"stream":false}`, `{"stream":false}`},
		{`[1,2]`, `[1,2]`},
		{`null`, `null`},
		{`not json`, `not json`},
		{``, ``},
	}
	for _, tt := range tests {
		if got := string(withStreamDefault([]byte(tt.in))); got != tt.want {
			t.Errorf("withStreamDefault(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
