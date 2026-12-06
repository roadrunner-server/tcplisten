package tcplisten

import (
	"bytes"
	"encoding/json/v2"
	"log/slog"
	"slices"
	"testing"
)

func TestAddressesUnmarshalMapstructure(t *testing.T) {
	tests := []struct {
		name      string
		input     any
		want      []string
		wantEmpty bool
		wantErr   bool
	}{
		{name: "nil", input: nil, wantEmpty: true},
		{name: "empty_string", input: "", wantEmpty: true},
		{name: "single_string", input: "127.0.0.1:8080", want: []string{"127.0.0.1:8080"}},
		{name: "string_with_comma", input: "unix:///tmp/a,b.sock", want: []string{"unix:///tmp/a,b.sock"}},
		{name: "string_slice", input: []string{"127.0.0.1:8080", "[::1]:8080"}, want: []string{"127.0.0.1:8080", "[::1]:8080"}},
		{name: "any_slice", input: []any{"127.0.0.1:8080", "unix:///tmp/rr.sock"}, want: []string{"127.0.0.1:8080", "unix:///tmp/rr.sock"}},
		{name: "empty_string_slice", input: []string{}, wantEmpty: true},
		{name: "empty_any_slice", input: []any{}, wantEmpty: true},
		{name: "empty_item_in_string_slice", input: []string{"127.0.0.1:8080", ""}, wantErr: true},
		{name: "empty_item_in_any_slice", input: []any{"127.0.0.1:8080", ""}, wantErr: true},
		{name: "non_string_item_in_any_slice", input: []any{"127.0.0.1:8080", 8080}, wantErr: true},
		{name: "int_input", input: 8080, wantErr: true},
		{name: "bool_input", input: true, wantErr: true},
		{name: "map_input", input: map[string]any{"addr": "127.0.0.1:8080"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := NewAddresses("stale:1")
			err := a.UnmarshalMapstructure(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error for input %#v", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if a.IsEmpty() != tt.wantEmpty {
				t.Fatalf("IsEmpty() = %v, want %v", a.IsEmpty(), tt.wantEmpty)
			}
			if !slices.Equal(a.Slice(), tt.want) {
				t.Fatalf("Slice() = %v, want %v", a.Slice(), tt.want)
			}
		})
	}
}

func TestAddressesMethods(t *testing.T) {
	empty := NewAddresses()
	if !empty.IsEmpty() || empty.Len() != 0 || empty.First() != "" || empty.String() != "" || empty.Slice() != nil {
		t.Fatalf("unexpected empty Addresses state: %#v", empty)
	}

	addrs := NewAddresses("127.0.0.1:8080", "[::1]:8080")
	if addrs.IsEmpty() || addrs.Len() != 2 || addrs.First() != "127.0.0.1:8080" {
		t.Fatalf("unexpected multi Addresses state: %#v", addrs)
	}
	if addrs.String() != "127.0.0.1:8080, [::1]:8080" {
		t.Fatalf("String() = %q", addrs.String())
	}

	cloned := addrs.Slice()
	cloned[0] = "mutated"
	if addrs.First() != "127.0.0.1:8080" {
		t.Fatalf("Slice() mutated internal values")
	}

	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("listening", "address", addrs)
	var decoded struct {
		Address string `json:"address"`
	}
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("unmarshal log json: %v", err)
	}
	if decoded.Address != "127.0.0.1:8080, [::1]:8080" {
		t.Fatalf("logged address = %q", decoded.Address)
	}
}
