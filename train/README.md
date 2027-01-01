# edama-yure 学習・プルーニング・評価パイプライン（Colab L4 24 GB）

`yure` 専用の超軽量ローカルモデル（`lab_control` / `ask_plan` / `grounded_explain` / `openoppai_encyclopedia`）を、Google Colab L4（24 GB VRAM, BF16 ネイティブ）で学習・プルーニング・評価するためのディレクトリです。

## プリセット一覧

| Preset | 構成 | パターン | MoE (`K/M/k`) | 目標 GGUF | L4 24 GB 見積 |
|---|---|---|---|---:|---|
| `m29_bal_v2` | 29L (`10M/14E/5*`) | `MEMEM*EMEME*EM*E*EME*EMEEMEME` | `24/768/6` | ~831–870 MB | LoRA / 8bit-SFT 対応 |
| `m20_yure_micro` | 20L (`7M/9E/4*`) | `MEME*EMEM*EME*EM*EME` | `12/512/4` | ~430–480 MB | LoRA / 8bit-SFT / Kahan 対応 |
| `m16_yure_nano` | 16L (`5M/8E/3*`) | `MEME*EME*EME*EME` | `8/512/4` | ~330–380 MB | LoRA / 8bit-SFT / Kahan 対応 |

すべてのプリセットで `L0..L3` を保護し、連続 `MM` / `**` / `EEE` を禁止し、すべての `*`（GQA）直後に `E`（MoE）を配置します。確認コマンド:

```bash
python3 train/config_presets.py
```

## ステップ 1：ローカル Mac で学習データ生成

```bash
go build -o yure ./cmd/yure
./yure dataset --adult -o train/data --seed 42
```

`train/data/` に `train.jsonl` / `eval.jsonl` / `blind_test.jsonl` / `manifest.json` が生成されます（`.gitignore` 対象）。

ローカルドライランでデータ整形・NFC 正規化・P0 BPE 境界（`</think>` = token `65025`）・VRAM 見積もりを検証します：

```bash
python3 train/train_colab_l4.py --dry-run --preset m20_yure_micro --data-dir train/data
```

## ステップ 2：Colab L4（24 GB）で学習

```bash
pip install -r train/requirements.txt

# パターン A：既存 M29 / edama BF16 に対する LoRA SFT（約 10〜15 分）
python3 train/train_colab_l4.py \
  --mode lora \
  --preset m29_bal_v2 \
  --base-model /path/to/edama-petit-m29-bf16 \
  --data-dir train/data \
  --output-dir train/outputs \
  --epochs 3 \
  --merge-lora

# パターン B：52L BF16 から m20_yure_micro / m16_yure_nano へプルーニング＋SFT
python3 train/train_colab_l4.py \
  --mode prune-sft \
  --preset m20_yure_micro \
  --base-model /path/to/edama-petit-52l-bf16 \
  --data-dir train/data \
  --optimizer adamw8bit \
  --epochs 3 \
  --batch-size 2 \
  --grad-accum 8
```

`--optimizer kahan_bf16` を指定すると、BF16 サブ ULP 丸め停滞を防ぐ内蔵 `KahanBF16AdamW` を使用します。

## ステップ 3：GGUF 変換・量子化

学習後のチェックポイント（`best/` または `merged_bf16/`）を、`edama-voice-companion/scripts/assemble_step6_mobile_gguf.py` の仕様（`PTQ1_0` + `Q2_0` + `Q4_0`, `ssm_a`/`ssm_d` `(1, 64)`, `ssm_norm.weight` `(512, 8)`）または `llama.cpp` の `convert_hf_to_gguf.py` + `llama-quantize` で GGUF 化します。

## ステップ 4：`eval_yure_llm.py` で Before vs After 比較

```bash
# 採点ロジックの自己テスト（モック HTTP サーバー使用）
python3 train/eval_yure_llm.py --self-test

# Before（学習前）
llama-server -m /path/to/base.gguf --port 8080
python3 train/eval_yure_llm.py \
  --llm-url http://127.0.0.1:8080 \
  --data train/data/blind_test.jsonl \
  --out-json train/outputs/eval_before.json \
  --out-md train/outputs/eval_before.md

# After（学習後）
llama-server -m /path/to/edama-yure-m20-micro.gguf --port 8080
python3 train/eval_yure_llm.py \
  --llm-url http://127.0.0.1:8080 \
  --data train/data/blind_test.jsonl \
  --out-json train/outputs/eval_after.json \
  --out-md train/outputs/eval_after.md
```

## ステップ 5：`yure` に接続して確認

```bash
llama-server -m /path/to/edama-yure-m20-micro.gguf --port 8080
./yure lab --adult --llm-url http://127.0.0.1:8080
./yure ask --adult --llm-url http://127.0.0.1:8080 "743mLの走行で下に沈まない理由を教えて"
```
