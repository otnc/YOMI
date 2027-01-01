//go:build js && wasm

// Command wasm exposes the converter to JavaScript as globalThis.yomiConvert(bytes, from, to). The bytes are a Uint8Array. It returns { bytes, text, warnings, format, entries }, or { error } when conversion fails.
package main

import (
	"syscall/js"

	yomi "github.com/otnc/YOMI/implementations/go"
)

func convert(_ js.Value, args []js.Value) any {
	if len(args) != 3 {
		return map[string]any{"error": "yomiConvert needs bytes, from and to"}
	}
	data := make([]byte, args[0].Length())
	js.CopyBytesToGo(data, args[0])
	from, to := args[1].String(), args[2].String()
	result, err := yomi.Convert(data, yomi.Options{From: from, To: to, Sort: to == "yomi"})
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	output := js.Global().Get("Uint8Array").New(len(result.Bytes))
	js.CopyBytesToJS(output, result.Bytes)
	warnings := []any{}
	for _, warning := range result.Warnings() {
		warnings = append(warnings, warning)
	}
	return map[string]any{"bytes": output, "text": result.Text, "warnings": warnings,
		"format": result.Format, "entries": len(result.Entries)}
}

func main() {
	js.Global().Set("yomiConvert", js.FuncOf(convert))
	select {}
}
