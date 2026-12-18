# Millwright

Millwright is an open-source, clean-room CNC G-code verification and cutting-physics simulator. It reads a Fanuc-style program, removes metal from a dexel workpiece, estimates the load on the cutter, and flags the moves that would crash a machine or snap a tool.

Shops already do this with commercial verifiers that cost as much as a machine tool option. The open-source tools that exist are either GPL, so they cannot be linked into a permissive product, or they stop at "draw the toolpath." Millwright is a MIT-licensed prototype of the missing piece: the same Go core runs as a command-line report, an MCP server for agents, and a WebAssembly module behind a 3D view. Nothing in the module is copied from LinuxCNC or CAMotics, and the Go code has no third-party dependencies.

![Aerospace pocket bracket: machined 6061-T6 stock, toolpath, and live force, power, MRR, and deflection charts](docs/screenshots/aerospace-bracket-3d.png)

The aerospace bracket above is one of the three programs shipped in the binary. Facing, a pocket, a finish pass, and four drilled holes come through clean: about 400 N peak force and 9 µm of deflection in 6061-T6.

## What you can check today

![Crash demo: the verifier fails a rapid into stock, a vise-jaw hit, and a 739 µm deflection](docs/screenshots/crash-overload-demo.png)

The crash program is posted to fail. The report above catches a rapid that removes stock, a feed into the vise jaw, and a 6 mm end mill stuck out 48 mm that deflects about 739 µm while slotting 1018 steel.

![Indexed 3+2 manifold: top pocket plus a side face cut on a 50 mm cube](docs/screenshots/3plus2-manifold.png)

The third program is a 50 mm cube. It pockets the top, then indexes with `A90` and `B90` and skims the side faces. Programmed XYZ is the tool tip. `A+` pitches the holder toward +Y, `B+` toward +X, and `C+` yaws about Z.

A run checks:

- Motion: `G00`–`G03` with IJK and R on `G17`/`G18`/`G19`, inch and millimetre, absolute and incremental, `G54`–`G59`, tool changes, spindle, feed, `G81`/`G83`/`G80`, and A/B/C positioning.
- Stock: a Z dexel grid. Flat, ball, bull-nose, and drill cutters update the workpiece. Tilted tools are stamped against the vertical columns, and each snapshot is a triangle mesh.
- Physics, per block: material-removal rate, radial and axial engagement, chip load, Altintas linear-edge force (the working form of Kienzle `kc = kc1.1 · h^(−mc)`), spindle torque and power, and cantilever deflection. Alloys are 6061-T6, 7075-T6, 1018, 4140, 304, and Ti-6Al-4V. With [simcore](https://github.com/snadrus/simcore) installed, cards and Cowper circular / T4 thin-wall deflection come from that shared registry; otherwise the Go fallback cards are used.
- Collisions and process limits: rapid into stock, holder or shank against remaining stock, tool against vise or fixture boxes (BVH clearance when simcore is live), axis over-travel, a stopped spindle, bending or power overload, a deflection limit, an L/D chatter screen, heavy engagement, and long air cuts.

## Quickstart

Go 1.22 or newer. Optional: Rust 1.85+ to build the pinned `simcore` CLI.

```sh
git clone https://github.com/snadrus/millwright
cd millwright
make simcore   # optional; pins https://github.com/snadrus/simcore
make test
make build
./cncsim serve --addr 127.0.0.1:8080
```

`make build` writes `web/assets/cncsim.wasm` and the `cncsim` binary. Open the URL the server prints. The page runs the simulator in the browser, so the 3D view does not depend on the HTTP API. Drag to orbit, right-drag to pan, and scroll to zoom. Space plays and pauses. The arrow keys step one block. Click a G-code line or a finding to jump to that move.

The same binary prints a JSON report. The report's `engine` field is `"simcore"` when the Rust core was used, or `"go"` for the built-in fallback (including the browser WASM build). Exit 0 means the program is clean, exit 1 means the report contains an error (the JSON is still printed), and exit 2 is a usage or input error.

```sh
./cncsim verify --sample bracket
./cncsim verify --sample crash
./cncsim verify --sample fiveaxis
./cncsim verify --file part.nc --stock 0,0,-20,120,80,0 --material 6061-T6
./cncsim samples
```

| id | Program |
| --- | --- |
| `bracket` | 3-axis 6061-T6 pocketed aerospace bracket. Face, rough, finish, drill. Posted to pass. |
| `crash` | Rapid into stock, a vise-jaw hit, a slender steel slot that over-deflects, and an A-axis over-travel. Posted to fail. |
| `fiveaxis` | 50 mm cube. Top pocket, then A90 and B90 indexed faces. Posted to pass. |

### MCP

```sh
./cncsim mcp
```

Stdio transport, Content-Length framing, protocol `2024-11-05`. A program that fails verification still returns the report. `isError` means the request itself was bad.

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

Tools: `list_samples`, `get_sample`, `list_materials`, `verify_gcode`.

`cncsim serve` also exposes `GET /api/health`, `GET /api/samples`, `GET /api/samples/{id}`, `GET /api/materials`, and `POST /api/simulate` for scripts on the same machine.

## Architecture

```
cmd/cncsim          native binary: serve, verify, simulate, mcp
cmd/wasm            browser build of the same packages
internal/gcode      parser, arcs, canned cycles, A/B/C kinematics
internal/dexel      workpiece and mesh
internal/physics    force, power, deflection (Go fallback + simcore enrichment)
internal/simcore    JSON-RPC 2.0 stdio client for snadrus/simcore
internal/sim        verification orchestrator
internal/samples    the three programs
internal/mcp        MCP server
third_party/simcore.pin   pinned simcore repo + commit
web/assets          Three.js UI and cncsim.wasm
```

The native binary and the browser run one model. The WASM module is the Go packages compiled with `GOOS=js`, not a second simulator. Browser builds never spawn `simcore-cli`; they always report `engine: "go"`.

### Shared physics core (`simcore`)

[snadrus/simcore](https://github.com/snadrus/simcore) is the zero-GPL (MIT OR Apache-2.0) Rust mechanics library also used by SolidExpress. Units are millimetres, newtons, and megapascals. Millwright talks to it over JSON-RPC 2.0 stdio (`simcore stdio`): material lookup, BVH mesh clearance, and `cnc_cutting` / `static_structural` studies (Cowper circular cantilever and T4/T10 FEA).

Pin and build (deterministic; see `third_party/simcore.pin`):

```sh
make simcore
# writes bin/simcore from https://github.com/snadrus/simcore
# at commit 0050e4a7b88f6fc3db2ab6367e033229cb1f8be9
export SIMCORE_BIN=$PWD/bin/simcore   # optional; LookPath also checks ./bin/simcore
./cncsim verify --sample bracket      # report.engine == "simcore"
```

Without `simcore` installed, verification still runs on the Go fallback. Set `MILLWRIGHT_SKIP_SIMCORE=1` to force the integration tests to skip the live binary.

## How it compares

Commercial verification is a mature market. Millwright is not a drop-in replacement for it. This is the honest layout as of this prototype.

CGTech does not publish a VERICUT price list. The "$15k–$70k+/seat" range is the spread of public quotes and module stacks people have posted (a verification seat near the low end, Force and multi-axis stacks toward the high end), not a current official price. Hexagon NCSIMUL and Roboris Eureka are also sold by quote.

| | Millwright | VERICUT | NCSIMUL | Eureka | CAMotics | LinuxCNC rs274ngc | gsim-rs |
| --- | --- | --- | --- | --- | --- | --- | --- |
| License | MIT | Proprietary | Proprietary | Proprietary | GPL-2.0-or-later | GPL-2.0 and GPL-3.0-or-later, by file | MIT OR Apache-2.0 |
| Price | Free | Quote; public reports about $15k–$70k+/seat | Quote | Quote | Free | Free | Free |
| 3D material removal | Z dexel, prototype | Production multi-axis removal | Production removal | Production removal | 3-axis sweep, STL export | None. It is a controller interpreter | GPU voxels, cuboid stock, flat endmills |
| 3+2 / 5-axis | Indexed A/B/C, tool-tip tracking | Full machine simulation | Full machine simulation | Full, including robot cells | No 5-axis, by the project's own limit | Controller kinematics, not a verifier | 3-axis vertical mill |
| Force and deflection | Altintas / Kienzle plus beam deflection, nominal coefficients | Force module, with tested material and tool data | Cutting-condition optimization in add-on modules | Machine simulation first; not a Force-style solver | None | None | None |
| Collision checks | Rapid into stock, holder, shank, fixture boxes, over-travel | Machine, fixture, holder, gouge | Machine and fixture | Machine, fixture, robots | Not shaft, fixture, or rapids in material, by the project's own limit | Not a stock checker | Visual removal, no collision report |
| CLI / MCP / browser | CLI, MCP, and WASM | Desktop application | Desktop application | Desktop application | Desktop GUI | Controller and a Python interpreter module | CLI plus GUI/TUI. No MCP or WASM |
| Maturity | Prototype | Production | Production | Production | Mature 3-axis open-source simulator | Production machine controller | Young open-source simulator |

CAMotics is the closest open-source removal viewer, and its own documentation says it does not simulate 5-axis and does not detect shaft collisions, fixture collisions, or rapids in material. LinuxCNC's `rs274ngc` is the interpreter a real machine runs. It is GPL, and it is not a stock or physics checker. [gsim-rs](https://github.com/navrajkalsi/gsim-rs) is a permissive Rust voxel mill with a wgpu view. It simulates a 3-axis vertical mill with flat endmills. Its own notes say canned cycles are parsed but not cut, and G54–G59 offsets are not applied.

### What this prototype does not do

- It is not a certified NC verifier. A clean report is not permission to press cycle start.
- The dialect is a Fanuc-style subset. There is no full Macro B, and no Siemens or Heidenhain dialect.
- There is no certified material library and no library of real machine models. The built-in alloys (and simcore metal cards) use nominal carbide coefficients.
- Removal is a Z dexel. Tilted cutters are stamped onto vertical columns. That is not a tri-dexel kernel and not an exact swept solid of an arbitrary tool.
- A/B/C motion tracks the tool tip. It is not a specific trunnion, not a rotary-table model, and not a controller's RTCP compensation table.
- The chatter flag is an L/D stiffness screen, not a stability-lobe diagram.
- It does not draw a photo-real machine, emulate a control, or rewrite feeds.

Those are the gaps a production verifier is paid to close. The physics and the collision checks above are the part this repository actually runs.

## License

[MIT](LICENSE). Millwright itself stays MIT / zero-GPL. The optional [simcore](https://github.com/snadrus/simcore) dependency is dual-licensed MIT OR Apache-2.0. See [NOTICE](NOTICE) for Three.js, `wasm_exec.js`, and the simcore pin.
