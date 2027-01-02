# yure

> **[English](README.md) | [日本語](README.ja.md)**
>
> *2D soft-tissue biomechanics workbench in your terminal (Pure Go) — TUI の 2 次元空間で、軟組織の揺れを科学する生体力学ワークベンチ CLI*

**`yure`** is a single-binary, zero-Python Pure Go port of [NatuPy](https://github.com/mino-minomushi/NatuPy) (`v0.1.0`, MIT License, Copyright (c) 2026 @ru__ru__ru__ru; physics coefficients and validation data are identical to `v0.2.0` / `631e85f`). Instead of rendering a 3D avatar, `yure` visualizes soft-tissue mechanics in a 2D Braille terminal: side cross-section profiles, 19-point front meshes, component ablation (one-sided straps vs. linear springs), 60 Hz interactive Free Sway, nonlinear resonance maps, Agent Client Protocol (`yure acp`), and optional local micro-LLM + RAG explanations.

## Install & Run

### macOS / Linux

```sh
curl -fsSL https://raw.githubusercontent.com/hibalos/yure/main/install.sh | sh
```

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/hibalos/yure/main/install.ps1 | iex
```

### Launch TUI

```sh
yure
```

*(Running `yure` with no subcommand launches the interactive 2D TUI workbench, equivalent to `yure lab`.)*

### With Go

```sh
go install github.com/hibalos/yure/cmd/yure@latest
```

---

## Updates (`yure update` & Auto-Update)

- **Automatic background update (TUI)**: After passing the 18+ age gate, `yure` checks `releases/latest` at most once every 6 hours (3s timeout, silent on offline/network errors). If a newer strict SemVer release is available and the executable directory is writable, it downloads the release archive and `checksums.txt`, verifies SHA-256, atomically replaces the binary, and shows a quiet status-bar notice (`Auto-updated to vX.Y.Z (restart to apply)`). If the install directory is read-only (e.g. Homebrew or `/usr/local/bin`), it shows an update hint instead without crashing. Non-interactive CLI subcommands and `yure acp` never run background update checks.
- **Disable auto-update**: Run `yure config set auto_update false` or set `YURE_NO_UPDATE_CHECK=1`.
- **Manual update**:

```sh
yure update --check           # check only (does not modify binary)
yure update                   # download, SHA-256 verify, and atomically replace
yure update --version v0.1.1  # install an explicit release tag (also works from dev builds)
```

---

## Local AI Model: Download & Usage (Optional, ~499 MiB)

`yure` works **completely offline out of the box** (all physics simulations, 60 Hz Free Sway, and the embedded 26-card OpenOPPAI encyclopedia + rule-based TUI control work without any model).

To enable the local micro-LLM (`edama-yure-m20-v2.gguf`, ~499 MiB — pruned & fine-tuned from `third-intelligence/edama-petit-0.1-31b-a3b`, Apache-2.0):

### Fastest Route: One-Click Install Inside the TUI

Launch `yure` and click **`[Install Local LLM (~500MB)]`** in the right pane (on narrow `80×24` 3-column screens where the right pane is hidden, open Settings via `Tab → s` or clicking `Set›` in the top control bar → **`Local LLM`**).

- Reuses an existing `llama-server` if already installed; otherwise downloads and caches official `ggml-org/llama.cpp b13895` locally (SHA-256 verified, without modifying your `PATH`).
- Downloads `edama-yure-m20-v2.gguf` with SHA-256 and GGUF v2/v3 header validation.
- Starts the sidecar immediately with no restart required (`● Ready`).

### CLI Route (`yure model pull`)

```sh
# Download official edama-yure-m20-v2.gguf (URL omitted; pinned SHA-256 + GGUF header verified)
yure model pull

# Or pull a custom model URL and verify its SHA-256 digest
yure model pull --url https://example.com/custom.gguf --sha256 <hex> --out /path/to/model.gguf

# Check detected model, llama-server, cache dir, and runtime dir
yure model status
```

- Verified SHA-256 for `edama-yure-m20-v2.gguf`: `8af4be51bd59010a5d97084437462f034972ecdfc950f4595667d1183938aaac`
- Saved into your local cache (`~/.cache/yure/models/edama-yure-m20-v2.gguf` or OS cache dir) with atomic file replacement.
- Manual `llama-server` setup (optional, also needed on Intel Mac `darwin/amd64`): `brew install llama.cpp` on macOS, or place a binary from [ggml-org/llama.cpp Releases](https://github.com/ggml-org/llama.cpp/releases) on `PATH` (or set `YURE_LLAMA_SERVER=/path/to/llama-server`).

### Use

```sh
# Launch TUI — yure auto-starts llama-server in the background and shuts it down on exit
yure

# Or ask directly from the CLI
yure ask --adult --lang en "Compare 400mL and 500mL when running."
```

- If you already run your own `llama-server` at `http://127.0.0.1:8080`, `yure` reuses it automatically without spawning another process.
- Pass `--no-auto-llm` (or `yure config set auto_llm false`) to disable automatic sidecar startup.

---

## For AI Agents (Claude Code / Codex / Cursor / Zed / T3 Code)

If you want to hand `yure` to an AI coding agent or MCP/ACP host, use one of the two setups below.

### Option A: Copy-Paste Prompt for CLI Coding Agents (Claude Code / Codex / Cursor)

Paste this block to your agent:

```text
You have `yure` installed on PATH (a Pure Go 2D soft-tissue biomechanics CLI porting NatuPy).
Install if missing: `curl -fsSL https://raw.githubusercontent.com/hibalos/yure/main/install.sh | sh`
(Windows: `irm https://raw.githubusercontent.com/hibalos/yure/main/install.ps1 | iex`).
Update to the latest release: `yure update` (or check only: `yure update --check`).

Always pass `--adult` for non-interactive commands (interactive TUI `yure` requires a TTY and exits immediately when stdin is piped).
Useful non-interactive commands:
- Side profile / ablation comparison:
  yure fig --adult --volume 743.54 --condition none --motion run_fitted --lens ablation|garment|fps|physbone
- Half-cycle asymmetry analysis:
  yure fold --adult --volume 400 --condition none --freq 2.7 --amp 20
- Nonlinear resonance sweep (Hz/BPM + bra attenuation):
  yure sweep --adult --volume 743.54 --condition none --compare bra --axes x,y,z
- Motion CSV validation (gravity/axes/fps/zero-rotation):
  yure doctor <motion.csv>
- Natural-language experiment & OpenOPPAI encyclopedia (add `--no-auto-llm` for instant offline deterministic mode):
  yure ask --adult --lang en "<question>"
- Optional 499 MiB local micro-LLM setup (URL omitted, pinned SHA-256 verified):
  yure model pull
  yure model status
```

### Option B: ACP (Agent Client Protocol) Server for Zed / T3 Code / ACP Clients

`yure acp` runs as a **JSON-RPC 2.0 over stdio** ACP server (`stdout` emits only JSON-RPC frames; all logs go to `stderr`).

```json
{
  "agent_servers": {
    "yure": {
      "command": "yure",
      "args": ["acp", "--adult", "--lang", "en"]
    }
  }
}
```

- Without `--adult`, the first prompt enforces an 18+ confirmation gate (`yes` / `y` / `はい` / `/confirm-adult`) before running physics or LLM inference.
- Optional flags: `--lang auto|ja|en`, `--llm-url <url>`, `--model <path>`, `--no-auto-llm`.

#### Available ACP Slash Commands (`available_commands_update`)

| Command | Description | Example |
| --- | --- | --- |
| `/ask <question>` | Natural-language encyclopedia & experiment runner | `/ask What is OpenOPPAI?` |
| `/fig` | Side profile / front mesh / orbit ablation figure | `/fig 400 sports run_unseen` |
| `/fps` | Native / 60fps / 30fps attenuation lens | `/fps 743.54 none run_fitted` |
| `/physbone` | NatuPy vs. PhysBone (amplitude vs. phase) lens | `/physbone 743.54 none run_fitted` |
| `/garment` | `NONE \| BRA \| SPORTS` side-by-side lens | `/garment 743.54 run_fitted` |
| `/fold` | Half-cycle overlay & asymmetry index $AI$ | `/fold 400 none y 2.7 20` |
| `/sweep` | Nonlinear resonance map (`Hz / BPM 168`, optional `bra` diff) | `/sweep 743.54 bra` |
| `/doctor <path.csv>` | Motion-drive CSV diagnostics | `/doctor motion.csv` |
| `/model` | Local model & `llama-server` readiness status | `/model` |

---

## Highlights
- **Pure Go & Numerically Verified**: Reproduces all 52 cases of upstream NatuPy `validation/results.csv` within `0.0011 mm` (`go test ./internal/physics`).
- **Component Ablation**: Replace the 12 one-sided straps with bidirectional linear springs (`Linear Twin`), or toggle quadratic, velocity, forcing, and history terms in real time to observe the exact mm RMSE delta against FEM.
- **2D Scientific Terminal Visualizations**:
  - `yure` / `yure lab`: Interactive workbench with a unified clickable header (`[Compare] Free`, `[Japanese] EN` / `[JA] EN`) and control bar (volume `◀/▶`, garments, view, motion/speed, settings).
    - **Compare Mode**: 30 fps synchronized playback, frame stepping, part ablation, 5 views (`SIDE PROFILE (Z-Y)` → `FRONT MESH (X-Y)` → `ORBIT FRONT (X-Y)` → `ORBIT SIDE (Z-Y)` → `PHASE (Y-Vy)`), 4 lenses (`ablation` / `garment` / `fps` / `physbone`), `[f]` FEM jump, `[s]` settings modal (`+/-` for ±10 mL interpolation, language persistence, one-click Local LLM install), `[?]` help modal, 19-point heatmap, baseline pin comparison, `experiment.toml` + Markdown export, and an always-visible `AI ›` bar backed by a 26-card OpenOPPAI knowledge base.
    - **Free Sway Mode (60 Hz)**: Drag directly on the Braille canvas to apply a virtual force vector (chest-frame approximation, not local contact FEM), release to observe real-time damped sway and 3D `< 1 mm` settling time, click / `i` for a uniform vertical impulse, `←`/`→` for horizontal impulse, and `r` to reset to rest.
  - `yure fig`: Static 3-column Braille comparison (`FEM Ref` vs. `NatuPy` vs. `Linear Twin`, fixed `mm/dot` 1:1 aspect ratio) with `PtP`, `vs FEM %`, and top active strap tension strip. Supports `--lens ablation|garment|fps|physbone` and `--view profile|mesh|orbit`.
  - `yure fold`: Half-cycle inverted overlay and vertical asymmetry index $AI = (U-D)/(U+D)$.
  - `yure sweep`: 2D nonlinear resonance map (frequency × drive amplitude × axis) with dual `Hz / BPM` axis, `RUN 162–180 BPM (★168)` band, resting natural frequency `f₁`, and `--compare bra --axes x,y,z` attenuation heatmaps (`--amps 1,5,10,15,20` default).
  - `yure doctor`: Diagnostics for motion-drive CSVs (gravity `-9.80665`, axis orientation, cm/m confusion, low fps, and zero-angular-velocity translation-only tracking).
  - `yure ask`: Natural-language experiment runner & OpenOPPAI encyclopedia with local `llama-server` + GBNF grammar + 26-card RAG + deterministic consistency guards (automatic fallback on numeric/evidence contradictions, repetition, or leaked JSON), multi-volume comparison, and `--lang auto|ja|en`.
  - `yure config`: Persistent configuration (`path` / `show` / `set <key> <value>`) for language (`auto|ja|en`), default volume/condition, splash, `auto_llm`, `auto_update`, and local LLM settings.
  - `yure update`: Verified self-update (`--check`, `--version vX.Y.Z`) across all 6 release targets (`darwin/{arm64,amd64}`, `linux/{amd64,arm64}`, `windows/{amd64,arm64}`).

## Build & CLI Examples

```sh
go test -race ./...
go build -o yure ./cmd/yure

# 1) Interactive 2D biomechanics workbench (18+ age gate -> NatuPy impulse splash -> Lab)
./yure
./yure --adult --yes --no-splash --lang en --volume 743.54 --condition none

# 2) Static 3-column side profile (FEM vs NatuPy vs Linear Twin)
./yure fig --adult --volume 743.54 --condition none --motion run_fitted

# Front 19-point mesh / N3 orbit / linearly interpolated volume (100.0–984.55 mL)
./yure fig --adult --volume 743.54 --condition none --motion run_fitted --view mesh
./yure fig --adult --volume 743.54 --condition none --motion run_fitted --view orbit --plane front
./yure fig --adult --volume 500 --condition none --motion run_fitted

# 3) Half-cycle fold & asymmetry index AI
./yure fold --adult --volume 400 --condition none --freq 2.7 --amp 20

# 4) 2D nonlinear resonance map (Hz/BPM + f₁) & per-axis bra attenuation
./yure sweep --adult --volume 743.54 --condition none --axis y
./yure sweep --adult --volume 743.54 --condition none --compare bra --axes x,y,z

# 5) Persistent config & language precedence (--lang > YURE_LANG > config.toml > OS locale)
./yure config path
./yure config show
./yure config set lang en
./yure config set default_volume 500
./yure config set auto_update false

# 6) Check or apply self-update
./yure update --check
./yure update
```

## Scientific Integrity & Scope Notes
- Matching upstream NatuPy, adult-body model confirmation is required:
  - `yure` (`yure lab`) starts with a bilingual **18+ age confirmation gate → real-physics NatuPy impulse splash (`743.54 mL / none`) → Workbench**. Use `--adult --yes` to skip the gate (`--yes` alone is rejected) or `--no-splash` to skip the animation.
  - One-shot commands (`fig`, `fold`, `sweep`, `ask`, `dataset`) accept `--adult`; without it, interactive TTY sessions prompt `[y/N]`, while non-TTY/piped/CI runs exit with an error.
- NatuPy is a reduced-order model calibrated against finite-element (FEM) simulations—**not** direct human experimental measurements.
- Every view displays an explicit evidence badge (`[FEM]` / `[MODEL]` / `[DOUBTFUL]` / `[INTERPOLATED]` / `[INTERP/DOUBT]`). Conditions such as `sports` are marked unverified/doubtful upstream, and interpolated volumes are linear coefficient blends between adjacent FEM anchors.

## License & Third-Party Notices
- MIT License — see [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
- Optional local model `edama-yure-m20-v2.gguf` is derived from `third-intelligence/edama-petit-0.1-31b-a3b` (Third Intelligence, Apache License 2.0).
