# Millwright

Millwright is an open-source CNC G-code verification and cutting-physics simulator.
A single Go binary parses Fanuc-style RS-274 programs, removes material from a
dexel workpiece, estimates cutting force, power, and tool deflection, and flags
collisions. The same core runs as a command-line report, a stdio MCP server, and
a WebAssembly module behind the interactive 3D view.

The parser, motion planner, dexel kernel, and force model are clean-room code.
The module has no third-party Go dependencies and no GPL code.

## What a run checks

- Motion: `G00`–`G03` (IJK and R, planes `G17`/`G18`/`G19`), `G20`/`G21`, `G90`/`G91`,
  `G54`–`G59`, tool changes, spindle, feed, `G81`/`G83`/`G80`, and A/B/C positioning.
- Workpiece: a Z dexel grid. Flat, ball, bull-nose, and drill cutters update the
  stock. Tilted tools are stamped against the vertical columns. Each snapshot is
  a triangle mesh.
- Physics, per block: material-removal rate, radial and axial engagement, chip
  load, Altintas linear-edge force (the working form of Kienzle
  `kc = kc1.1 · h^(−mc)`), spindle torque and power, and Euler-Bernoulli
  cantilever deflection. Alloys: 6061-T6, 1018, 304, Ti-6Al-4V. Coefficients are
  nominal carbide values for verification, not a certified material card.
- Collisions and process limits: rapid into stock, holder or shank against the
  remaining stock, tool against vise or fixture boxes, axis over-travel, spindle
  stopped while cutting, bending or power overload, a deflection limit, a
  stick-out chatter screen, heavy engagement, and long air cuts inside the stock.

Programmed XYZ is the tool tip in the active work offset. `A+` pitches the holder
from +Z toward +Y, `B+` toward +X, and `C+` yaws about Z. `A = B = C = 0` leaves
the tool vertical.

## Build

Requires Go 1.22 or newer.

```sh
make test
make build
./cncsim serve --addr 127.0.0.1:8080
```

`make build` compiles `web/assets/cncsim.wasm` and the `cncsim` binary.
Open the URL the server prints. The page runs the simulator in the browser
through WebAssembly, so the view does not depend on the HTTP API.

## Command line

```sh
cncsim verify --sample bracket
cncsim simulate --sample crash
cncsim verify --file part.nc --stock 0,0,-20,120,80,0 --material 6061-T6
cncsim samples
```

`verify` and `simulate` print one JSON report. The process exits 0 when the
program is clean, 1 when the report contains an error (the JSON is still
printed), and 2 on a usage or input error. `--frames N` adds stock meshes.

### Bundled programs

| id | What it is |
| --- | --- |
| `bracket` | 3-axis 6061-T6 pocketed aerospace bracket: face, rough, finish, drill. Posted to pass. |
| `crash` | Rapid into stock, a vise-jaw hit, a slender steel slot that over-deflects, and an A-axis over-travel. Posted to fail. |
| `fiveaxis` | 50 mm cube machined on the top, then indexed with A90 and B90. Posted to pass. |

## MCP

```sh
cncsim mcp
```

Stdio transport, Content-Length framing, protocol `2024-11-05`. Tools:

- `list_samples`
- `get_sample` (`id`)
- `list_materials`
- `verify_gcode` (`sampleId`, `gcode`, `material`, `frames`)

A verification that finds collisions still returns the report. `isError` is reserved
for a bad request, not for a program that fails the check.

```json
{
  "mcpServers": {
    "millwright": {
      "command": "cncsim",
      "args": ["mcp"]
    }
  }
}
```

## HTTP

`cncsim serve` also exposes:

- `GET /api/health`
- `GET /api/samples` and `GET /api/samples/{id}`
- `GET /api/materials`
- `POST /api/simulate` with a JSON job body

The browser UI does not call these routes. They are there for scripts on the same machine.

## Layout

```
cmd/cncsim          native binary
cmd/wasm            browser build of the same packages
internal/gcode      parser, arcs, canned cycles, kinematics
internal/dexel      workpiece and mesh
internal/physics    force, power, deflection
internal/sim        verification orchestrator
internal/samples    the three programs
internal/mcp        MCP server
internal/cli        command line
web/assets          Three.js UI, wasm_exec.js, cncsim.wasm
```

## License

[MIT](LICENSE). See [NOTICE](NOTICE) for the Three.js MIT license and the
BSD license on Go's `wasm_exec.js`.
