#!/usr/bin/env python3
"""Colab L4 (24 GB, BF16) SFT and pruning+SFT trainer for edama-yure."""

from __future__ import annotations

import argparse
import gc
import json
import math
import random
import sys
import time
import unicodedata
from pathlib import Path
from typing import Any, Dict, List, Optional, Sequence, Tuple

SCRIPT_DIR = Path(__file__).resolve().parent
if str(SCRIPT_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPT_DIR))

from config_presets import (
    EOS_ID,
    HIDDEN_DIM,
    PATTERN_52,
    PRESETS,
    THINK_CLOSE_ID,
    ModelPreset,
    count_params,
    estimate_colab_l4_vram_gib,
    estimate_gguf_size,
    validate_preset,
)

ASSISTANT_PROMPT_TAIL = "<|im_start|>assistant\n<think>\n\n</think>"
ASSISTANT_TARGET_LEAD = "\n\n"
IM_END = "<|im_end|>"


def nfc(text: str) -> str:
    return unicodedata.normalize("NFC", text)


def format_edama_chat(messages: Sequence[Dict[str, str]]) -> Dict[str, Any]:
    """
    Format ChatML messages with edama's exact P0 BPE </think> boundary (token 65025).

    `prompt` ends verbatim with `<|im_start|>assistant\\n<think>\\n\\n</think>`.
    `target` starts with `\\n\\n` and ends with `<|im_end|>`, matching
    `enable_thinking: false` inference in llama-server.
    """
    assert len(messages) >= 2, "Expected at least user + assistant messages"
    assert messages[-1]["role"] == "assistant", "Last message must be assistant"

    prompt_parts: List[str] = []
    for msg in messages[:-1]:
        role = msg["role"]
        content = nfc(msg["content"])
        if role == "assistant":
            prompt_parts.append(
                f"<|im_start|>assistant\n<think>\n\n</think>\n\n{content}{IM_END}\n"
            )
        else:
            prompt_parts.append(f"<|im_start|>{role}\n{content}{IM_END}\n")

    prompt_parts.append(ASSISTANT_PROMPT_TAIL)
    answer = nfc(messages[-1]["content"])
    target = f"{ASSISTANT_TARGET_LEAD}{answer}{IM_END}"
    return {
        "prompt": "".join(prompt_parts),
        "answer": answer,
        "target": target,
        "full": "".join(prompt_parts) + target,
    }


def tokenize_edama_sample(
    messages: Sequence[Dict[str, str]],
    tokenizer: Any,
    max_seq_len: int,
) -> Tuple[List[int], List[int]]:
    """
    Tokenize one sample with exact BPE-safe </think> boundary and loss masking.

    Encodes `</think>\\n\\n{answer}` jointly and strips the leading token 65025
    so the post-</think> newline boundary matches inference bit-for-bit, then
    appends EOS_ID (65001). Labels are -100 on all prompt tokens.
    """
    formatted = format_edama_chat(messages)
    prompt_ids: List[int] = list(
        tokenizer.encode(formatted["prompt"], add_special_tokens=False)
    )
    joint_ids: List[int] = list(
        tokenizer.encode(f"</think>\n\n{formatted['answer']}", add_special_tokens=False)
    )
    if joint_ids and joint_ids[0] == THINK_CLOSE_ID:
        body_ids = joint_ids[1:] + [EOS_ID]
    else:
        body_ids = list(
            tokenizer.encode(f"\n\n{formatted['answer']}", add_special_tokens=False)
        ) + [EOS_ID]

    input_ids = prompt_ids + body_ids
    labels = [-100] * len(prompt_ids) + body_ids
    if len(input_ids) > max_seq_len:
        input_ids = input_ids[:max_seq_len]
        labels = labels[:max_seq_len]
    return input_ids, labels


def load_jsonl(path: Path) -> List[Dict[str, Any]]:
    records: List[Dict[str, Any]] = []
    with path.open("r", encoding="utf-8") as fin:
        for line_no, line in enumerate(fin, start=1):
            stripped = line.strip()
            if not stripped:
                continue
            try:
                records.append(json.loads(stripped))
            except json.JSONDecodeError as exc:
                raise ValueError(f"{path}:{line_no}: invalid JSON: {exc}") from exc
    return records


def percentile(values: Sequence[int], pct: float) -> int:
    if not values:
        return 0
    ordered = sorted(values)
    idx = min(len(ordered) - 1, max(0, int(round((pct / 100.0) * (len(ordered) - 1)))))
    return ordered[idx]


def estimate_tokens_ja_en(text: str) -> int:
    """Rough tokenizer-free token estimate for Japanese/JSON mixed text."""
    ascii_chars = sum(1 for ch in text if ord(ch) < 128)
    non_ascii_chars = len(text) - ascii_chars
    return max(1, int(round(ascii_chars / 3.4 + non_ascii_chars * 0.9)))


def run_dry_run(args: argparse.Namespace, preset: ModelPreset, pattern: str) -> None:
    data_dir = Path(args.data_dir)
    splits: Dict[str, List[Dict[str, Any]]] = {}
    for split_name in ("train", "eval", "blind_test"):
        split_path = data_dir / f"{split_name}.jsonl"
        assert split_path.exists(), f"Missing dataset split: {split_path}"
        splits[split_name] = load_jsonl(split_path)

    seen_keys: Dict[Tuple[str, str], str] = {}
    task_counts: Dict[str, Dict[str, int]] = {}
    char_lens: List[int] = []
    est_tok_lens: List[int] = []
    non_nfc = 0
    boundary_ok = 0
    sample_preview: Optional[Dict[str, Any]] = None

    for split_name, records in splits.items():
        task_counts[split_name] = {}
        for rec in records:
            task = str(rec.get("task", "unknown"))
            task_counts[split_name][task] = task_counts[split_name].get(task, 0) + 1
            msgs = rec["messages"]
            for m in msgs:
                if unicodedata.normalize("NFC", m["content"]) != m["content"]:
                    non_nfc += 1
            usr = nfc(msgs[1]["content"]) if len(msgs) > 1 else ""
            key = (task, usr)
            if key in seen_keys:
                raise AssertionError(
                    f"Duplicate (task, user) found across splits: {seen_keys[key]} vs {split_name}:{rec.get('id')}"
                )
            seen_keys[key] = f"{split_name}:{rec.get('id')}"

            formatted = format_edama_chat(msgs)
            assert formatted["prompt"].endswith(ASSISTANT_PROMPT_TAIL)
            assert formatted["target"].startswith(ASSISTANT_TARGET_LEAD)
            assert formatted["target"].endswith(IM_END)
            boundary_ok += 1

            if split_name == "train":
                char_lens.append(len(formatted["full"]))
                est_tok_lens.append(estimate_tokens_ja_en(formatted["full"]))
                if sample_preview is None and task == "lab_control":
                    sample_preview = {
                        "id": rec.get("id"),
                        "prompt_tail": formatted["prompt"][-64:],
                        "target": formatted["target"],
                    }

    trunc_count = sum(1 for tok in est_tok_lens if tok > args.max_seq_len)
    gguf = estimate_gguf_size(preset)
    params = count_params(preset)
    vram = estimate_colab_l4_vram_gib(
        preset,
        mode=args.mode,
        optimizer=args.optimizer,
        batch_size=args.batch_size,
        seq_len=min(args.max_seq_len, 768),
        lora_r=args.lora_r,
    )
    eff_bs = max(1, args.batch_size * args.grad_accum)
    steps_per_epoch = math.ceil(len(splits["train"]) / eff_bs)
    total_steps = steps_per_epoch * args.epochs

    print("=== edama-yure train_colab_l4.py --dry-run ===")
    print(f"Mode / Preset : {args.mode} / {preset.name} ({len(pattern)}L: {pattern})")
    print(f"MoE / Params  : K={preset.k_routed} M={preset.m_routed} k={preset.top_k} | total={params['total_params']/1e9:.2f}B active={params['active_params']/1e9:.2f}B")
    print(f"GGUF Est.     : {gguf['gguf_mib']:.1f} MiB ({gguf['gguf_mb']:.1f} MB) | target={preset.gguf_target_mb[0]}-{preset.gguf_target_mb[1]} MB")
    print(
        f"L4 VRAM Est.  : {vram['total_gib']:.2f} / 24.00 GiB (margin {vram['margin_24gb_gib']:+.2f} GiB, "
        f"fits={vram['fits_l4_24gb']}) [opt={args.optimizer}, bs={args.batch_size}, ga={args.grad_accum}]"
    )
    print(f"Dataset Dir   : {data_dir}")
    for split_name in ("train", "eval", "blind_test"):
        print(f"  {split_name:<10}: {len(splits[split_name]):>4} records | {task_counts[split_name]}")
    print(f"NFC / BPE ok  : non_nfc={non_nfc} | boundary_verified={boundary_ok} | cross_split_dups=0")
    print(
        f"Train Lengths : chars p50={percentile(char_lens, 50)} p95={percentile(char_lens, 95)} max={max(char_lens)} | "
        f"est_toks p50={percentile(est_tok_lens, 50)} p95={percentile(est_tok_lens, 95)} max={max(est_tok_lens)} | "
        f"trunc@{args.max_seq_len}={trunc_count}"
    )
    print(f"Schedule      : epochs={args.epochs} eff_bs={eff_bs} steps/ep={steps_per_epoch} total_steps={total_steps}")
    if sample_preview is not None:
        print(f"BPE Preview   : id={sample_preview['id']} prompt_tail={sample_preview['prompt_tail']!r} target={sample_preview['target']!r}")
    print("DRY-RUN PASS")


def _make_kahan_bf16_adamw(param_groups: List[Dict[str, Any]], betas: Tuple[float, float] = (0.9, 0.95), eps: float = 1e-8) -> Any:
    """Self-contained Kahan-compensated BF16 AdamW to prevent sub-ULP weight update stall."""
    import torch

    class KahanBF16AdamW(torch.optim.Optimizer):
        def __init__(self, groups: List[Dict[str, Any]]) -> None:
            defaults = {"lr": 5e-5, "betas": betas, "eps": eps, "weight_decay": 0.01}
            super().__init__(groups, defaults)

        @torch.no_grad()
        def step(self, closure: Any = None) -> Any:
            loss = closure() if closure is not None else None
            for group in self.param_groups:
                lr = group["lr"]
                b1, b2 = group["betas"]
                eps_g = group["eps"]
                wd = group["weight_decay"]
                for p in group["params"]:
                    if p.grad is None:
                        continue
                    g = p.grad.detach().float()
                    state = self.state[p]
                    if not state:
                        state["step"] = 0
                        state["exp_avg"] = torch.zeros_like(p, dtype=p.dtype)
                        state["exp_avg_sq"] = torch.zeros_like(p, dtype=p.dtype)
                        state["kahan_err"] = torch.zeros_like(p, dtype=p.dtype) if p.dtype == torch.bfloat16 else None
                    state["step"] += 1
                    t = state["step"]
                    m = state["exp_avg"].float()
                    v = state["exp_avg_sq"].float()
                    m.mul_(b1).add_(g, alpha=1.0 - b1)
                    v.mul_(b2).addcmul_(g, g, value=1.0 - b2)
                    bc1 = 1.0 - (b1 ** t)
                    bc2 = 1.0 - (b2 ** t)
                    denom = (v / bc2).sqrt().add_(eps_g)
                    upd = (m / bc1) / denom

                    if p.dtype == torch.bfloat16:
                        w_f = p.data.float() + state["kahan_err"].float()
                        if wd != 0.0:
                            w_f.mul_(1.0 - lr * wd)
                        w_f.add_(upd, alpha=-lr)
                        new_bf16 = w_f.to(torch.bfloat16)
                        state["kahan_err"].copy_((w_f - new_bf16.float()).to(torch.bfloat16))
                        p.data.copy_(new_bf16)
                    else:
                        if wd != 0.0:
                            p.data.mul_(1.0 - lr * wd)
                        p.data.add_(upd.to(p.dtype), alpha=-lr)
                    state["exp_avg"].copy_(m.to(p.dtype))
                    state["exp_avg_sq"].copy_(v.to(p.dtype))
            return loss

    return KahanBF16AdamW(param_groups)


def _build_optimizer(model: Any, args: argparse.Namespace) -> Any:
    import torch

    decay_params = []
    no_decay_params = []
    for name, p in model.named_parameters():
        if not p.requires_grad:
            continue
        if p.ndim < 2 or "norm" in name or "bias" in name:
            no_decay_params.append(p)
        else:
            decay_params.append(p)

    groups = [
        {"params": decay_params, "lr": args.lr, "weight_decay": 0.01},
        {"params": no_decay_params, "lr": args.lr, "weight_decay": 0.0},
    ]
    if args.optimizer == "kahan_bf16":
        print(">>> Using self-contained KahanBF16AdamW", flush=True)
        return _make_kahan_bf16_adamw(groups)

    try:
        import bitsandbytes as bnb
        print(">>> Using bitsandbytes AdamW8bit", flush=True)
        return bnb.optim.AdamW8bit(groups, lr=args.lr, betas=(0.9, 0.95))
    except ImportError:
        print(">>> bitsandbytes not found; falling back to torch.optim.AdamW", flush=True)
        return torch.optim.AdamW(groups, lr=args.lr, betas=(0.9, 0.95), fused=torch.cuda.is_available())


def _prune_52l_to_preset(base_model: Any, base_cfg: Any, preset: ModelPreset, device: Any) -> Tuple[Any, Dict[str, Any]]:
    """Slice 52L BF16 model to preset layers and MoE width (K x M) on CPU before GPU upload."""
    import torch
    from transformers import AutoModelForCausalLM

    pat = validate_preset(preset)
    type_map = {"M": "mamba", "E": "moe", "*": "attention"}
    cfg_dict = base_cfg.to_dict()
    cfg_dict.pop("hybrid_override_pattern", None)
    cfg_dict["num_hidden_layers"] = len(preset.keep_layers)
    cfg_dict["layers_block_type"] = [type_map[c] for c in pat]
    cfg_dict["n_routed_experts"] = preset.k_routed
    cfg_dict["moe_intermediate_size"] = preset.m_routed
    cfg_dict["num_experts_per_tok"] = preset.top_k
    cfg = type(base_cfg).from_dict(cfg_dict)
    cfg.use_kernels = False

    with torch.device("meta"):
        student = AutoModelForCausalLM.from_config(cfg, trust_remote_code=True)
    student = student.to(dtype=torch.bfloat16).to_empty(device="cpu")

    # Preserve embeddings frozen (protects Japanese/Katakana token geometry).
    student.model.embeddings.weight.data.copy_(base_model.model.embeddings.weight.detach().to(torch.bfloat16))
    student.model.embeddings.weight.requires_grad_(False)
    student.model.norm_f.weight.data.copy_(base_model.model.norm_f.weight.detach().to(torch.bfloat16))
    student.lm_head.weight.data.copy_(base_model.lm_head.weight.detach().to(torch.bfloat16))

    meta: Dict[str, Any] = {"preset": preset.name, "pattern": pat, "keep_layers": list(preset.keep_layers), "layers": {}}
    for new_l, old_l in enumerate(preset.keep_layers):
        src = base_model.model.layers[old_l]
        dst = student.model.layers[new_l]
        dst.norm.weight.data.copy_(src.norm.weight.detach().to(torch.bfloat16))
        ltype = PATTERN_52[old_l]
        if ltype in ("M", "*"):
            dst_params = dict(dst.mixer.named_parameters())
            for pname, pval in src.mixer.named_parameters():
                if pname in dst_params:
                    dst_params[pname].data.copy_(pval.detach().to(dst_params[pname].dtype))
            dst_bufs = dict(dst.mixer.named_buffers())
            for bname, bval in src.mixer.named_buffers():
                if bname in dst_bufs:
                    dst_bufs[bname].data.copy_(bval.detach().to(dst_bufs[bname].dtype))
            meta["layers"][f"L{new_l}"] = {"orig": old_l, "type": ltype}
        else:
            se, de = src.mixer, dst.mixer
            for proj in ("up_proj", "down_proj"):
                getattr(de.shared_experts, proj).weight.data.copy_(
                    getattr(se.shared_experts, proj).weight.detach().to(torch.bfloat16)
                )
            gate_w = se.gate.weight.detach().float()
            gate_b = se.gate.e_score_correction_bias.detach().float()
            scores = gate_w.norm(dim=1)
            top_e = torch.topk(scores, k=preset.k_routed, largest=True).indices.sort().values
            de.gate.weight.data.copy_(gate_w[top_e].to(de.gate.weight.dtype))
            de.gate.e_score_correction_bias.data.copy_(gate_b[top_e].to(de.gate.e_score_correction_bias.dtype))
            de.gate.e_score_correction_bias.requires_grad_(False)

            kept_m_map: List[List[int]] = []
            for ei, orig_e in enumerate(top_e.tolist()):
                src_exp = se.experts[orig_e]
                dst_exp = de.experts[ei]
                up_w = src_exp.up_proj.weight.detach().float()
                dn_w = src_exp.down_proj.weight.detach().float()
                imp = up_w.norm(dim=1) * dn_w.norm(dim=0)
                top_m = torch.topk(imp, k=preset.m_routed, largest=True).indices.sort().values
                dst_exp.up_proj.weight.data.copy_(up_w[top_m, :].to(torch.bfloat16))
                dst_exp.down_proj.weight.data.copy_(dn_w[:, top_m].to(torch.bfloat16))
                kept_m_map.append(top_m.tolist())
            meta["layers"][f"L{new_l}"] = {"orig": old_l, "type": "E", "top_e": top_e.tolist(), "k": preset.k_routed, "m": preset.m_routed}

    for name, p in student.named_parameters():
        if "embeddings.weight" in name or "e_score_correction_bias" in name:
            p.requires_grad_(False)
        else:
            p.requires_grad_(True)

    student = student.to(device)
    return student, meta


def _collate_batch(items: Sequence[Tuple[List[int], List[int]]], pad_id: int, device: Any) -> Tuple[Any, Any, Any]:
    import torch

    max_len = max(len(x[0]) for x in items)
    bsz = len(items)
    input_ids = torch.full((bsz, max_len), pad_id, dtype=torch.long)
    attn_mask = torch.zeros((bsz, max_len), dtype=torch.long)
    labels = torch.full((bsz, max_len), -100, dtype=torch.long)
    for i, (ids, lbls) in enumerate(items):
        ln = len(ids)
        input_ids[i, :ln] = torch.tensor(ids, dtype=torch.long)
        attn_mask[i, :ln] = 1
        labels[i, :ln] = torch.tensor(lbls, dtype=torch.long)
    return input_ids.to(device), attn_mask.to(device), labels.to(device)


def _evaluate_loss(model: Any, eval_items: Sequence[Tuple[List[int], List[int]]], pad_id: int, batch_size: int, device: Any) -> float:
    import torch

    model.eval()
    total_loss = 0.0
    total_batches = 0
    with torch.no_grad():
        for start in range(0, len(eval_items), batch_size):
            batch = eval_items[start : start + batch_size]
            ids, mask, lbls = _collate_batch(batch, pad_id, device)
            with torch.amp.autocast("cuda", dtype=torch.bfloat16, enabled=device.type == "cuda"):
                out = model(input_ids=ids, attention_mask=mask, labels=lbls, use_cache=False)
            total_loss += float(out.loss.item())
            total_batches += 1
    model.train()
    return total_loss / max(1, total_batches)


def run_training(args: argparse.Namespace, preset: ModelPreset, pattern: str) -> None:
    import torch
    from transformers import AutoModelForCausalLM, AutoTokenizer

    if not args.base_model:
        raise ValueError("--base-model is required when not using --dry-run")
    assert torch.cuda.is_available(), "CUDA GPU (Colab L4) is required for training"

    random.seed(args.seed)
    torch.manual_seed(args.seed)
    torch.cuda.manual_seed_all(args.seed)
    torch.backends.cuda.matmul.allow_tf32 = True
    device = torch.device("cuda:0")

    data_dir = Path(args.data_dir)
    out_dir = Path(args.output_dir) / f"{preset.name}_{args.mode}"
    out_dir.mkdir(parents=True, exist_ok=True)

    tokenizer = AutoTokenizer.from_pretrained(args.base_model, trust_remote_code=True)
    pad_id = tokenizer.pad_token_id if tokenizer.pad_token_id is not None else EOS_ID

    train_recs = load_jsonl(data_dir / "train.jsonl")
    eval_recs = load_jsonl(data_dir / "eval.jsonl")
    train_items = [tokenize_edama_sample(r["messages"], tokenizer, args.max_seq_len) for r in train_recs]
    eval_items = [tokenize_edama_sample(r["messages"], tokenizer, args.max_seq_len) for r in eval_recs]

    t0 = time.time()
    if args.mode == "prune-sft":
        print(f">>> Loading 52L BF16 base on CPU: {args.base_model}", flush=True)
        base_model = AutoModelForCausalLM.from_pretrained(
            args.base_model,
            torch_dtype=torch.bfloat16,
            trust_remote_code=True,
            low_cpu_mem_usage=True,
        )
        model, prune_meta = _prune_52l_to_preset(base_model, base_model.config, preset, device)
        del base_model
        gc.collect()
        torch.cuda.empty_cache()
        (out_dir / "pruning_meta.json").write_text(json.dumps(prune_meta, indent=2), encoding="utf-8")
        print(f">>> Pruned to {preset.name} ({pattern}) in {time.time() - t0:.1f}s", flush=True)
    else:
        from peft import LoraConfig, get_peft_model

        print(f">>> Loading model on CUDA BF16 for LoRA: {args.base_model}", flush=True)
        model = AutoModelForCausalLM.from_pretrained(
            args.base_model,
            torch_dtype=torch.bfloat16,
            trust_remote_code=True,
            device_map={"": 0},
        )
        lora_cfg = LoraConfig(
            r=args.lora_r,
            lora_alpha=args.lora_alpha,
            lora_dropout=0.05,
            bias="none",
            task_type="CAUSAL_LM",
            target_modules=["q_proj", "k_proj", "v_proj", "o_proj", "in_proj", "out_proj", "up_proj", "down_proj"],
        )
        model = get_peft_model(model, lora_cfg)
        model.print_trainable_parameters()

    model.gradient_checkpointing_enable()
    optimizer = _build_optimizer(model, args)
    rng = random.Random(args.seed)
    steps_per_epoch = math.ceil(len(train_items) / (args.batch_size * args.grad_accum))
    total_steps = max(1, steps_per_epoch * args.epochs)
    warmup_steps = max(1, int(0.05 * total_steps))
    best_eval = float("inf")
    global_step = 0
    model.train()

    for epoch in range(1, args.epochs + 1):
        rng.shuffle(train_items)
        optimizer.zero_grad(set_to_none=True)
        running_loss = 0.0
        micro_count = 0
        for start in range(0, len(train_items), args.batch_size):
            batch = train_items[start : start + args.batch_size]
            ids, mask, lbls = _collate_batch(batch, pad_id, device)
            with torch.amp.autocast("cuda", dtype=torch.bfloat16):
                out = model(input_ids=ids, attention_mask=mask, labels=lbls, use_cache=False)
                loss = out.loss / args.grad_accum
            loss.backward()
            running_loss += float(out.loss.item())
            micro_count += 1

            is_step = (micro_count % args.grad_accum == 0) or (start + args.batch_size >= len(train_items))
            if not is_step:
                continue

            if global_step < warmup_steps:
                lr_scale = float(global_step + 1) / float(warmup_steps)
            else:
                prog = float(global_step - warmup_steps) / float(max(1, total_steps - warmup_steps))
                lr_scale = 0.1 + 0.9 * 0.5 * (1.0 + math.cos(math.pi * min(1.0, prog)))
            for grp in optimizer.param_groups:
                grp["lr"] = args.lr * lr_scale

            torch.nn.utils.clip_grad_norm_(model.parameters(), 1.0)
            optimizer.step()
            optimizer.zero_grad(set_to_none=True)
            global_step += 1

            if global_step % 10 == 0 or global_step == total_steps:
                avg_loss = running_loss / max(1, micro_count)
                print(
                    f"[ep {epoch}/{args.epochs} step {global_step}/{total_steps}] "
                    f"train_loss={avg_loss:.4f} lr={args.lr * lr_scale:.2e}",
                    flush=True,
                )
                running_loss = 0.0
                micro_count = 0

        eval_loss = _evaluate_loss(model, eval_items, pad_id, args.batch_size, device)
        print(f">>> Epoch {epoch} eval_loss={eval_loss:.4f} (best={best_eval:.4f})", flush=True)
        if eval_loss < best_eval:
            best_eval = eval_loss
            best_dir = out_dir / "best"
            best_dir.mkdir(parents=True, exist_ok=True)
            model.save_pretrained(str(best_dir))
            tokenizer.save_pretrained(str(best_dir))

    if args.mode == "lora" and args.merge_lora:
        merged_dir = out_dir / "merged_bf16"
        merged_dir.mkdir(parents=True, exist_ok=True)
        merged = model.merge_and_unload()
        merged.save_pretrained(str(merged_dir))
        tokenizer.save_pretrained(str(merged_dir))
        print(f">>> Saved merged BF16 model to {merged_dir}", flush=True)

    summary = {
        "mode": args.mode,
        "preset": preset.name,
        "pattern": pattern,
        "best_eval_loss": round(best_eval, 5),
        "total_steps": global_step,
        "elapsed_sec": round(time.time() - t0, 1),
    }
    (out_dir / "train_summary.json").write_text(json.dumps(summary, indent=2), encoding="utf-8")
    print(f">>> Done: {json.dumps(summary)}", flush=True)


def parse_args() -> argparse.Namespace:
    p = argparse.ArgumentParser(description="Train or dry-run edama-yure on Colab L4 (24 GB).")
    p.add_argument("--mode", choices=("lora", "prune-sft"), default="prune-sft")
    p.add_argument("--preset", choices=tuple(PRESETS.keys()), default="m20_yure_micro")
    p.add_argument("--data-dir", default="train/data")
    p.add_argument("--base-model", default="")
    p.add_argument("--output-dir", default="train/outputs")
    p.add_argument("--optimizer", choices=("adamw8bit", "kahan_bf16"), default="adamw8bit")
    p.add_argument("--epochs", type=int, default=3)
    p.add_argument("--lr", type=float, default=None)
    p.add_argument("--batch-size", type=int, default=2)
    p.add_argument("--grad-accum", type=int, default=8)
    p.add_argument("--max-seq-len", type=int, default=1024)
    p.add_argument("--lora-r", type=int, default=16)
    p.add_argument("--lora-alpha", type=int, default=32)
    p.add_argument("--merge-lora", action="store_true")
    p.add_argument("--seed", type=int, default=42)
    p.add_argument("--dry-run", action="store_true")
    args = p.parse_args()
    if args.lr is None:
        args.lr = 2e-4 if args.mode == "lora" else 5e-5
    return args


def main() -> None:
    args = parse_args()
    preset = PRESETS[args.preset]
    pattern = validate_preset(preset)
    if args.dry_run:
        run_dry_run(args, preset, pattern)
    else:
        run_training(args, preset, pattern)


if __name__ == "__main__":
    main()
