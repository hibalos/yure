#!/usr/bin/env python3
"""Architecture presets and GGUF / Colab L4 VRAM estimators for edama-yure."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Dict, Tuple

PATTERN_52 = "MEMEM*EMEMEM*EMEMEM*EMEMEM*EMEMEM*EMEMEMEM*EMEMEMEME"
MAMBA_LAYERS_52 = tuple(i for i, c in enumerate(PATTERN_52) if c == "M")
MOE_LAYERS_52 = tuple(i for i, c in enumerate(PATTERN_52) if c == "E")
ATTN_LAYERS_52 = tuple(i for i, c in enumerate(PATTERN_52) if c == "*")

HIDDEN_DIM = 2688
SHARED_INTER = 3712
VOCAB_SIZE = 65280
EOS_ID = 65001
THINK_CLOSE_ID = 65025

# Exact 29L rhythm-constrained selection from step6b_mobile_m29_phase3.py.
KEEP_LAYERS_M29_V2: Tuple[int, ...] = (
    0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 12, 13, 18, 19, 24, 26,
    29, 30, 31, 33, 40, 41, 45, 47, 48, 49, 50, 51,
)

# Exact GGML bytes-per-weight matching assemble_step6_mobile_gguf.py / step6b.
BYTES_PER_WEIGHT: Dict[str, float] = {
    "q4_0": 18.0 / 32.0,      # 0.5625 B/w
    "q2_0": 18.0 / 64.0,      # 0.28125 B/w
    "ptq1_0": 28.0 / 128.0,   # 0.21875 B/w
    "bf16": 2.0,
}

# Per-layer weight counts (from Nemotron-H MoE 52L reference accounting).
MAMBA_WEIGHTS_PER_LAYER = 10304 * HIDDEN_DIM + HIDDEN_DIM * 4096
ATTN_WEIGHTS_PER_LAYER = (4096 + 256 + 256 + 4096) * HIDDEN_DIM
SHARED_WEIGHTS_PER_LAYER = 2 * SHARED_INTER * HIDDEN_DIM


@dataclass(frozen=True)
class ModelPreset:
    name: str
    description: str
    keep_layers: Tuple[int, ...]
    n_mamba: int
    n_moe: int
    n_attn: int
    k_routed: int
    m_routed: int
    top_k: int
    emb_quant: str = "q4_0"
    out_quant: str = "q4_0"
    mamba_quant: str = "q4_0"
    attn_quant: str = "q4_0"
    shared_quant: str = "q2_0"
    routed_quant: str = "ptq1_0"
    gguf_target_mb: Tuple[int, int] = (0, 0)


PRESETS: Dict[str, ModelPreset] = {
    "m29_bal_v2": ModelPreset(
        name="m29_bal_v2",
        description="Existing 29L balanced mobile model (10M/14E/5*, K24xM768 k=6)",
        keep_layers=KEEP_LAYERS_M29_V2,
        n_mamba=10,
        n_moe=14,
        n_attn=5,
        k_routed=24,
        m_routed=768,
        top_k=6,
        emb_quant="q4_0",
        out_quant="q4_0",
        mamba_quant="q4_0",
        attn_quant="q4_0",
        shared_quant="q2_0",
        routed_quant="ptq1_0",
        gguf_target_mb=(820, 880),
    ),
    "m20_yure_micro": ModelPreset(
        name="m20_yure_micro",
        description="Micro 20L domain model (7M/9E/4*, K12xM512 k=4, L0/L2 Mamba Q4_0)",
        keep_layers=(
            0, 1, 2, 3, 5, 6, 9, 10, 18, 19,
            20, 28, 29, 33, 34, 41, 42, 43, 50, 51,
        ),
        n_mamba=7,
        n_moe=9,
        n_attn=4,
        k_routed=12,
        m_routed=512,
        top_k=4,
        emb_quant="q4_0",
        out_quant="q4_0",
        mamba_quant="hybrid_2q4",
        attn_quant="q4_0",
        shared_quant="q2_0",
        routed_quant="ptq1_0",
        gguf_target_mb=(430, 480),
    ),
    "m16_yure_nano": ModelPreset(
        name="m16_yure_nano",
        description="Nano 16L domain model (5M/8E/3*, K8xM512 k=4, Q4_0 emb/out/attn)",
        keep_layers=(
            0, 1, 2, 3, 5, 6, 16, 17, 26, 27, 35, 36, 42, 43, 50, 51,
        ),
        n_mamba=5,
        n_moe=8,
        n_attn=3,
        k_routed=8,
        m_routed=512,
        top_k=4,
        emb_quant="q4_0",
        out_quant="q4_0",
        mamba_quant="q2_0",
        attn_quant="q4_0",
        shared_quant="q2_0",
        routed_quant="ptq1_0",
        gguf_target_mb=(330, 380),
    ),
}


def preset_pattern(preset: ModelPreset) -> str:
    return "".join(PATTERN_52[idx] for idx in preset.keep_layers)


def validate_preset(preset: ModelPreset) -> str:
    """Validate structural invariants and zero-collision rhythm rules."""
    layers = preset.keep_layers
    assert len(layers) == len(set(layers)), f"{preset.name}: duplicate layer indices"
    assert list(layers) == sorted(layers), f"{preset.name}: keep_layers must be sorted"
    assert all(0 <= idx < len(PATTERN_52) for idx in layers), f"{preset.name}: index out of range"
    for protected in (0, 1, 2, 3):
        assert protected in layers, f"{preset.name}: protected stem layer L{protected} missing"

    pat = preset_pattern(preset)
    assert pat.count("M") == preset.n_mamba, f"{preset.name}: n_mamba mismatch"
    assert pat.count("E") == preset.n_moe, f"{preset.name}: n_moe mismatch"
    assert pat.count("*") == preset.n_attn, f"{preset.name}: n_attn mismatch"
    assert len(pat) == preset.n_mamba + preset.n_moe + preset.n_attn

    assert "MM" not in pat, f"{preset.name}: forbidden 'MM' in {pat}"
    assert "**" not in pat, f"{preset.name}: forbidden '**' in {pat}"
    assert "EEE" not in pat, f"{preset.name}: forbidden 'EEE' in {pat}"
    for i, ch in enumerate(pat):
        if ch == "*":
            assert i + 1 < len(pat) and pat[i + 1] == "E", (
                f"{preset.name}: attention '*' at position {i} not followed by 'E' in {pat}"
            )

    assert 1 <= preset.top_k <= preset.k_routed, f"{preset.name}: invalid top_k/k_routed"
    assert preset.m_routed % 128 == 0, f"{preset.name}: m_routed must be multiple of 128"
    return pat


def count_params(preset: ModelPreset) -> Dict[str, int]:
    """Return total, active-per-token, and trainable non-embedding parameter counts."""
    emb = VOCAB_SIZE * HIDDEN_DIM
    out = VOCAB_SIZE * HIDDEN_DIM
    mamba = preset.n_mamba * (MAMBA_WEIGHTS_PER_LAYER + 32_000)
    attn = preset.n_attn * (ATTN_WEIGHTS_PER_LAYER + 5_000)
    shared = preset.n_moe * (SHARED_WEIGHTS_PER_LAYER + 2_500)
    routed_total = preset.n_moe * (2 * preset.k_routed * preset.m_routed * HIDDEN_DIM + preset.k_routed * HIDDEN_DIM)
    routed_active = preset.n_moe * (2 * preset.top_k * preset.m_routed * HIDDEN_DIM + preset.k_routed * HIDDEN_DIM)
    total = emb + out + mamba + attn + shared + routed_total
    active = emb + out + mamba + attn + shared + routed_active
    return {
        "total_params": total,
        "active_params": active,
        "trainable_non_emb_params": total - emb,
    }


def _mamba_bytes(preset: ModelPreset) -> float:
    if preset.mamba_quant == "hybrid_2q4":
        n_q4 = min(2, preset.n_mamba)
        n_q2 = preset.n_mamba - n_q4
        return (
            n_q4 * (MAMBA_WEIGHTS_PER_LAYER * BYTES_PER_WEIGHT["q4_0"] + 130_000)
            + n_q2 * (MAMBA_WEIGHTS_PER_LAYER * BYTES_PER_WEIGHT["q2_0"] + 130_000)
        )
    bpw = BYTES_PER_WEIGHT[preset.mamba_quant]
    return preset.n_mamba * (MAMBA_WEIGHTS_PER_LAYER * bpw + 130_000)


def estimate_gguf_size(preset: ModelPreset) -> Dict[str, float]:
    """Estimate quantized GGUF weight and file size (MiB and decimal MB)."""
    emb_b = VOCAB_SIZE * HIDDEN_DIM * BYTES_PER_WEIGHT[preset.emb_quant]
    out_b = VOCAB_SIZE * HIDDEN_DIM * BYTES_PER_WEIGHT[preset.out_quant]
    mamba_b = _mamba_bytes(preset)
    attn_b = preset.n_attn * (ATTN_WEIGHTS_PER_LAYER * BYTES_PER_WEIGHT[preset.attn_quant] + 20_000)
    shared_b = preset.n_moe * (SHARED_WEIGHTS_PER_LAYER * BYTES_PER_WEIGHT[preset.shared_quant] + 10_000)
    routed_b = preset.n_moe * (
        2 * preset.k_routed * preset.m_routed * HIDDEN_DIM * BYTES_PER_WEIGHT[preset.routed_quant]
        + preset.k_routed * HIDDEN_DIM * 4
        + preset.k_routed * 4
    )
    model_bytes = emb_b + out_b + mamba_b + attn_b + shared_b + routed_b
    header_bytes = 3.0 * (1024 ** 2)  # tokenizer + GGUF KV metadata
    gguf_bytes = model_bytes + header_bytes
    return {
        "model_mib": round(model_bytes / (1024 ** 2), 2),
        "gguf_mib": round(gguf_bytes / (1024 ** 2), 2),
        "gguf_mb": round(gguf_bytes / 1e6, 2),
    }


def estimate_colab_l4_vram_gib(
    preset: ModelPreset,
    mode: str = "prune-sft",
    optimizer: str = "adamw8bit",
    batch_size: int = 2,
    seq_len: int = 768,
    lora_r: int = 16,
) -> Dict[str, object]:
    """Estimate peak CUDA VRAM on Colab L4 (24 GiB) with BF16 + gradient checkpointing."""
    params = count_params(preset)
    total_p = params["total_params"]
    trainable_p = params["trainable_non_emb_params"]

    weights_gib = (total_p * 2.0) / (1024 ** 3)  # BF16 weights
    if mode == "lora":
        # Approximate LoRA params across attn/mamba/shared projections.
        lora_p = (preset.n_attn * 4 + preset.n_mamba * 2 + preset.n_moe * 2) * (2 * HIDDEN_DIM * lora_r)
        grads_gib = (lora_p * 2.0) / (1024 ** 3)
        opt_gib = (lora_p * 8.0) / (1024 ** 3)  # FP32 AdamW for tiny adapter
    else:
        grads_gib = (trainable_p * 2.0) / (1024 ** 3)
        if optimizer == "adamw8bit":
            opt_gib = (trainable_p * 2.0) / (1024 ** 3)  # 8-bit m/v states (~2 B/param)
        elif optimizer == "kahan_bf16":
            # BF16 m + BF16 v + BF16 Kahan residual buffer = 6 B/param.
            opt_gib = (trainable_p * 6.0) / (1024 ** 3)
        else:
            opt_gib = (trainable_p * 8.0) / (1024 ** 3)

    # With gradient checkpointing, activations are dominated by lm_head logits + 1 block.
    logits_gib = (batch_size * seq_len * VOCAB_SIZE * 4.0) / (1024 ** 3)
    block_act_gib = (batch_size * seq_len * HIDDEN_DIM * 24.0 * 2.0) / (1024 ** 3)
    activations_gib = logits_gib + block_act_gib
    overhead_gib = 1.6  # CUDA context + allocator fragmentation
    total_gib = weights_gib + grads_gib + opt_gib + activations_gib + overhead_gib
    margin_gib = 24.0 - total_gib

    return {
        "weights_gib": round(weights_gib, 2),
        "grads_gib": round(grads_gib, 2),
        "optimizer_gib": round(opt_gib, 2),
        "activations_gib": round(activations_gib, 2),
        "overhead_gib": round(overhead_gib, 2),
        "total_gib": round(total_gib, 2),
        "margin_24gb_gib": round(margin_gib, 2),
        "fits_l4_24gb": total_gib < 23.0,
    }


def main() -> None:
    print("edama-yure preset verification (Colab L4 24 GB target)")
    print("-" * 108)
    header = (
        f"{'preset':<16} {'L':>2} {'pattern':<30} {'K/M/k':<11} "
        f"{'params':>8} {'GGUF MB':>8} {'L4 LoRA':>8} {'L4 8bSFT':>9} {'L4 Kahan':>9}"
    )
    print(header)
    print("-" * 108)
    for name, preset in PRESETS.items():
        pat = validate_preset(preset)
        params = count_params(preset)
        gguf = estimate_gguf_size(preset)
        v_lora = estimate_colab_l4_vram_gib(preset, mode="lora", optimizer="adamw8bit")
        v_8b = estimate_colab_l4_vram_gib(preset, mode="prune-sft", optimizer="adamw8bit")
        v_kahan = estimate_colab_l4_vram_gib(preset, mode="prune-sft", optimizer="kahan_bf16")
        kmk = f"{preset.k_routed}/{preset.m_routed}/{preset.top_k}"
        print(
            f"{name:<16} {len(pat):>2} {pat:<30} {kmk:<11} "
            f"{params['total_params']/1e9:>7.2f}B {gguf['gguf_mb']:>7.1f}  "
            f"{v_lora['total_gib']:>6.2f}G  {v_8b['total_gib']:>7.2f}G  {v_kahan['total_gib']:>7.2f}G"
        )
    print("-" * 108)
    print("All presets passed structural invariants (L0..L3 kept, zero MM/** /EEE, every * followed by E).")


if __name__ == "__main__":
    main()
