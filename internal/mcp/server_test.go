package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestToolsVerifyCrashAndBracket(t *testing.T) {
	var in bytes.Buffer
	write := func(method string, id any, params any) {
		msg := map[string]any{"jsonrpc": "2.0", "method": method}
		if id != nil {
			msg["id"] = id
		}
		if params != nil {
			msg["params"] = params
		}
		b, err := json.Marshal(msg)
		if err != nil {
			t.Fatal(err)
		}
		in.WriteString("Content-Length: ")
		in.WriteString(itoa(len(b)))
		in.WriteString("\r\n\r\n")
		in.Write(b)
	}
	write("initialize", 1, map[string]any{"protocolVersion": "2024-11-05"})
	write("notifications/initialized", nil, nil)
	write("tools/list", 2, nil)
	write("tools/call", 3, map[string]any{
		"name":      "verify_gcode",
		"arguments": map[string]any{"sampleId": "crash"},
	})
	write("tools/call", 4, map[string]any{
		"name":      "verify_gcode",
		"arguments": map[string]any{"sampleId": "bracket"},
	})
	write("tools/call", 5, map[string]any{
		"name":      "list_samples",
		"arguments": map[string]any{},
	})

	var out bytes.Buffer
	if err := Serve(&in, &out); err != nil {
		t.Fatal(err)
	}
	msgs := readAll(t, out.Bytes())
	if len(msgs) != 5 {
		t.Fatalf("got %d responses, want 5 (notification produces none)", len(msgs))
	}
	var init struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name string `json:"name"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal(msgs[0], &init); err != nil {
		t.Fatal(err)
	}
	if init.Result.ProtocolVersion != protocolVersion || init.Result.ServerInfo.Name != "millwright" {
		t.Fatalf("initialize: %+v", init.Result)
	}
	if !strings.Contains(string(msgs[1]), "verify_gcode") {
		t.Fatal("tools/list missing verify_gcode")
	}
	crash := toolText(t, msgs[2])
	for _, kind := range []string{"rapid_into_stock", "fixture_collision", "excessive_deflection"} {
		if !strings.Contains(crash, kind) {
			t.Fatalf("crash report missing %s", kind)
		}
	}
	if strings.Contains(crash, `"ok": true`) {
		t.Fatal("crash sample reported ok")
	}
	bracket := toolText(t, msgs[3])
	if !strings.Contains(bracket, `"ok": true`) {
		t.Fatalf("bracket should pass: %.200s", bracket)
	}
	if !strings.Contains(toolText(t, msgs[4]), "fiveaxis") {
		t.Fatal("list_samples missing fiveaxis")
	}
}

func TestRejectsUnknownMethod(t *testing.T) {
	body := []byte(`{"jsonrpc":"2.0","id":7,"method":"nope"}`)
	var in bytes.Buffer
	in.WriteString("Content-Length: ")
	in.WriteString(itoa(len(body)))
	in.WriteString("\r\n\r\n")
	in.Write(body)
	var out bytes.Buffer
	if err := Serve(&in, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "-32601") {
		t.Fatalf("response: %s", out.String())
	}
}

func toolText(t *testing.T, msg []byte) string {
	t.Helper()
	var resp struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(msg, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Result.IsError {
		t.Fatalf("tool error: %+v", resp.Result)
	}
	if len(resp.Result.Content) == 0 {
		t.Fatal("empty tool content")
	}
	return resp.Result.Content[0].Text
}

func readAll(t *testing.T, b []byte) [][]byte {
	t.Helper()
	r := bufio.NewReader(bytes.NewReader(b))
	var out [][]byte
	for {
		msg, err := readMsg(r)
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, msg)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d [16]byte
	i := len(d)
	for n > 0 {
		i--
		d[i] = byte('0' + n%10)
		n /= 10
	}
	return string(d[i:])
}
