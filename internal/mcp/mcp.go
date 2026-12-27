// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

// Package mcp is a read-only Model Context Protocol server on stdin/stdout.
// It reports load and capacity. It cannot run commands or change settings.
package mcp

import (
	"bufio"
	"encoding/json"
	"io"
	"slices"

	"jerformance/internal/core"
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type obj = map[string]any

var versions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

func tools() []obj {
	none := obj{"type": "object", "properties": obj{}, "additionalProperties": false}
	hint := obj{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}
	return []obj{
		{"name": "get_status", "description": "Current load level of this computer, the readings behind it and the shared queue.", "inputSchema": none, "annotations": hint},
		{"name": "get_capacity", "description": "How many heavy and total jobs may run now and how many are running.", "inputSchema": none, "annotations": hint},
		{"name": "suggest_wait", "description": "Suggested number of seconds to wait before starting a job of the given class. Advice only; it reserves nothing.",
			"inputSchema": obj{"type": "object", "properties": obj{"class": obj{"type": "string", "enum": []string{"light", "normal", "heavy"}}}, "additionalProperties": false}, "annotations": hint},
	}
}

// Serve answers requests until in ends.
func Serve(e *core.Engine, version string, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var rq request
		if err := json.Unmarshal(sc.Bytes(), &rq); err != nil {
			enc.Encode(obj{"jsonrpc": "2.0", "id": nil, "error": obj{"code": -32700, "message": "parse error"}})
			continue
		}
		if len(rq.ID) == 0 { // notification
			continue
		}
		res, code, msg := handle(e, version, rq)
		reply := obj{"jsonrpc": "2.0", "id": rq.ID}
		if code != 0 {
			reply["error"] = obj{"code": code, "message": msg}
		} else {
			reply["result"] = res
		}
		if err := enc.Encode(reply); err != nil {
			return err
		}
	}
	return sc.Err()
}

func handle(e *core.Engine, version string, rq request) (any, int, string) {
	switch rq.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(rq.Params, &p)
		v := versions[0]
		if slices.Contains(versions, p.ProtocolVersion) {
			v = p.ProtocolVersion
		}
		return obj{"protocolVersion": v, "capabilities": obj{"tools": obj{}},
			"serverInfo":   obj{"name": "jerformance", "version": version},
			"instructions": "Ask suggest_wait before starting heavy local work such as builds, large test runs or video encoding."}, 0, ""
	case "ping":
		return obj{}, 0, ""
	case "tools/list":
		return obj{"tools": tools()}, 0, ""
	case "tools/call":
		var p struct {
			Name      string `json:"name"`
			Arguments struct {
				Class string `json:"class"`
			} `json:"arguments"`
		}
		if json.Unmarshal(rq.Params, &p) != nil {
			return nil, -32602, "invalid parameters"
		}
		var data any
		s, err := e.Status()
		switch p.Name {
		case "get_status":
			data = s
		case "get_capacity":
			data = obj{"level": s.Level, "capacity": s.Capacity, "in_use": s.InUse, "waiting": s.Waiting, "environment": s.Environment}
		case "suggest_wait":
			c, ok := map[string]core.Class{"light": core.Light, "normal": core.Normal, "heavy": core.Heavy, "": core.Heavy}[p.Arguments.Class]
			if !ok {
				return nil, -32602, "class must be light, normal or heavy"
			}
			sec, why := s.SuggestWait(c)
			data = obj{"wait_seconds": sec, "reason": why, "level": s.Level}
		default:
			return nil, -32602, "unknown tool"
		}
		if err != nil {
			return obj{"content": []obj{{"type": "text", "text": "status unavailable: " + err.Error()}}, "isError": true}, 0, ""
		}
		b, _ := json.Marshal(data)
		return obj{"content": []obj{{"type": "text", "text": string(b)}}, "structuredContent": json.RawMessage(b)}, 0, ""
	}
	return nil, -32601, "method not found"
}
