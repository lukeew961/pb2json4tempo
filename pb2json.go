package main

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"

	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func field(b []byte, want protowire.Number) ([]byte, error) {
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		b = b[n:]
		if num == want && typ == protowire.BytesType {
			v, m := protowire.ConsumeBytes(b)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			return v, nil
		}
		m := protowire.ConsumeFieldValue(num, typ, b)
		if m < 0 {
			return nil, protowire.ParseError(m)
		}
		b = b[m:]
	}
	return nil, fmt.Errorf("field %d not found", want)
}

var idKeys = map[string]bool{"traceId": true, "spanId": true, "parentSpanId": true}

func toHex(v any) {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if s, ok := val.(string); ok && idKeys[k] {
				if raw, err := base64.StdEncoding.DecodeString(s); err == nil {
					t[k] = hex.EncodeToString(raw)
				}
				continue
			}
			toHex(val)
		}
	case []any:
		for _, e := range t {
			toHex(e)
		}
	}
}

// tracesToJSON decodes a Tempo protobuf trace into indented JSON.
// When v2 is set, data is a /api/v2/traces TraceByIDResponse and the embedded trace is unwrapped first.
func tracesToJSON(data []byte, v2, useHex bool) ([]byte, error) {
	if v2 {
		var err error
		if data, err = field(data, 1); err != nil {
			return nil, fmt.Errorf("reading v2 response: %w", err)
		}
	}

	var td tracepb.TracesData
	if err := proto.Unmarshal(data, &td); err != nil {
		return nil, fmt.Errorf("decoding trace: %w", err)
	}

	out, err := protojson.MarshalOptions{Multiline: true}.Marshal(&td)
	if err != nil {
		return nil, fmt.Errorf("encoding JSON: %w", err)
	}

	if useHex {
		var generic any
		dec := json.NewDecoder(bytes.NewReader(out))
		dec.UseNumber()
		if err := dec.Decode(&generic); err != nil {
			return nil, fmt.Errorf("re-reading JSON: %w", err)
		}
		toHex(generic)
		if out, err = json.MarshalIndent(generic, "", "  "); err != nil {
			return nil, fmt.Errorf("encoding JSON: %w", err)
		}
	}

	return out, nil
}
