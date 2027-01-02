# Third-Party Notices

This project includes a Pure Go port of the mathematical model, coefficient data,
and validation FEM datasets from **NatuPy** (`mino-minomushi/NatuPy`).

---

## NatuPy

- Repository: https://github.com/mino-minomushi/NatuPy
- Commit pinned: `1a670c3` (v0.1.0; physics coefficients and validation data are identical to v0.2.0 `631e85f`)
- License: MIT License

```text
MIT License

Copyright (c) 2026 るー (@ru__ru__ru__ru)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

---

## gait-motion-lab

`internal/physics/assets/validation/run_unseen.csv.gz` is derived from NatuPy's
`validation/run_unseen.csv`, the thorax input of a running motion based on
[gait-motion-lab](https://github.com/na-bey/gait-motion-lab). The FEM
displacements in `internal/physics/assets/validation/fem/*_run_unseen.csv.gz`
were computed from it. No code from that project is included. Its license:

```text
MIT License

Copyright (c) 2026 Gait Motion contributors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

---

## Go Module Dependencies

The compiled `yure` binary statically links the following third-party Go modules.
Full license texts are distributed with each module in the Go module cache.

### Direct Dependencies

| Module | License | Copyright |
| --- | --- | --- |
| `github.com/coder/acp-go-sdk` (`v0.20.0`) | Apache-2.0 | Agent Client Protocol / Coder contributors |
| `charm.land/bubbletea/v2` (`v2.4.2`) | MIT | Copyright (c) 2020-2026 Charmbracelet, Inc. |
| `charm.land/bubbles/v2` (`v2.2.2`) | MIT | Copyright (c) 2020-2026 Charmbracelet, Inc. |
| `charm.land/lipgloss/v2` (`v2.1.2`) | MIT | Copyright (c) 2021-2026 Charmbracelet, Inc. |
| `github.com/mattn/go-runewidth` (`v0.0.34`) | MIT | Copyright (c) 2016 Yasuhiro Matsumoto |
| `golang.org/x/term` (`v0.49.0`) | BSD-3-Clause | Copyright 2009 The Go Authors |
| `golang.org/x/text` (`v0.3.8`) | BSD-3-Clause | Copyright (c) 2009 The Go Authors. All rights reserved. |

### Key Indirect Dependencies

| Module | License | Copyright |
| --- | --- | --- |
| `golang.org/x/sync` (`v0.22.0`) | BSD-3-Clause | Copyright 2009 The Go Authors |
| `golang.org/x/sys` (`v0.51.0`) | BSD-3-Clause | Copyright 2009 The Go Authors |
| `github.com/charmbracelet/colorprofile` (`v0.4.3`) | MIT | Copyright (c) 2020-2024 Charmbracelet, Inc |
| `github.com/charmbracelet/ultraviolet` | MIT | Copyright (c) 2025 Charmbracelet, Inc |
| `github.com/charmbracelet/x/ansi` (`v0.12.0`) | MIT | Copyright (c) 2023 Charmbracelet, Inc. |
| `github.com/charmbracelet/x/term` (`v0.2.2`) | MIT | Copyright (c) 2023 Charmbracelet, Inc. |
| `github.com/charmbracelet/x/termios` (`v0.1.1`) | MIT | Copyright (c) 2023 Charmbracelet, Inc. |
| `github.com/charmbracelet/x/windows` (`v0.2.2`) | MIT | Copyright (c) 2023 Charmbracelet, Inc. |
| `github.com/clipperhouse/displaywidth` (`v0.11.0`) | MIT | Copyright (c) 2025 Matt Sherman |
| `github.com/clipperhouse/uax29/v2` (`v2.7.0`) | MIT | Copyright (c) 2020 Matt Sherman |
| `github.com/lucasb-eyer/go-colorful` (`v1.4.1`) | MIT | Copyright (c) 2013 Lucas Beyer |
| `github.com/muesli/cancelreader` (`v0.2.2`) | MIT | Copyright (c) 2022 Erik Geiser and Christian Muehlhaeuser |
| `github.com/rivo/uniseg` | MIT | Copyright (c) 2019 Oliver Kuederle |
| `github.com/xo/terminfo` (`v1.0.0`) | MIT | Copyright (c) 2016 Anmol Sethi |
| `github.com/atotto/clipboard` (`v0.1.4`) | BSD-3-Clause | Copyright (c) 2013 Ato Araki. All rights reserved. |
| `github.com/bits-and-blooms/bitset` (`v1.24.6`) | BSD-3-Clause | Copyright (c) 2014 the bitset authors. All rights reserved. |

---

## Optional Local LLM Components (Not Bundled in Binary)

The following third-party components are **not** embedded in the `yure` binary.
They are downloaded into yure's cache directory only when the user explicitly
runs `yure model pull` or clicks the one-click local LLM install button in the TUI.

### edama-petit-0.1-31b-a3b (Base Model for `edama-yure-m20-v2.gguf`)

- Source: `third-intelligence/edama-petit-0.1-31b-a3b` (Third Intelligence)
- License: Apache License 2.0
- Note: The optional quantized model `edama-yure-m20-v2.gguf` is fine-tuned and
  derived from `third-intelligence/edama-petit-0.1-31b-a3b` under the Apache
  License 2.0.

### llama.cpp (`ggml-org/llama.cpp`)

- Repository: https://github.com/ggml-org/llama.cpp
- Release pinned for optional auto-install: `b13895`
- License: MIT License
- Note: Only downloaded into yure's runtime cache when no existing
  `llama-server` executable is detected on the system; system `PATH` is not
  modified.
