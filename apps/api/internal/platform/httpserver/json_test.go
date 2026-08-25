package httpserver

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSONRequiresOneStrictValue(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "valid", body: `{"name":"cash"}`},
		{name: "unknown field", body: `{"name":"cash","secret":"x"}`, wantErr: true},
		{name: "second value", body: `{"name":"cash"}{"name":"other"}`, wantErr: true},
		{name: "trailing garbage", body: `{"name":"cash"}x`, wantErr: true},
		{name: "empty", body: ``, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/", strings.NewReader(test.body))
			writer := httptest.NewRecorder()
			var got payload
			err := DecodeJSON(writer, request, &got)
			if (err != nil) != test.wantErr {
				t.Fatalf("DecodeJSON() error=%v, wantErr=%v", err, test.wantErr)
			}
		})
	}
}
