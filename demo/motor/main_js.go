//go:build js

package main

import (
	"encoding/json"
	"syscall/js"
)

func main() {
	m := nuevo(1)
	js.Global().Set("escarchaMotor", map[string]any{
		"empezar": js.FuncOf(func(_ js.Value, a []js.Value) any { m = nuevo(uint64(a[0].Int())); return nil }),
		"avanzar": js.FuncOf(func(_ js.Value, a []js.Value) any {
			b, err := json.Marshal(m.avanzar(a[0].Bool(), a[1].Bool()))
			if err != nil {
				return "null"
			}
			return string(b)
		}),
	})
	select {}
}
