#!/usr/bin/env python3
"""
run_yure_m20_l4.py — End-to-End Colab L4 (24 GB) STE-QAT SFT & GGUF-Patch Builder
for `edama-yure-m20` (~460 MB micro domestic Japanese OpenOPPAI + yure TUI model).

Key design:
  - Starts directly from the already 1.9M-token-distilled 29L `step6b_M29-Bal-v2_deployed.bin`
    (828 MiB) — zero 62 GB 52L download, zero RAM OOM on Colab L4 (52.9 GiB RAM).
  - Slices 29L -> 20L (`MEMEM*EME*EM*EME*EME`, 7M/9E/4*, zero MM/**/EEE, every * -> E,
    L0..L8 + L50..L51 preserved) and MoE `K=24, M=768, k=6` -> `K=12, M=512, k=4`.
  - Runs exact step-cached STE-QAT (`Q4_0` / `Q2_0` / `PTQ1_0`) with `KahanBF16AdamW`
    at exact `BS=1` (Mamba-2 parity-safe) + `grad_accum=16` on `yure dataset` JSONL.
  - Preserves edama's P0 BPE `</think>` (65025) boundary and freezes `token_embd.weight`
    at bit-exact `Q4_0` and `e_score_correction_bias`.
  - Packs bit-exact `edama-yure-m20_deployed.bin` (~440 MiB) + `.json`, then unpacks
    those exact bytes back to verify true deployed eval loss & 4-task free generations.
"""

from __future__ import annotations

import argparse
import gc
import json
import math
import os
import random
import sys
import time
import unicodedata
from dataclasses import dataclass
from pathlib import Path
from typing import Any

os.environ.setdefault("PYTORCH_CUDA_ALLOC_CONF", "expandable_segments:False")
os.environ.setdefault("HF_HUB_DISABLE_IMPLICIT_TOKEN", "1")

import numpy as np
import torch
import torch.nn as nn
import torch.nn.functional as F

SCRIPT_DIR = Path(__file__).resolve().parent
for cand in (SCRIPT_DIR, Path("/mnt/gcs/edama-voice-companion/step4_inputs")):
    if cand.exists() and str(cand) not in sys.path:
        sys.path.insert(0, str(cand))


def copy_buffered(src: Path, dst: Path, chunk_bytes: int = 16 * 1024 * 1024) -> None:
    """Sequential buffered copy (avoids sendfile/mmap stalls on GCSFuse)."""
    dst.parent.mkdir(parents=True, exist_ok=True)
    tmp = dst.with_suffix(dst.suffix + ".part")
    with src.open("rb") as fi, tmp.open("wb") as fo:
        while True:
            buf = fi.read(chunk_bytes)
            if not buf:
                break
            fo.write(buf)
    tmp.replace(dst)

PATTERN_52 = "MEMEM*EMEMEM*EMEMEM*EMEMEM*EMEMEM*EMEMEMEM*EMEMEMEME"
HIDDEN_DIM = 2688
SHARED_INTER = 3712
VOCAB_SIZE = 65280
EOS_ID = 65001
THINK_CLOSE_ID = 65025

# Exact 20L subset of M29-Bal-v2 (indices into 29L M29-Bal-v2):
# Pattern: MEMEM*EME*EM*EME*EME (7M / 9E / 4*, zero MM/**/EEE, every * followed by E)
KEEP_LAYERS_M29_V2 = [
    0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 12, 13, 18, 19, 24, 26,
    29, 30, 31, 33, 40, 41, 45, 47, 48, 49, 50, 51,
]
M29_SUBSET_IDX_20L = [0, 1, 2, 3, 4, 5, 6, 7, 8, 11, 12, 13, 14, 15, 18, 19, 20, 21, 27, 28]
KEEP_LAYERS_M20_52L = [KEEP_LAYERS_M29_V2[i] for i in M29_SUBSET_IDX_20L]
PATTERN_M20 = "".join(PATTERN_52[l] for l in KEEP_LAYERS_M20_52L)
assert PATTERN_M20 == "MEMEM*EME*EM*EME*EME", f"Bad pattern: {PATTERN_M20}"
assert "MM" not in PATTERN_M20 and "**" not in PATTERN_M20 and "EEE" not in PATTERN_M20
assert all(PATTERN_M20[i + 1] == "E" for i, c in enumerate(PATTERN_M20) if c == "*")


@dataclass
class YureMobileSpec:
    name: str = "M20-Yure-Micro"
    n_mamba: int = 7
    n_moe: int = 9
    n_attn: int = 4
    k_routed: int = 12
    m_routed: int = 512
    top_k: int = 4
    emb_quant: str = "q4_0"
    out_quant: str = "q4_0"
    shared_quant: str = "q2_0"
    attn_quant: str = "q4_0"
    mamba_quant: str = "q4_0"


# ===========================================================================
# 1. Exact Q4_0 / Q2_0 / PTQ1_0 Pack & Unpack + STE Quantizers
# ===========================================================================

def pack_q4_0_np(arr_f32: np.ndarray) -> bytes:
    x = np.ascontiguousarray(arr_f32, dtype=np.float32)
    assert x.shape[-1] % 32 == 0
    w = x.reshape(-1, 32)
    idx = np.argmax(np.abs(w), axis=1)
    max_val = w[np.arange(w.shape[0]), idx]
    d4 = (max_val / -8.0).astype(np.float16)
    d4_f = d4.astype(np.float32)[:, None]
    inv_d = np.where(d4_f != 0.0, 1.0 / np.where(d4_f != 0.0, d4_f, 1.0), 0.0)
    q4 = np.clip(np.trunc(w * inv_d + 8.5), 0, 15).astype(np.uint8)
    packed = (q4[:, :16] | (q4[:, 16:] << 4)).astype(np.uint8)
    out = np.empty((w.shape[0], 18), dtype=np.uint8)
    out[:, :2] = d4.view(np.uint8).reshape(-1, 2)
    out[:, 2:] = packed
    return out.tobytes()


def dequantize_q4_0_np(raw: bytes) -> np.ndarray:
    buf = np.frombuffer(raw, dtype=np.uint8)
    assert buf.size % 18 == 0, f"Invalid Q4_0 byte length: {buf.size}"
    blocks = buf.reshape(-1, 18)
    d = blocks[:, :2].copy().view(np.float16).astype(np.float32)  # [nb, 1]
    qs = blocks[:, 2:]  # [nb, 16]
    lo = (qs & 0x0F).astype(np.float32) - 8.0
    hi = (qs >> 4).astype(np.float32) - 8.0
    return (np.concatenate([lo, hi], axis=1) * d).reshape(-1)


def fake_quant_q4_0_exact(w: torch.Tensor) -> torch.Tensor:
    orig_shape = w.shape
    wf = w.detach().float().reshape(-1, 32)
    idx = torch.argmax(wf.abs(), dim=-1, keepdim=True)
    max_val = torch.gather(wf, -1, idx)
    d = (max_val / -8.0).to(torch.float16).float()
    safe_d = torch.where(d != 0.0, d, torch.ones_like(d))
    inv_d = torch.where(d != 0.0, 1.0 / safe_d, torch.zeros_like(d))
    q = torch.clamp(torch.trunc(wf * inv_d + 8.5), 0.0, 15.0)
    wq = (q - 8.0) * d
    return wq.reshape(orig_shape).to(w.dtype)


def fake_quant_q2_0_exact(w: torch.Tensor) -> torch.Tensor:
    from step4_quant_ops import solve_q2_0_blocks_torch
    sig, a, c = solve_q2_0_blocks_torch(w)
    return (((sig * a).unsqueeze(-1) * c.float()).reshape(w.shape)).to(w.dtype)


def fake_quant_ptq1_0_exact(w: torch.Tensor) -> torch.Tensor:
    from step4_quant_ops import solve_ptq1_0_blocks_torch
    a, c = solve_ptq1_0_blocks_torch(w)
    return ((a.unsqueeze(-1) * c.float()).reshape(w.shape)).to(w.dtype)


def quantize_exact(w: torch.Tensor, mode: str) -> torch.Tensor:
    if mode == "q4_0":
        return fake_quant_q4_0_exact(w)
    if mode == "q2_0":
        return fake_quant_q2_0_exact(w)
    if mode == "ptq1_0":
        return fake_quant_ptq1_0_exact(w)
    if mode == "bf16":
        return w.detach()
    raise ValueError(f"Unknown quant mode: {mode}")


# ===========================================================================
# 2. Step-Cached STE Linear & Grouped-MM PTQ1_0 MoE Experts
# ===========================================================================

class _RoutedMoEFunction(torch.autograd.Function):
    @staticmethod
    def forward(ctx, x_sorted, w_sorted, up_proj, down_proj, counts):
        r = torch.empty((x_sorted.shape[0], up_proj.shape[1]), device=x_sorted.device, dtype=up_proj.dtype)
        ye_raw = torch.empty((x_sorted.shape[0], x_sorted.shape[1]), device=x_sorted.device, dtype=up_proj.dtype)
        off = 0
        for e_id, c in enumerate(counts):
            if c == 0:
                continue
            xe = x_sorted[off : off + c]
            re = F.relu(F.linear(xe, up_proj[e_id]))
            r[off : off + c] = re
            ye_raw[off : off + c] = F.linear(re * re, down_proj[e_id])
            off += c
        y_all = ye_raw.float() * w_sorted
        ctx.save_for_backward(x_sorted, w_sorted, up_proj, down_proj, r, ye_raw)
        ctx.counts = counts
        return y_all

    @staticmethod
    def backward(ctx, grad_y_all):
        x_sorted, w_sorted, up_proj, down_proj, r, ye_raw = ctx.saved_tensors
        counts = ctx.counts
        grad_x = torch.empty_like(x_sorted)
        grad_w = (grad_y_all.float() * ye_raw.float()).sum(dim=-1, keepdim=True)
        grad_up = torch.zeros_like(up_proj)
        grad_dn = torch.zeros_like(down_proj)
        w_dt = up_proj.dtype
        off = 0
        for e_id, c in enumerate(counts):
            if c == 0:
                continue
            xe = x_sorted[off : off + c]
            we = w_sorted[off : off + c]
            re = r[off : off + c]
            h = re * re
            gy = grad_y_all[off : off + c].float()
            gy_w = (gy * we).to(w_dt)
            grad_dn[e_id] = gy_w.transpose(0, 1) @ h
            gh = (gy_w @ down_proj[e_id]).float()
            gz = (gh * (2.0 * re.float())).to(w_dt)
            grad_up[e_id] = gz.transpose(0, 1) @ xe
            grad_x[off : off + c] = (gz @ up_proj[e_id]).to(x_sorted.dtype)
            off += c
        return grad_x, grad_w, grad_up, grad_dn, None


class _GroupedMoEFunction(torch.autograd.Function):
    @staticmethod
    def forward(ctx, x_sorted, w_sorted, up_proj, down_proj, offs_i32):
        r = F.relu(torch._grouped_mm(x_sorted, up_proj.transpose(1, 2), offs=offs_i32))
        h = r * r
        ye_raw = torch._grouped_mm(h, down_proj.transpose(1, 2), offs=offs_i32)
        y_all = ye_raw.float() * w_sorted
        ctx.save_for_backward(x_sorted, w_sorted, up_proj, down_proj, r, ye_raw, offs_i32)
        return y_all

    @staticmethod
    def backward(ctx, grad_y_all):
        x_sorted, w_sorted, up_proj, down_proj, r, ye_raw, offs_i32 = ctx.saved_tensors
        w_dt = up_proj.dtype
        gy = grad_y_all.float()
        grad_w = (gy * ye_raw.float()).sum(dim=-1, keepdim=True)
        gy_w = (gy * w_sorted).to(w_dt)
        h = r * r
        grad_dn = torch._grouped_mm(gy_w.transpose(0, 1), h, offs=offs_i32)
        gh = torch._grouped_mm(gy_w, down_proj, offs=offs_i32).float()
        gz = (gh * (2.0 * r.float())).to(w_dt)
        grad_up = torch._grouped_mm(gz.transpose(0, 1), x_sorted, offs=offs_i32)
        grad_x = torch._grouped_mm(gz, up_proj, offs=offs_i32).to(x_sorted.dtype)
        return grad_x, grad_w, grad_up, grad_dn, None


def probe_grouped_mm_cuda() -> bool:
    if not hasattr(torch, "_grouped_mm") or not torch.cuda.is_available():
        return False
    try:
        torch.manual_seed(0)
        K_t, M_t, H_t = 12, 128, 256
        up0 = torch.randn((K_t, M_t, H_t), device="cuda:0", dtype=torch.bfloat16) * 0.05
        dn0 = torch.randn((K_t, H_t, M_t), device="cuda:0", dtype=torch.bfloat16) * 0.05
        cnt_list = [0 if i % 3 == 0 else (i % 7 + 2) for i in range(K_t)]
        offs = torch.tensor(cnt_list, device="cuda:0", dtype=torch.int32).cumsum(0).to(torch.int32)
        n_tot = int(sum(cnt_list))
        x0 = torch.randn((n_tot, H_t), device="cuda:0", dtype=torch.bfloat16) * 0.5
        w0 = torch.rand((n_tot, 1), device="cuda:0", dtype=torch.float32) * 0.5
        go = torch.randn((n_tot, H_t), device="cuda:0", dtype=torch.float32)

        x_r, w_r, u_r, d_r = [t.clone().requires_grad_(True) for t in (x0, w0, up0, dn0)]
        (_RoutedMoEFunction.apply(x_r, w_r, u_r, d_r, cnt_list) * go).sum().backward()
        x_g, w_g, u_g, d_g = [t.clone().requires_grad_(True) for t in (x0, w0, up0, dn0)]
        (_GroupedMoEFunction.apply(x_g, w_g, u_g, d_g, offs) * go).sum().backward()

        def _cos(a, b):
            af, bf = a.detach().float().reshape(-1), b.detach().float().reshape(-1)
            return float((af @ bf) / (af.norm() * bf.norm() + 1e-12))

        assert min(_cos(x_g.grad, x_r.grad), _cos(u_g.grad, u_r.grad), _cos(d_g.grad, d_r.grad)) > 0.999
        print(">>> _grouped_mm CUDA Parity Gate PASS", flush=True)
        return True
    except Exception as e:
        print(f">>> _grouped_mm unavailable ({type(e).__name__}: {e}) -> fallback to _RoutedMoEFunction", flush=True)
        return False


class StepCachedSTELinear(nn.Module):
    def __init__(self, weight_bf16: torch.Tensor, quant_mode: str, bias: torch.Tensor | None = None):
        super().__init__()
        self.quant_mode = quant_mode
        self.weight = nn.Parameter(weight_bf16.detach().clone().to(torch.bfloat16))
        self.bias = nn.Parameter(bias.detach().clone()) if bias is not None else None
        self.register_buffer("_wq", torch.empty_like(self.weight), persistent=False)
        self._cache_valid = False

    @torch.no_grad()
    def refresh_ste_cache(self) -> None:
        self._wq.copy_(quantize_exact(self.weight, self.quant_mode))
        self._cache_valid = True

    def forward(self, x: torch.Tensor) -> torch.Tensor:
        if not self._cache_valid:
            self.refresh_ste_cache()
        if self.training and self.weight.requires_grad:
            w = self.weight + (self._wq - self.weight.detach())
        else:
            w = self._wq
        return F.linear(x, w.to(x.dtype), self.bias.to(x.dtype) if self.bias is not None else None)


class StepCachedSTEGroupedPTQ1Experts(nn.Module):
    def __init__(self, up_bf16: torch.Tensor, dn_bf16: torch.Tensor, use_grouped_mm: bool = False):
        super().__init__()
        self.k_val = int(up_bf16.shape[0])
        self.m_val = int(up_bf16.shape[1])
        self.use_grouped_mm = use_grouped_mm
        self.up_proj = nn.Parameter(up_bf16.detach().clone().to(torch.bfloat16).contiguous())
        self.down_proj = nn.Parameter(dn_bf16.detach().clone().to(torch.bfloat16).contiguous())
        self.register_buffer("_up_q", torch.empty_like(self.up_proj), persistent=False)
        self.register_buffer("_dn_q", torch.empty_like(self.down_proj), persistent=False)
        self._cache_valid = False

    @torch.no_grad()
    def refresh_ste_cache(self) -> None:
        self._up_q.copy_(fake_quant_ptq1_0_exact(self.up_proj))
        self._dn_q.copy_(fake_quant_ptq1_0_exact(self.down_proj))
        self._cache_valid = True

    def forward(self, hidden_states: torch.Tensor, top_k_index: torch.Tensor, top_k_weights: torch.Tensor) -> torch.Tensor:
        if not self._cache_valid:
            self.refresh_ste_cache()
        if self.training and self.up_proj.requires_grad:
            up_eff = self.up_proj + (self._up_q - self.up_proj.detach())
            dn_eff = self.down_proj + (self._dn_q - self.down_proj.detach())
        else:
            up_eff = self._up_q
            dn_eff = self._dn_q

        orig_shape = hidden_states.shape
        x_flat = hidden_states.reshape(-1, orig_shape[-1])
        top_k = top_k_index.shape[-1]
        idx_1d = top_k_index.reshape(-1)
        w_1d = top_k_weights.reshape(-1).float()
        order = torch.argsort(idx_1d, stable=False)
        tok_sorted = torch.div(order, top_k, rounding_mode="floor")
        counts_t = torch.bincount(idx_1d, minlength=self.k_val)
        x_sorted = x_flat.index_select(0, tok_sorted).to(up_eff.dtype)
        w_sorted = w_1d.index_select(0, order).unsqueeze(-1)

        if self.use_grouped_mm and x_sorted.is_cuda and x_sorted.dtype == torch.bfloat16:
            offs_i32 = counts_t.cumsum(0).to(torch.int32)
            y_all = _GroupedMoEFunction.apply(x_sorted, w_sorted, up_eff, dn_eff, offs_i32)
        else:
            y_all = _RoutedMoEFunction.apply(x_sorted, w_sorted, up_eff, dn_eff, counts_t.tolist())

        out_fp32 = torch.zeros(x_flat.shape, device=x_flat.device, dtype=torch.float32)
        out_fp32 = out_fp32.index_add(0, tok_sorted, y_all)
        return out_fp32.to(hidden_states.dtype).reshape(orig_shape)


def refresh_all_ste_caches(model: nn.Module) -> float:
    t0 = time.time()
    for m in model.modules():
        if hasattr(m, "refresh_ste_cache"):
            m.refresh_ste_cache()
    return time.time() - t0


# ===========================================================================
# 3. Unpack 29L M29-Bal-v2 Deployed Binary & Slice into 20L M20-Yure-Micro
# ===========================================================================

class DeployedReader:
    def __init__(self, json_path: Path, bin_path: Path):
        self.manifest = json.loads(json_path.read_text(encoding="utf-8"))
        self.bin_path = bin_path
        self.index = {t["name"]: t for t in self.manifest["tensors"]}

    def read_tensor(self, name: str) -> np.ndarray:
        from step4_quant_ops import unpack_ptq1_0, unpack_q2_0

        info = self.index[name]
        shape = tuple(reversed(info["dims"]))
        with self.bin_path.open("rb") as f:
            f.seek(info["offset"])
            raw = f.read(info["nbytes"])
        ttype = int(info["ttype"])
        if ttype == 0:
            return np.frombuffer(raw, dtype=np.float32).copy().reshape(shape)
        if ttype == 2:
            return dequantize_q4_0_np(raw).reshape(shape)
        if ttype == 42:
            return unpack_q2_0(raw).reshape(shape)
        if ttype == 143:
            return unpack_ptq1_0(raw).reshape(shape)
        raise ValueError(f"Unsupported ttype {ttype} for {name}")


def build_m20_from_m29(
    m29_json: Path,
    m29_bin: Path,
    hf_repo: str,
    spec: YureMobileSpec,
    device: torch.device,
    use_grouped_mm: bool,
):
    from transformers import AutoConfig, AutoModelForCausalLM

    reader = DeployedReader(m29_json, m29_bin)
    m29_pat = reader.manifest["pattern"]
    assert len(m29_pat) == 29, f"Expected 29L M29 manifest, got {len(m29_pat)}"

    type_map = {"M": "mamba", "E": "moe", "*": "attention"}
    cfg_kwargs: dict[str, Any] = {"trust_remote_code": True}
    if Path(hf_repo).exists():
        cfg_kwargs["local_files_only"] = True
    else:
        cfg_kwargs["token"] = False
    base_cfg = AutoConfig.from_pretrained(hf_repo, **cfg_kwargs)
    cfg_dict = base_cfg.to_dict()
    cfg_dict.pop("hybrid_override_pattern", None)
    cfg_dict["num_hidden_layers"] = len(M29_SUBSET_IDX_20L)
    cfg_dict["layers_block_type"] = [type_map[c] for c in PATTERN_M20]
    cfg_dict["n_routed_experts"] = spec.k_routed
    cfg_dict["moe_intermediate_size"] = spec.m_routed
    cfg_dict["num_experts_per_tok"] = spec.top_k
    cfg = type(base_cfg).from_dict(cfg_dict)
    cfg.use_kernels = False

    with torch.device("meta"):
        student = AutoModelForCausalLM.from_config(cfg, trust_remote_code=True)
    student = student.to(dtype=torch.bfloat16).to_empty(device="cpu")

    # Globals
    emb = torch.from_numpy(reader.read_tensor("token_embd.weight")).to(torch.bfloat16)
    student.model.embeddings.weight.data.copy_(emb)
    student.model.norm_f.weight.data.copy_(torch.from_numpy(reader.read_tensor("output_norm.weight")).to(torch.bfloat16))
    lm_w = torch.from_numpy(reader.read_tensor("output.weight")).to(torch.bfloat16)
    student.lm_head = StepCachedSTELinear(lm_w, spec.out_quant)

    for new_l, src_l in enumerate(M29_SUBSET_IDX_20L):
        ltype = m29_pat[src_l]
        assert ltype == PATTERN_M20[new_l], f"Layer type mismatch at new_l={new_l} src_l={src_l}: {ltype} vs {PATTERN_M20[new_l]}"
        layer = student.model.layers[new_l]
        layer.norm.weight.data.copy_(torch.from_numpy(reader.read_tensor(f"blk.{src_l}.attn_norm.weight")).to(torch.bfloat16))

        if ltype == "M":
            m = layer.mixer
            m.in_proj = StepCachedSTELinear(torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ssm_in.weight")), spec.mamba_quant)
            m.out_proj = StepCachedSTELinear(torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ssm_out.weight")), spec.mamba_quant)
            conv_w = torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ssm_conv1d.weight")).unsqueeze(1)
            m.conv1d.weight.data.copy_(conv_w.to(m.conv1d.weight.dtype))
            m.conv1d.bias.data.copy_(torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ssm_conv1d.bias")).to(m.conv1d.bias.dtype))
            ssm_a = torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ssm_a")).float()
            m.A_log.data.copy_(torch.log(torch.clamp(-ssm_a, min=1e-12)).to(m.A_log.dtype))
            m.D.data.copy_(torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ssm_d")).to(m.D.dtype))
            m.dt_bias.data.copy_(torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ssm_dt.bias")).to(m.dt_bias.dtype))
            m.norm.weight.data.copy_(torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ssm_norm.weight")).to(m.norm.weight.dtype))

        elif ltype == "*":
            a = layer.mixer
            a.q_proj = StepCachedSTELinear(torch.from_numpy(reader.read_tensor(f"blk.{src_l}.attn_q.weight")), spec.attn_quant)
            a.k_proj = StepCachedSTELinear(torch.from_numpy(reader.read_tensor(f"blk.{src_l}.attn_k.weight")), spec.attn_quant)
            a.v_proj = StepCachedSTELinear(torch.from_numpy(reader.read_tensor(f"blk.{src_l}.attn_v.weight")), spec.attn_quant)
            a.o_proj = StepCachedSTELinear(torch.from_numpy(reader.read_tensor(f"blk.{src_l}.attn_output.weight")), spec.attn_quant)

        elif ltype == "E":
            e = layer.mixer
            e.shared_experts.up_proj = StepCachedSTELinear(
                torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ffn_up_shexp.weight")), spec.shared_quant
            )
            e.shared_experts.down_proj = StepCachedSTELinear(
                torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ffn_down_shexp.weight")), spec.shared_quant
            )
            gate_w = torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ffn_gate_inp.weight")).float()
            gate_b = torch.from_numpy(reader.read_tensor(f"blk.{src_l}.exp_probs_b.bias")).float()
            up_full = torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ffn_up_exps.weight")).float()   # [24, 768, 2688]
            dn_full = torch.from_numpy(reader.read_tensor(f"blk.{src_l}.ffn_down_exps.weight")).float() # [24, 2688, 768]

            # Select top K=12 experts by router + weight importance, then top M=512 neurons per expert
            e_scores = gate_w.norm(dim=1) * (up_full.flatten(1).norm(dim=1) * dn_full.flatten(1).norm(dim=1)).sqrt()
            top_e = torch.topk(e_scores, k=spec.k_routed, largest=True).indices.sort().values
            e.gate.weight.data.copy_(gate_w[top_e].to(e.gate.weight.dtype))
            e.gate.e_score_correction_bias.data.copy_(gate_b[top_e].to(e.gate.e_score_correction_bias.dtype))

            up_sliced = torch.empty((spec.k_routed, spec.m_routed, HIDDEN_DIM), dtype=torch.bfloat16)
            dn_sliced = torch.empty((spec.k_routed, HIDDEN_DIM, spec.m_routed), dtype=torch.bfloat16)
            for ei, orig_e in enumerate(top_e.tolist()):
                imp = up_full[orig_e].norm(dim=1) * dn_full[orig_e].norm(dim=0)
                top_m = torch.topk(imp, k=spec.m_routed, largest=True).indices.sort().values
                up_sliced[ei] = up_full[orig_e, top_m, :].to(torch.bfloat16)
                dn_sliced[ei] = dn_full[orig_e, :, top_m].to(torch.bfloat16)
            e.experts = StepCachedSTEGroupedPTQ1Experts(up_sliced, dn_sliced, use_grouped_mm=use_grouped_mm)

    student = student.to(device)
    for buf in student.buffers():
        if buf.device != device:
            buf.data = buf.data.to(device)
    if hasattr(student.model, "rotary_emb"):
        student.model.rotary_emb = type(student.model.rotary_emb)(cfg).to(device)

    for n, p in student.named_parameters():
        if "e_score_correction_bias" in n or "embeddings.weight" in n:
            p.requires_grad_(False)
        else:
            p.requires_grad_(True)

    # Refresh exact deployed STE caches
    dt_c = refresh_all_ste_caches(student)
    vram_gib = torch.cuda.memory_allocated() / (1024 ** 3) if device.type == "cuda" else 0.0
    print(f">>> Built {spec.name} (20L {PATTERN_M20}, K={spec.k_routed} M={spec.m_routed} k={spec.top_k}) | STE cache {dt_c:.2f}s | VRAM={vram_gib:.2f} GiB", flush=True)
    return student, cfg


# ===========================================================================
# 4. Pack Deployed Binary + Manifest (100% Compatible with assemble_step6_mobile_gguf.py)
# ===========================================================================

def pack_deployed(student: nn.Module, spec: YureMobileSpec, out_dir: Path, device: torch.device) -> dict[str, Any]:
    from step4_quant_ops import pack_ptq1_0, pack_q2_0, unpack_ptq1_0, unpack_q2_0

    bin_path = out_dir / f"edama_yure_{spec.name}_deployed.bin"
    manifest_tensors = []
    offset = 0

    def _pack(gguf_name: str, t: torch.Tensor, quant_mode: str, fb, target_buf: torch.Tensor | None = None):
        nonlocal offset
        arr = t.detach().float().cpu().numpy()
        if quant_mode == "q4_0":
            raw = pack_q4_0_np(arr)
            ttype = 2
            unpacked = dequantize_q4_0_np(raw).reshape(arr.shape)
        elif quant_mode == "q2_0":
            raw = pack_q2_0(arr)
            ttype = 42
            unpacked = unpack_q2_0(raw).reshape(arr.shape)
        elif quant_mode == "ptq1_0":
            raw = pack_ptq1_0(arr)
            ttype = 143
            unpacked = unpack_ptq1_0(raw).reshape(arr.shape)
        elif quant_mode == "f32":
            raw = np.ascontiguousarray(arr, dtype=np.float32).tobytes()
            ttype = 0
            unpacked = arr
        else:
            raise ValueError(quant_mode)

        if target_buf is not None:
            with torch.no_grad():
                target_buf.copy_(torch.from_numpy(unpacked.copy()).to(device, dtype=target_buf.dtype))

        fb.write(raw)
        manifest_tensors.append({
            "name": gguf_name,
            "dims": list(reversed(arr.shape)),
            "ttype": ttype,
            "offset": offset,
            "nbytes": len(raw),
        })
        offset += len(raw)

    with bin_path.open("wb") as fb:
        _pack("token_embd.weight", student.model.embeddings.weight, spec.emb_quant, fb, student.model.embeddings.weight.data)
        _pack("output_norm.weight", student.model.norm_f.weight, "f32", fb)
        _pack("output.weight", student.lm_head.weight, spec.out_quant, fb, student.lm_head._wq)
        for new_l, ltype in enumerate(PATTERN_M20):
            layer = student.model.layers[new_l]
            _pack(f"blk.{new_l}.attn_norm.weight", layer.norm.weight, "f32", fb)
            if ltype == "M":
                m = layer.mixer
                _pack(f"blk.{new_l}.ssm_in.weight", m.in_proj.weight, m.in_proj.quant_mode, fb, m.in_proj._wq)
                _pack(f"blk.{new_l}.ssm_out.weight", m.out_proj.weight, m.out_proj.quant_mode, fb, m.out_proj._wq)
                _pack(f"blk.{new_l}.ssm_conv1d.weight", m.conv1d.weight.squeeze(1), "f32", fb)
                _pack(f"blk.{new_l}.ssm_conv1d.bias", m.conv1d.bias, "f32", fb)
                _pack(f"blk.{new_l}.ssm_a", -torch.exp(m.A_log.float()), "f32", fb)
                _pack(f"blk.{new_l}.ssm_d", m.D.float(), "f32", fb)
                _pack(f"blk.{new_l}.ssm_dt.bias", m.dt_bias.float(), "f32", fb)
                _pack(f"blk.{new_l}.ssm_norm.weight", m.norm.weight.float(), "f32", fb)
            elif ltype == "*":
                a = layer.mixer
                _pack(f"blk.{new_l}.attn_q.weight", a.q_proj.weight, a.q_proj.quant_mode, fb, a.q_proj._wq)
                _pack(f"blk.{new_l}.attn_k.weight", a.k_proj.weight, a.k_proj.quant_mode, fb, a.k_proj._wq)
                _pack(f"blk.{new_l}.attn_v.weight", a.v_proj.weight, a.v_proj.quant_mode, fb, a.v_proj._wq)
                _pack(f"blk.{new_l}.attn_output.weight", a.o_proj.weight, a.o_proj.quant_mode, fb, a.o_proj._wq)
            elif ltype == "E":
                e = layer.mixer
                _pack(f"blk.{new_l}.ffn_up_shexp.weight", e.shared_experts.up_proj.weight, e.shared_experts.up_proj.quant_mode, fb, e.shared_experts.up_proj._wq)
                _pack(f"blk.{new_l}.ffn_down_shexp.weight", e.shared_experts.down_proj.weight, e.shared_experts.down_proj.quant_mode, fb, e.shared_experts.down_proj._wq)
                _pack(f"blk.{new_l}.ffn_gate_inp.weight", e.gate.weight.float(), "f32", fb)
                _pack(f"blk.{new_l}.exp_probs_b.bias", e.gate.e_score_correction_bias.float(), "f32", fb)
                _pack(f"blk.{new_l}.ffn_up_exps.weight", e.experts.up_proj, "ptq1_0", fb, e.experts._up_q)
                _pack(f"blk.{new_l}.ffn_down_exps.weight", e.experts.down_proj, "ptq1_0", fb, e.experts._dn_q)

    manifest = {
        "spec": spec.__dict__,
        "keep_layers": KEEP_LAYERS_M20_52L,
        "pattern": PATTERN_M20,
        "n_tensors": len(manifest_tensors),
        "total_bin_bytes": offset,
        "tensors": manifest_tensors,
    }
    json_path = out_dir / f"edama_yure_{spec.name}_deployed.json"
    json_path.write_text(json.dumps(manifest, indent=2, ensure_ascii=False), encoding="utf-8")
    return {
        "deployed_bin": str(bin_path),
        "deployed_json": str(json_path),
        "deployed_bin_mib": round(offset / (1024 ** 2), 2),
    }


# ===========================================================================
# 5. KahanBF16AdamW & Data Tokenization (Exact P0 BPE </think> Boundary)
# ===========================================================================

class KahanBF16AdamW(torch.optim.Optimizer):
    def __init__(self, params, lr: float = 1.5e-4, betas=(0.9, 0.95), eps: float = 1e-8, weight_decay: float = 0.01):
        super().__init__(params, dict(lr=lr, betas=betas, eps=eps, weight_decay=weight_decay))

    @torch.no_grad()
    def step(self, closure=None):
        loss = closure() if closure is not None else None
        for group in self.param_groups:
            lr, (b1, b2), eps, wd = group["lr"], group["betas"], group["eps"], group["weight_decay"]
            for p in group["params"]:
                if p.grad is None:
                    continue
                g = p.grad.detach().float()
                st = self.state[p]
                if not st:
                    st["step"] = 0
                    st["m"] = torch.zeros_like(p, dtype=p.dtype)
                    st["v"] = torch.zeros_like(p, dtype=torch.float32)
                    st["err"] = torch.zeros_like(p, dtype=p.dtype) if p.dtype == torch.bfloat16 else None
                st["step"] += 1
                t = st["step"]
                m = st["m"].float().mul_(b1).add_(g, alpha=1.0 - b1)
                v = st["v"].mul_(b2).addcmul_(g, g, value=1.0 - b2)
                upd = (m / (1.0 - b1 ** t)) / ((v / (1.0 - b2 ** t)).sqrt().add_(eps))
                if p.dtype == torch.bfloat16:
                    wf = p.data.float() + st["err"].float()
                    if wd != 0.0:
                        wf.mul_(1.0 - lr * wd)
                    wf.add_(upd, alpha=-lr)
                    nb = wf.to(torch.bfloat16)
                    st["err"].copy_((wf - nb.float()).to(torch.bfloat16))
                    p.data.copy_(nb)
                else:
                    if wd != 0.0:
                        p.data.mul_(1.0 - lr * wd)
                    p.data.add_(upd.to(p.dtype), alpha=-lr)
                st["m"].copy_(m.to(p.dtype))
        return loss


def nfc(s: str) -> str:
    return unicodedata.normalize("NFC", s)


def load_tokenized_jsonl(path: Path, tokenizer, max_seq_len: int) -> list[tuple[list[int], list[int], str]]:
    items = []
    with path.open("r", encoding="utf-8") as f:
        for line in f:
            line = line.strip()
            if not line:
                continue
            rec = json.loads(line)
            msgs = rec["messages"]
            parts = []
            for m in msgs[:-1]:
                role, content = m["role"], nfc(m["content"])
                if role == "assistant":
                    parts.append(f"<|im_start|>assistant\n<think>\n\n</think>\n\n{content}<|im_end|>\n")
                else:
                    parts.append(f"<|im_start|>{role}\n{content}<|im_end|>\n")
            parts.append("<|im_start|>assistant\n<think>\n\n</think>")
            prompt = "".join(parts)
            answer = nfc(msgs[-1]["content"])

            p_ids = list(tokenizer.encode(prompt, add_special_tokens=False))
            j_ids = list(tokenizer.encode(f"</think>\n\n{answer}", add_special_tokens=False))
            if j_ids and j_ids[0] == THINK_CLOSE_ID:
                b_ids = j_ids[1:] + [EOS_ID]
            else:
                b_ids = list(tokenizer.encode(f"\n\n{answer}", add_special_tokens=False)) + [EOS_ID]

            ids = p_ids + b_ids
            lbls = [-100] * len(p_ids) + b_ids
            if len(ids) > max_seq_len:
                ids = ids[:max_seq_len]
                lbls = lbls[:max_seq_len]
            if any(x != -100 for x in lbls):
                items.append((ids, lbls, rec.get("task", "")))
    return items


@torch.no_grad()
def eval_nll(model: nn.Module, items: list[tuple[list[int], list[int], str]], device: torch.device) -> tuple[float, dict[str, float]]:
    model.eval()
    tot_nll = 0.0
    tot_tok = 0
    by_task: dict[str, list[float]] = {}
    for ids, lbls, task in items:
        inp = torch.tensor([ids], dtype=torch.long, device=device)
        tgt = torch.tensor([lbls], dtype=torch.long, device=device)
        with torch.amp.autocast("cuda", dtype=torch.bfloat16, enabled=device.type == "cuda"):
            out = model(input_ids=inp, labels=tgt, use_cache=False)
        n_sup = sum(1 for x in lbls[1:] if x != -100)
        nll = float(out.loss.item()) * n_sup
        tot_nll += nll
        tot_tok += n_sup
        by_task.setdefault(task, [0.0, 0.0])
        by_task[task][0] += nll
        by_task[task][1] += n_sup
    model.train()
    task_losses = {k: round(v[0] / max(1.0, v[1]), 4) for k, v in sorted(by_task.items())}
    return tot_nll / max(1, tot_tok), task_losses


@torch.no_grad()
def smoke_generate(model: nn.Module, tokenizer, device: torch.device, eval_jsonl: Path) -> list[dict[str, str]]:
    model.eval()
    picks: dict[str, dict[str, Any]] = {}
    with eval_jsonl.open("r", encoding="utf-8") as f:
        for line in f:
            r = json.loads(line)
            if r["task"] not in picks:
                picks[r["task"]] = r
            if len(picks) == 4:
                break
    out_rows = []
    for task, rec in sorted(picks.items()):
        msgs = rec["messages"]
        prompt = "".join(f"<|im_start|>{m['role']}\n{nfc(m['content'])}<|im_end|>\n" for m in msgs[:-1])
        prompt += "<|im_start|>assistant\n<think>\n\n</think>"
        ids = list(tokenizer.encode(prompt, add_special_tokens=False))
        gen = list(ids)
        for _ in range(140):
            inp = torch.tensor([gen], dtype=torch.long, device=device)
            with torch.amp.autocast("cuda", dtype=torch.bfloat16, enabled=device.type == "cuda"):
                logits = model(input_ids=inp, use_cache=False).logits[0, -1]
            nxt = int(torch.argmax(logits).item())
            if nxt == EOS_ID:
                break
            gen.append(nxt)
        reply = tokenizer.decode(gen[len(ids):], skip_special_tokens=False).strip()
        out_rows.append({"task": task, "expected": msgs[-1]["content"][:140], "got": reply[:220]})
    model.train()
    return out_rows


def run_mini_test(m29_json: Path, m29_bin: Path) -> None:
    """Fast local CPU parity test: Q4_0 round-trip + real M29 binary read & M20 slice shapes."""
    rng = np.random.default_rng(42)
    x = (rng.standard_normal((16, 128)).astype(np.float32) * 0.25)
    raw = pack_q4_0_np(x)
    x_dec = dequantize_q4_0_np(raw).reshape(x.shape)
    raw2 = pack_q4_0_np(x_dec)
    assert raw == raw2, "Q4_0 pack->unpack->pack mismatch!"
    t_x = torch.from_numpy(x)
    t_q = fake_quant_q4_0_exact(t_x).numpy()
    assert np.max(np.abs(t_q - x_dec)) < 1e-6, "fake_quant_q4_0_exact != dequantize_q4_0_np!"

    reader = DeployedReader(m29_json, m29_bin)
    assert reader.manifest["pattern"] == "MEMEM*EMEME*EM*E*EME*EMEEMEME"
    for new_l, src_l in enumerate(M29_SUBSET_IDX_20L):
        assert reader.manifest["pattern"][src_l] == PATTERN_M20[new_l]
    # Read 1 Mamba, 1 MoE, 1 Attn layer to verify bit-exact unpack
    ssm_a = reader.read_tensor("blk.0.ssm_a")
    assert np.all(ssm_a < 0.0), "ssm_a should be strictly negative"
    up_e = reader.read_tensor("blk.1.ffn_up_exps.weight")
    assert up_e.shape == (24, 768, HIDDEN_DIM), f"Unexpected up_e shape: {up_e.shape}"
    q_w = reader.read_tensor("blk.5.attn_q.weight")
    assert q_w.shape[1] == HIDDEN_DIM
    print(f"MINI-TEST PASS: Q4_0 parity exact, M29->M20 20L pattern={PATTERN_M20}, up_e={up_e.shape}, q_w={q_w.shape}")


def main() -> None:
    p = argparse.ArgumentParser()
    p.add_argument("--m29-json", type=Path, required=True)
    p.add_argument("--m29-bin", type=Path, required=True)
    p.add_argument("--data-dir", type=Path, default=Path("train/data"))
    p.add_argument("--out-dir", type=Path, default=Path("train/outputs/m20_yure"))
    p.add_argument("--hf-repo", type=str, default="third-intelligence/edama-petit-0.1-31b-a3b")
    p.add_argument("--epochs", type=int, default=5)
    p.add_argument("--grad-accum", type=int, default=16)
    p.add_argument("--lr", type=float, default=1.5e-4)
    p.add_argument("--max-seq-len", type=int, default=1024)
    p.add_argument("--eval-every", type=int, default=120)
    p.add_argument("--deadline-sec", type=int, default=1400)
    p.add_argument("--seed", type=int, default=42)
    p.add_argument("--mini-test", action="store_true")
    args = p.parse_args()

    if args.mini_test:
        run_mini_test(args.m29_json, args.m29_bin)
        return

    assert torch.cuda.is_available(), "CUDA GPU required"
    _ = torch.zeros(1, device="cuda:0")
    random.seed(args.seed)
    np.random.seed(args.seed)
    torch.manual_seed(args.seed)
    torch.cuda.manual_seed_all(args.seed)
    torch.backends.cuda.matmul.allow_tf32 = True

    device = torch.device("cuda:0")
    args.out_dir.mkdir(parents=True, exist_ok=True)
    tmp_out = Path("/tmp/yure_m20_out")
    tmp_out.mkdir(parents=True, exist_ok=True)
    spec = YureMobileSpec()

    # Stage M29 deployed bin from GCSFuse sequentially to /tmp, then delete immediately after load
    m29_bin_local = args.m29_bin
    staged_tmp_bin: Path | None = None
    if str(args.m29_bin).startswith("/mnt/gcs"):
        staged_tmp_bin = Path("/tmp/m29_deployed_stage.bin")
        t_cp = time.time()
        print(f">>> Staging {args.m29_bin} -> {staged_tmp_bin} (16 MiB sequential)...", flush=True)
        copy_buffered(args.m29_bin, staged_tmp_bin)
        print(f">>> Staged {staged_tmp_bin.stat().st_size / 1024**2:.1f} MiB in {time.time() - t_cp:.1f}s", flush=True)
        m29_bin_local = staged_tmp_bin

    from transformers import AutoTokenizer
    print(f">>> Loading tokenizer from {args.hf_repo}...", flush=True)
    tok_kwargs: dict[str, Any] = {"trust_remote_code": True}
    if Path(args.hf_repo).exists():
        tok_kwargs["local_files_only"] = True
    else:
        tok_kwargs["token"] = False
    tokenizer = AutoTokenizer.from_pretrained(args.hf_repo, **tok_kwargs)
    train_items = load_tokenized_jsonl(args.data_dir / "train.jsonl", tokenizer, args.max_seq_len)
    eval_items = load_tokenized_jsonl(args.data_dir / "eval.jsonl", tokenizer, args.max_seq_len)
    print(f">>> Loaded tokenized data: train={len(train_items)}, eval={len(eval_items)}", flush=True)

    use_gmm = probe_grouped_mm_cuda()
    student, _ = build_m20_from_m29(args.m29_json, m29_bin_local, args.hf_repo, spec, device, use_gmm)
    if staged_tmp_bin is not None and staged_tmp_bin.exists():
        staged_tmp_bin.unlink()
        print(">>> Deleted /tmp staged M29 bin immediately after GPU load.", flush=True)
    student.gradient_checkpointing_enable(gradient_checkpointing_kwargs={"use_reentrant": False})

    decay_p, nodecay_p = [], []
    for n, param in student.named_parameters():
        if not param.requires_grad:
            continue
        if param.ndim < 2 or "norm" in n or "bias" in n or "A_log" in n or n.endswith(".D"):
            nodecay_p.append(param)
        else:
            decay_p.append(param)

    opt = KahanBF16AdamW(
        [{"params": decay_p, "lr": args.lr, "weight_decay": 0.01},
         {"params": nodecay_p, "lr": args.lr, "weight_decay": 0.0}],
        lr=args.lr,
    )

    total_opt_steps = math.ceil((len(train_items) * args.epochs) / args.grad_accum)
    warmup_steps = min(40, max(10, total_opt_steps // 12))

    def get_lr(step: int) -> float:
        if step < warmup_steps:
            return args.lr * (step + 1) / warmup_steps
        prog = min(1.0, (step - warmup_steps) / max(1, total_opt_steps - warmup_steps))
        return args.lr * (0.1 + 0.9 * 0.5 * (1.0 + math.cos(math.pi * prog)))

    t_start = time.time()
    step0_eval, step0_tasks = eval_nll(student, eval_items, device)
    print(f">>> Step 0 STE Eval NLL = {step0_eval:.4f} | {step0_tasks}", flush=True)

    best_eval = step0_eval
    best_step = 0
    best_state = {k: v.detach().cpu().clone() for k, v in student.state_dict().items()}
    history = [{"step": 0, "eval_nll": round(step0_eval, 5), "tasks": step0_tasks}]

    opt_step = 0
    micro_step = 0
    running_loss = 0.0
    running_cnt = 0
    opt.zero_grad(set_to_none=True)
    student.train()
    rng = random.Random(args.seed)

    deadline_hit = False
    for epoch in range(1, args.epochs + 1):
        if deadline_hit:
            break
        order = list(range(len(train_items)))
        rng.shuffle(order)
        for idx in order:
            if time.time() - t_start >= args.deadline_sec:
                print(f">>> Internal deadline {args.deadline_sec}s reached at step={opt_step}; stopping cleanly to pack.", flush=True)
                deadline_hit = True
                break
            ids, lbls, _ = train_items[idx]
            inp = torch.tensor([ids], dtype=torch.long, device=device)
            tgt = torch.tensor([lbls], dtype=torch.long, device=device)
            with torch.amp.autocast("cuda", dtype=torch.bfloat16):
                out = student(input_ids=inp, labels=tgt, use_cache=False)
                loss = out.loss / args.grad_accum
            loss.backward()
            running_loss += float(out.loss.item())
            running_cnt += 1
            micro_step += 1

            if micro_step % args.grad_accum == 0:
                torch.nn.utils.clip_grad_norm_(student.parameters(), 1.0)
                cur_lr = get_lr(opt_step)
                for pg in opt.param_groups:
                    pg["lr"] = cur_lr
                opt.step()
                opt.zero_grad(set_to_none=True)
                refresh_all_ste_caches(student)
                opt_step += 1

                if opt_step % 10 == 0 or opt_step == 1:
                    avg_l = running_loss / max(1, running_cnt)
                    elap = time.time() - t_start
                    vram = torch.cuda.max_memory_allocated() / (1024 ** 3)
                    print(
                        f"ep {epoch}/{args.epochs} | step {opt_step:4d}/{total_opt_steps} | "
                        f"train_nll={avg_l:.4f} | lr={cur_lr:.2e} | vram={vram:.2f}GiB | t={elap:.0f}s",
                        flush=True,
                    )
                    running_loss = 0.0
                    running_cnt = 0

                if opt_step % args.eval_every == 0:
                    ev_nll, ev_tasks = eval_nll(student, eval_items, device)
                    print(f">>> [EVAL step={opt_step}] eval_nll={ev_nll:.4f} (best={best_eval:.4f}) | {ev_tasks}", flush=True)
                    history.append({"step": opt_step, "eval_nll": round(ev_nll, 5), "tasks": ev_tasks})
                    if ev_nll < best_eval:
                        best_eval = ev_nll
                        best_step = opt_step
                        best_state = {k: v.detach().cpu().clone() for k, v in student.state_dict().items()}

    # Final eval
    final_ev, final_tasks = eval_nll(student, eval_items, device)
    print(f">>> [FINAL step={opt_step}] eval_nll={final_ev:.4f} | {final_tasks}", flush=True)
    history.append({"step": opt_step, "eval_nll": round(final_ev, 5), "tasks": final_tasks})
    if final_ev < best_eval:
        best_eval = final_ev
        best_step = opt_step
        best_state = {k: v.detach().cpu().clone() for k, v in student.state_dict().items()}

    print(f">>> Restoring best checkpoint (step={best_step}, ste_eval_nll={best_eval:.4f}) and packing exact GGUF bin...", flush=True)
    student.load_state_dict(best_state, strict=True)
    del best_state
    gc.collect()

    pack_info = pack_deployed(student, spec, tmp_out, device)
    dep_eval, dep_tasks = eval_nll(student, eval_items, device)
    print(f">>> DEPLOYED UNPACKED EVAL NLL = {dep_eval:.4f} (delta={dep_eval - best_eval:+.5f}) | {dep_tasks}", flush=True)

    smokes = smoke_generate(student, tokenizer, device, args.data_dir / "eval.jsonl")

    # Copy outputs sequentially from /tmp to args.out_dir (safe for GCSFuse)
    dst_bin = args.out_dir / Path(pack_info["deployed_bin"]).name
    dst_json = args.out_dir / Path(pack_info["deployed_json"]).name
    if Path(pack_info["deployed_bin"]).resolve() != dst_bin.resolve():
        copy_buffered(Path(pack_info["deployed_bin"]), dst_bin)
        copy_buffered(Path(pack_info["deployed_json"]), dst_json)
        Path(pack_info["deployed_bin"]).unlink(missing_ok=True)
    pack_info["deployed_bin"] = str(dst_bin)
    pack_info["deployed_json"] = str(dst_json)

    summary = {
        "spec": spec.__dict__,
        "pattern": PATTERN_M20,
        "keep_layers_52l": KEEP_LAYERS_M20_52L,
        "epochs": args.epochs,
        "total_opt_steps": opt_step,
        "best_step": best_step,
        "step0_eval_nll": round(step0_eval, 5),
        "best_ste_eval_nll": round(best_eval, 5),
        "deployed_eval_nll": round(dep_eval, 5),
        "deployed_parity_delta": round(dep_eval - best_eval, 6),
        "deployed_tasks": dep_tasks,
        "elapsed_sec": round(time.time() - t_start, 1),
        "pack": pack_info,
        "history": history,
        "smoke_generations": smokes,
    }
    tmp_summary = tmp_out / f"edama_yure_{spec.name}_summary.json"
    tmp_summary.write_text(json.dumps(summary, indent=2, ensure_ascii=False), encoding="utf-8")
    summary_path = args.out_dir / tmp_summary.name
    copy_buffered(tmp_summary, summary_path)
    print(f">>> DONE! Saved {pack_info['deployed_bin']} ({pack_info['deployed_bin_mib']} MiB) & {summary_path}", flush=True)


if __name__ == "__main__":
    main()
