# yure

> **[English](README.md) | [日本語](README.ja.md)**
>
> *2D soft-tissue biomechanics workbench in your terminal (Pure Go) — TUI の 2 次元空間で、軟組織の揺れを科学する生体力学ワークベンチ CLI*

**`yure`** is a single-binary, zero-Python Pure Go port of [NatuPy](https://github.com/mino-minomushi/NatuPy) (`v0.1.0`, MIT License, Copyright (c) 2026 @ru__ru__ru__ru). Instead of rendering a 3D avatar, `yure` visualizes soft-tissue mechanics in a 2D Braille terminal: side cross-section profiles, 19-point front meshes, component ablation (one-sided straps vs. linear springs), 60 Hz interactive Free Sway, nonlinear resonance maps, Agent Client Protocol (`yure acp`), and optional local LLM + RAG explanations.

## Install

### macOS / Linux

```sh
curl -fsSL https://raw.githubusercontent.com/hibalos/yure/main/install.sh | sh
```

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/hibalos/yure/main/install.ps1 | iex
```

### Run

```sh
yure
```

*(Running `yure` with no subcommand launches the interactive TUI workbench, equivalent to `yure lab`.)*

### With Go

```sh
go install github.com/hibalos/yure/cmd/yure@latest
```

## Highlights
- **Pure Go & Numerically Verified**: Reproduces all 52 cases of upstream NatuPy `validation/results.csv` within `0.0011 mm` (`go test ./internal/physics`).
- **Component Ablation**: Replace the 12 one-sided straps with bidirectional linear springs (`Linear Twin`), or toggle quadratic, velocity, forcing, and history terms in real time to observe the exact mm RMSE delta against FEM.
- **2D Scientific Terminal Visualizations**:
  - `yure` / `yure lab`: Interactive workbench with a unified clickable header (`[Compare] Free`, `[JA] EN`) and control bar (volume `◀/▶`, garments, view, motion/speed, settings).
    - **Compare Mode**: 30 fps synchronized playback, frame stepping, part ablation, 5 views (`SIDE PROFILE (Z-Y)` → `FRONT MESH (X-Y)` → `ORBIT FRONT (X-Y)` → `ORBIT SIDE (Z-Y)` → `PHASE (Y-Vy)`), 4 lenses (`ablation` / `garment` / `fps` / `physbone`), `[f]` FEM jump, `[s]` settings modal (`+/-` for ±10 mL interpolation, language persistence), `[?]` help modal, 19-point heatmap, baseline pin comparison, `experiment.toml` + Markdown export, and an always-visible `AI ›` bar backed by a 26-card OpenOPPAI knowledge base.
    - **Free Sway Mode (60 Hz)**: Drag directly on the Braille canvas to apply a virtual force vector (chest-frame approximation, not local contact FEM), release to observe real-time damped sway and 3D `< 1 mm` settling time, click / `i` for a uniform vertical impulse, `←`/`→` for horizontal impulse, and `r` to reset to rest.
  - `yure fig`: Static 3-column Braille comparison (`FEM Ref` vs. `NatuPy` vs. `Linear Twin`, fixed `mm/dot` 1:1 aspect ratio) with `PtP`, `vs FEM %`, and top active strap tension strip. Supports `--lens ablation|garment|fps|physbone` and `--view profile|mesh|orbit`.
  - `yure fold`: Half-cycle inverted overlay and vertical asymmetry index $AI = (U-D)/(U+D)$.
  - `yure sweep`: 2D nonlinear resonance map (frequency × drive amplitude × axis) with dual `Hz / BPM` axis, `RUN 162–180 BPM (★168)` band, resting natural frequency `f₁`, and `--compare bra --axes x,y,z` attenuation heatmaps (`--amps 1,5,10,15,20` default).
  - `yure doctor`: Diagnostics for motion-drive CSVs (gravity `-9.80665`, axis orientation, cm/m confusion, low fps, and zero-angular-velocity translation-only tracking).
  - `yure ask`: Natural-language experiment runner & OpenOPPAI encyclopedia with local `llama-server` + GBNF grammar + 26-card RAG + deterministic consistency guards (automatic fallback on numeric/evidence contradictions, repetition, or leaked JSON), multi-volume comparison, and `--lang auto|ja|en`.
  - `yure config`: Persistent configuration (`path` / `show` / `set <key> <value>`) for language (`auto|ja|en`), default volume/condition, splash, and local LLM settings.

## Build & CLI Usage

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

# Compare3 lenses (FPS / PhysBone / Garment)
./yure fig --adult --volume 743.54 --condition none --motion run_fitted --lens fps
./yure fig --adult --volume 743.54 --condition none --motion run_fitted --lens physbone
./yure fig --adult --volume 743.54 --motion run_fitted --lens garment

# 5) Persistent config & language precedence (--lang > YURE_LANG > config.toml > OS locale)
./yure config path
./yure config show
./yure config set lang en
./yure config set default_volume 500

# 6) Optional local micro-LLM (auto-managed llama-server sidecar or manual server)
./yure model status
./yure model path
./yure model pull --url <https://.../edama-yure-m20-v2.gguf>

./yure ask --adult --lang en "Compare 400mL and 500mL when running."
./yure ask --adult --no-auto-llm --lang en "What is NatuPy?"
llama-server -m /path/to/edama-yure-m20-v2.gguf --port 8080
```

### Always-Visible `AI ›` Bar & Knowledge Panel in `yure`

`yure` starts with focus on the bottom `AI › ` input bar (native cursor, `↑/↓` history + draft restoration, NFC-normalized paste, and `Space`/`←`/`→` playback or impulse controls when empty). Press `Tab` to switch between input and canvas focus (`Esc` cancels in-flight AI or closes overlays without quitting; quit via `q` on canvas or `Ctrl+C` anywhere).

- **Direct TUI control**: `switch to 400mL bikini` / `free sway mode` / `compare 30fps and 60fps`
- **Encyclopedia & grounded explanations**: `What is NatuPy?` / `What is free sway?` / `Explain why one-sided straps reduce downward drop`
- **Continuous volume interpolation**: Any finite value in `100.0–984.55 mL` is supported; intermediate values are clearly tagged `[INTERPOLATED]` or `[INTERP/DOUBT]`.
- **Mouse & click controls**: Click header `[Compare] Free` and `[Japanese] EN` (`[JA] EN` on 80-col terminals) to switch mode/language, use Row 1 buttons for volume/garment/view/motion/settings, click canvas to drag or impulse in Free Sway, and scroll answers or modals with the mouse wheel.
- **Offline mode**: When no `llama-server` is running, `yure` falls back within 2 seconds to deterministic command parsing + embedded 26-card RAG summaries + verified model estimates.

## ACP (Agent Client Protocol) Integration

`yure acp` runs as an **Agent Client Protocol (JSON-RPC 2.0 over stdio)** server for Zed, T3 Code, and other ACP clients.

- **Clean stdio**: `stdout` emits only newline-delimited JSON-RPC 2.0 frames; all logs and sidecar notices go to `stderr`.
- **Non-blocking startup**: `initialize` responds immediately; local `llama-server` starts lazily on the first post-confirmation prompt and shuts down cleanly on exit.
- **Age & scope gate**: Without `--adult`, the first prompt requests 18+ confirmation (`yes` / `y` / `はい` / `/confirm-adult`) before running physics or LLM inference.

```json
{
  "agent_servers": {
    "yure": {
      "command": "/path/to/yure",
      "args": ["acp", "--adult", "--lang", "en"]
    }
  }
}
```

### Slash Commands (`available_commands_update`)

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

## Scientific Integrity & Scope Notes
- Matching upstream NatuPy, adult-body model confirmation is required:
  - `yure` (`yure lab`) starts with a bilingual **18+ age confirmation gate → real-physics NatuPy impulse splash (`743.54 mL / none`) → Workbench**. Use `--adult --yes` to skip the gate (`--yes` alone is rejected) or `--no-splash` to skip the animation.
  - One-shot commands (`fig`, `fold`, `sweep`, `ask`, `dataset`) accept `--adult`; without it, interactive TTY sessions prompt `[y/N]`, while non-TTY/piped/CI runs exit with an error.
- NatuPy is a reduced-order model calibrated against finite-element (FEM) simulations—**not** direct human experimental measurements.
- Every view displays an explicit evidence badge (`[FEM]` / `[MODEL]` / `[DOUBTFUL]` / `[INTERPOLATED]` / `[INTERP/DOUBT]`). Conditions such as `sports` are marked unverified/doubtful upstream, and interpolated volumes are linear coefficient blends between adjacent FEM anchors.

## License & Third-Party Notices
- MIT License — see [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
