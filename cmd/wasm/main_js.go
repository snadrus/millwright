//go:build js && wasm

package main

import (
	"encoding/json"
	"fmt"
	"syscall/js"

	"cncsim/internal/physics"
	"cncsim/internal/samples"
	"cncsim/internal/sim"
)

func main() {
	simFn := js.FuncOf(simulate)
	samplesFn := js.FuncOf(sampleList)
	materialsFn := js.FuncOf(materialList)
	js.Global().Set("cncsimSimulate", simFn)
	js.Global().Set("cncsimSamples", samplesFn)
	js.Global().Set("cncsimMaterials", materialsFn)
	select {}
}

func simulate(_ js.Value, args []js.Value) (out any) {
	defer func() {
		if rec := recover(); rec != nil {
			out = errJSON(fmt.Sprint(rec))
		}
	}()
	if len(args) < 1 {
		return errJSON("missing request JSON")
	}
	if len(args) > 1 && args[1].Type() == js.TypeFunction {
		cb := args[1]
		sim.ProgressHook = func(done, total int) { cb.Invoke(done, total) }
		defer func() { sim.ProgressHook = nil }()
	}
	s, err := sim.RunJSON(args[0].String())
	if err != nil {
		return errJSON(err.Error())
	}
	return s
}

func sampleList(_ js.Value, _ []js.Value) any {
	b, err := json.Marshal(samples.All())
	if err != nil {
		return errJSON(err.Error())
	}
	return string(b)
}

func materialList(_ js.Value, _ []js.Value) any {
	b, err := json.Marshal(physics.Library())
	if err != nil {
		return errJSON(err.Error())
	}
	return string(b)
}

func errJSON(msg string) string {
	b, _ := json.Marshal(map[string]string{"error": msg})
	return string(b)
}
