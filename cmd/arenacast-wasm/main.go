//go:build js && wasm

// Command arenacast-wasm compiles the ArenaCast demo engine to WebAssembly and
// exposes it to the browser. It runs the real sim + odds packages in-page, so the
// GitHub Pages demo is the actual simulation, not a mock. It intentionally has no
// dependency on the network layer (no WebSocket / Redis).
package main

import (
	"encoding/json"
	"syscall/js"
	"time"

	"arenacast/server/demo"
)

var engine *demo.Engine

func main() {
	js.Global().Set("arenacastInit", js.FuncOf(initFn))
	js.Global().Set("arenacastStep", js.FuncOf(stepFn))
	js.Global().Set("arenacastInput", js.FuncOf(inputFn))
	js.Global().Set("arenacastState", js.FuncOf(stateFn))
	js.Global().Set("arenacastConfig", js.FuncOf(configFn))
	js.Global().Set("arenacastReady", js.ValueOf(true))

	// Keep the Go runtime alive so the exported callbacks remain usable.
	select {}
}

// initFn(players int, human bool[, seed int]) creates a fresh engine.
func initFn(_ js.Value, args []js.Value) any {
	players := 4
	human := true
	seed := time.Now().UnixNano()
	if len(args) >= 1 {
		players = args[0].Int()
	}
	if len(args) >= 2 {
		human = args[1].Bool()
	}
	if len(args) >= 3 {
		seed = int64(args[2].Int())
	}
	engine = demo.New(demo.Options{
		Players:      players,
		Human:        human,
		Seed:         seed,
		RestartDelay: 2.5,
	})
	return nil
}

// stepFn(dtSeconds float) advances the simulation.
func stepFn(_ js.Value, args []js.Value) any {
	if engine == nil || len(args) < 1 {
		return nil
	}
	engine.Step(args[0].Float())
	return nil
}

// inputFn(moveX float, moveY float, dash bool) sets the human player's action.
func inputFn(_ js.Value, args []js.Value) any {
	if engine == nil || len(args) < 3 {
		return nil
	}
	engine.SetInput(args[0].Float(), args[1].Float(), args[2].Bool())
	return nil
}

// stateFn() returns the current render state as a JSON string.
func stateFn(_ js.Value, _ []js.Value) any {
	if engine == nil {
		return "{}"
	}
	b, err := json.Marshal(engine.State())
	if err != nil {
		return "{}"
	}
	return string(b)
}

// configFn() returns the static render config as a JSON string.
func configFn(_ js.Value, _ []js.Value) any {
	if engine == nil {
		return "{}"
	}
	b, err := json.Marshal(engine.ConfigView())
	if err != nil {
		return "{}"
	}
	return string(b)
}
