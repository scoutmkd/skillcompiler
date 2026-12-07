package llm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// The provider is asked for strict structured output, but nothing it returns is
// trusted to follow the schema: these checks repeat the schema's shape locally
// (audit finding L-01), so a provider or adapter that stops enforcing it cannot
// slip a malformed reply through. Values (levels, enums, quotes) are checked
// afterwards by learning.Build and assess.Judge.

var errShape = errors.New("content does not match the schema")

// single reads content as exactly one JSON value. Anything after it other than
// white space, such as a second object, is an error.
func single(content string) (json.RawMessage, error) {
	dec := json.NewDecoder(strings.NewReader(content))
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("%w: %w", errShape, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: unexpected content after the JSON value", errShape)
	}
	return raw, nil
}

// object decodes raw, which must be a JSON object with exactly the given keys,
// none of them null, into v. Keys are compared exactly: encoding/json alone
// would accept "Name" for "name". The typed decode
// then rejects a value of the wrong type, such as a string where a number goes.
func object(raw json.RawMessage, v any, keys ...string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return fmt.Errorf("%w: expected an object", errShape)
	}
	for _, k := range keys {
		value, ok := fields[k]
		switch {
		case !ok:
			return fmt.Errorf("%w: missing field %q", errShape, k)
		case bytes.Equal(bytes.TrimSpace(value), []byte("null")):
			return fmt.Errorf("%w: field %q is null", errShape, k)
		}
	}
	if len(fields) != len(keys) {
		return fmt.Errorf("%w: unexpected field", errShape)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%w: %w", errShape, err)
	}
	return nil
}

// list decodes raw, which must be a JSON array, into its elements.
func list(raw json.RawMessage) ([]json.RawMessage, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil || items == nil {
		return nil, fmt.Errorf("%w: expected an array", errShape)
	}
	return items, nil
}
