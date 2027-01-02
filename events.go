package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

var errNoAnswer = errors.New("the event stream has no answer")

// rpcAnswer gives the JSON of what answered a request with a body. An event stream, as MCP over HTTP sends, can carry other
// messages before the JSON-RPC answer, and stay open after it: the answer is the last one that arrived complete. Anything else
// comes as it is. failed tells that it is a JSON-RPC answer that says no, which may be another one in a moment.
func rpcAnswer(contentType string, raw []byte) (body []byte, failed bool, err error) {
	kind, _, _ := strings.Cut(contentType, ";")
	if !strings.EqualFold(strings.TrimSpace(kind), "text/event-stream") {
		_, failed = rpcOf(raw)
		return raw, failed, nil
	}
	for _, data := range events(raw) {
		if ok, no := rpcOf(data); ok {
			body, failed = data, no
		}
	}
	if body == nil {
		return nil, false, errNoAnswer
	}
	return body, failed, nil
}

// rpcOf tells if a text is a JSON-RPC answer, and if what it answers is a failure.
func rpcOf(raw []byte) (ok, failed bool) {
	var m struct {
		Version string          `json:"jsonrpc"`
		Result  json.RawMessage `json:"result"`
		Error   json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &m) != nil || m.Version == "" || m.Result == nil && m.Error == nil {
		return false, false
	}
	var tool struct {
		IsError bool `json:"isError"`
	}
	_ = json.Unmarshal(m.Result, &tool) // a result that is not of a tool says nothing of it
	return true, m.Result == nil || tool.IsError
}

// events are the data of each event of a stream. The last one may have arrived without the empty line that ends it.
func events(raw []byte) (out [][]byte) {
	raw = bytes.TrimPrefix(raw, []byte("\ufeff"))
	raw = bytes.ReplaceAll(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n"))
	var data [][]byte
	end := func() {
		if len(data) > 0 {
			out = append(out, bytes.Join(data, []byte("\n")))
		}
		data = nil
	}
	for line := range bytes.SplitSeq(raw, []byte("\n")) {
		if len(line) == 0 {
			end()
		} else if x, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			data = append(data, bytes.TrimPrefix(x, []byte(" ")))
		}
	}
	end()
	return out
}
