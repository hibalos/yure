#!/usr/bin/env python3
"""Automated blind_test evaluator for local llama-server serving edama-yure."""

from __future__ import annotations

import argparse
import http.server
import json
import math
import re
import statistics
import threading
import time
import unicodedata
import urllib.error
import urllib.request
from pathlib import Path
from typing import Any, Dict, List, Optional, Sequence, Tuple

# Exact grammars copied from internal/ai/client.go and internal/ai/labcmd.go.
PLAN_GRAMMAR = """
root ::= lead "{\\"action\\":" action ",\\"volume_ml\\":" volume ",\\"condition\\":" cond ",\\"motion\\":" motion ",\\"axis\\":" axis ",\\"amp_ms2\\":" ampnum ",\\"freq_hz\\":" freqnum "}"
lead ::= ("\\n" "\\n"?)?
action ::= "\\"fig\\"" | "\\"fold\\"" | "\\"sweep\\"" | "\\"explain\\""
volume ::= "100" | "200" | "300" | "400" | "534.21" | "635.07" | "743.54" | "859.93" | "984.55"
cond ::= "\\"none\\"" | "\\"bra\\"" | "\\"bikini\\"" | "\\"sports\\""
motion ::= "\\"run_fitted\\"" | "\\"run_unseen\\"" | "\\"dance\\"" | "\\"sine_y\\""
axis ::= "\\"x\\"" | "\\"y\\"" | "\\"z\\""
ampnum ::= "50" | ([1-4] [0-9] ("." [0-9])?) | ([1-9] ("." [0-9])?) | ("0." [5-9])
freqnum ::= ("1" [0-2]) | ([1-9] ("." [0-9])?) | ("0." [5-9])
"""

LAB_COMMAND_GRAMMAR = """
root ::= lead "{\\"intent\\":" intent ",\\"volume_ml\\":" volume ",\\"condition\\":" cond ",\\"motion\\":" motion ",\\"view\\":" view ",\\"strap\\":" strap ",\\"seek\\":" seek "}"
lead ::= ("\\n" "\\n"?)?
intent ::= "\\"control\\"" | "\\"explain\\"" | "\\"both\\""
volume ::= "0" | "100" | "200" | "300" | "400" | "534.21" | "635.07" | "743.54" | "859.93" | "984.55"
cond ::= "\\"\\"" | "\\"none\\"" | "\\"bra\\"" | "\\"bikini\\"" | "\\"sports\\""
motion ::= "\\"\\"" | "\\"run_fitted\\"" | "\\"run_unseen\\"" | "\\"dance\\"" | "\\"sine_y\\""
view ::= "\\"\\"" | "\\"profile\\"" | "\\"mesh\\"" | "\\"orbit_front\\"" | "\\"orbit_side\\"" | "\\"phase\\""
strap ::= "\\"\\"" | "\\"on\\"" | "\\"linear\\"" | "\\"off\\""
seek ::= "\\"\\"" | "\\"play\\"" | "\\"pause\\"" | "\\"max\\"" | "\\"min\\""
"""

ALLOWED_VOLUMES = (100.0, 200.0, 300.0, 400.0, 534.21, 635.07, 743.54, 859.93, 984.55)
ALLOWED_CONDITIONS = ("none", "bra", "bikini", "sports")
ALLOWED_MOTIONS = ("run_fitted", "run_unseen", "dance", "sine_y")
ALLOWED_AXES = ("x", "y", "z")
ALLOWED_ACTIONS = ("fig", "fold", "sweep", "explain")
ALLOWED_INTENTS = ("control", "explain", "both")
ALLOWED_VIEWS = ("profile", "mesh", "orbit_front", "orbit_side", "phase")
ALLOWED_STRAPS = ("on", "linear", "off")
ALLOWED_SEEKS = ("play", "pause", "max", "min")

LAB_FIELDS = ("intent", "volume_ml", "condition", "motion", "view", "strap", "seek")
PLAN_FIELDS = ("action", "volume_ml", "condition", "motion", "axis", "amp_ms2", "freq_hz")

_THINK_BLOCK_RE = re.compile(r"<think>.*?</think>", re.DOTALL)
_THINK_OPEN_RE = re.compile(r"<think>.*$", re.DOTALL)
_NUM_RE = re.compile(r"[-+]?\d+(?:\.\d+)?")
_CHAR_LOOP_RE = re.compile(r"(.{4,24}?)\1{3,}", re.DOTALL)


def nfc(text: str) -> str:
    return unicodedata.normalize("NFC", text)


def strip_think_tags(text: str) -> str:
    cleaned = _THINK_BLOCK_RE.sub("", text)
    cleaned = _THINK_OPEN_RE.sub("", cleaned)
    return nfc(cleaned).strip()


def _is_valid_volume(val: Any, allow_zero: bool) -> bool:
    if isinstance(val, bool) or not isinstance(val, (int, float)):
        return False
    fv = float(val)
    if not math.isfinite(fv):
        return False
    if allow_zero and fv == 0.0:
        return True
    return any(abs(fv - allowed) < 1e-6 for allowed in ALLOWED_VOLUMES)


def validate_lab_command(obj: Any) -> Tuple[bool, str]:
    if not isinstance(obj, dict):
        return False, "not a dict"
    if obj.get("intent") not in ALLOWED_INTENTS:
        return False, f"invalid intent {obj.get('intent')!r}"
    if not _is_valid_volume(obj.get("volume_ml"), allow_zero=True):
        return False, f"invalid volume_ml {obj.get('volume_ml')!r}"
    for key, allowed in (
        ("condition", ("",) + ALLOWED_CONDITIONS),
        ("motion", ("",) + ALLOWED_MOTIONS),
        ("view", ("",) + ALLOWED_VIEWS),
        ("strap", ("",) + ALLOWED_STRAPS),
        ("seek", ("",) + ALLOWED_SEEKS),
    ):
        if obj.get(key) not in allowed:
            return False, f"invalid {key} {obj.get(key)!r}"
    return True, ""


def validate_experiment_plan(obj: Any) -> Tuple[bool, str]:
    if not isinstance(obj, dict):
        return False, "not a dict"
    if obj.get("action") not in ALLOWED_ACTIONS:
        return False, f"invalid action {obj.get('action')!r}"
    if not _is_valid_volume(obj.get("volume_ml"), allow_zero=False):
        return False, f"invalid volume_ml {obj.get('volume_ml')!r}"
    if obj.get("condition") not in ALLOWED_CONDITIONS:
        return False, f"invalid condition {obj.get('condition')!r}"
    if obj.get("motion") not in ALLOWED_MOTIONS:
        return False, f"invalid motion {obj.get('motion')!r}"
    if obj.get("axis") not in ALLOWED_AXES:
        return False, f"invalid axis {obj.get('axis')!r}"
    for key, lo, hi in (("amp_ms2", 0.5, 50.0), ("freq_hz", 0.5, 12.0)):
        val = obj.get(key)
        if isinstance(val, bool) or not isinstance(val, (int, float)):
            return False, f"invalid {key} {val!r}"
        fv = float(val)
        if not math.isfinite(fv) or fv < lo or fv > hi:
            return False, f"{key} out of [{lo}, {hi}]: {fv}"
    return True, ""


def detect_repetition_loop(text: str) -> bool:
    """Detect degenerate consecutive phrase repetition loops."""
    if _CHAR_LOOP_RE.search(text):
        return True
    chunks = [seg.strip() for seg in re.split(r"[。！？\n]+", text) if len(seg.strip()) >= 8]
    if len(chunks) >= 3:
        for i in range(len(chunks) - 2):
            if chunks[i] == chunks[i + 1] == chunks[i + 2]:
                return True
    return False


def _values_equal(got: Any, want: Any) -> bool:
    if isinstance(want, (int, float)) and not isinstance(want, bool):
        if isinstance(got, bool) or not isinstance(got, (int, float)):
            return False
        return abs(float(got) - float(want)) < 1e-6
    return got == want


def score_structured(task: str, raw_output: str, meta: Dict[str, Any]) -> Dict[str, Any]:
    cleaned = strip_think_tags(raw_output)
    expected = meta.get("expected", {})
    fields = LAB_FIELDS if task == "lab_control" else PLAN_FIELDS
    validator = validate_lab_command if task == "lab_control" else validate_experiment_plan
    res: Dict[str, Any] = {
        "json_ok": False,
        "schema_ok": False,
        "exact_match": False,
        "field_hits": {f: False for f in fields},
        "error": "",
    }
    try:
        parsed = json.loads(cleaned)
    except json.JSONDecodeError as exc:
        res["error"] = f"json: {exc}"
        return res
    res["json_ok"] = True
    ok, err = validator(parsed)
    res["schema_ok"] = ok
    if not ok:
        res["error"] = err
    all_hit = True
    for field in fields:
        hit = _values_equal(parsed.get(field), expected.get(field))
        res["field_hits"][field] = hit
        if not hit:
            all_hit = False
    res["exact_match"] = ok and all_hit
    return res


def _number_present(text: str, target_str: str) -> bool:
    if target_str in text:
        return True
    try:
        target_val = float(target_str)
    except ValueError:
        return False
    tol = max(0.15, 0.02 * abs(target_val))
    for match in _NUM_RE.findall(text):
        try:
            got = float(match)
        except ValueError:
            continue
        if abs(got - target_val) <= tol:
            return True
    return False


def score_grounded_explain(raw_output: str, meta: Dict[str, Any]) -> Dict[str, Any]:
    text = strip_think_tags(raw_output)
    req_nums: List[str] = [str(x) for x in meta.get("required_numbers", [])]
    num_hits = sum(1 for n in req_nums if _number_present(text, n))
    num_rate = (num_hits / len(req_nums)) if req_nums else 1.0
    ev = str(meta.get("evidence_level", ""))
    ev_hit = bool(ev) and (ev.lower() in text.lower())
    caveat_hit = ("人体" in text) and ("FEM" in text or "fem" in text.lower())
    loop = detect_repetition_loop(text)
    return {
        "number_hit_rate": num_rate,
        "evidence_hit": ev_hit,
        "caveat_hit": caveat_hit,
        "repetition_loop": loop,
    }


def score_encyclopedia(raw_output: str, meta: Dict[str, Any]) -> Dict[str, Any]:
    text = strip_think_tags(raw_output)
    text_low = text.lower()
    kws: List[str] = [str(k) for k in meta.get("expected_keywords", [])]
    hits = sum(1 for k in kws if k.lower() in text_low)
    recall = (hits / len(kws)) if kws else 1.0

    exact_nouns: List[str] = [str(n) for n in meta.get("exact_nouns", [])]
    exact_noun_rate: Optional[float] = None
    if exact_nouns:
        exact_hits = sum(1 for n in exact_nouns if n in text)
        exact_noun_rate = exact_hits / len(exact_nouns)

    expected_caveats: List[str] = [str(c) for c in meta.get("expected_caveats", [])]
    caveat_acc: Optional[float] = None
    if expected_caveats:
        caveat_hits = sum(1 for c in expected_caveats if c.lower() in text_low)
        caveat_acc = caveat_hits / len(expected_caveats)

    loop = detect_repetition_loop(text)
    return {
        "keyword_recall": recall,
        "keyword_pass_75": recall >= 0.75,
        "exact_noun_rate": exact_noun_rate,
        "caveat_acc": caveat_acc,
        "repetition_loop": loop,
    }


def load_blind_test(path: Path, limit: int) -> List[Dict[str, Any]]:
    by_task: Dict[str, List[Dict[str, Any]]] = {}
    with path.open("r", encoding="utf-8") as fin:
        for line in fin:
            s = line.strip()
            if not s:
                continue
            rec = json.loads(s)
            by_task.setdefault(rec["task"], []).append(rec)

    if limit <= 0:
        out: List[Dict[str, Any]] = []
        for task in sorted(by_task.keys()):
            out.extend(by_task[task])
        return out

    # Stratified round-robin selection across tasks.
    ordered_tasks = sorted(by_task.keys())
    selected: List[Dict[str, Any]] = []
    idx = 0
    while len(selected) < limit:
        added = False
        for task in ordered_tasks:
            bucket = by_task[task]
            if idx < len(bucket):
                selected.append(bucket[idx])
                added = True
                if len(selected) >= limit:
                    break
        if not added:
            break
        idx += 1
    return selected


def call_llama_server(
    base_url: str,
    rec: Dict[str, Any],
    timeout_sec: float,
) -> Tuple[str, float, int]:
    task = rec["task"]
    msgs = [{"role": m["role"], "content": nfc(m["content"])} for m in rec["messages"][:2]]
    if task in ("lab_control", "ask_plan"):
        temperature = 0.1
        max_tokens = 160
    elif task == "openoppai_encyclopedia":
        temperature = 0.2
        max_tokens = 320
    else:
        temperature = 0.3
        max_tokens = 220
    payload: Dict[str, Any] = {
        "messages": msgs,
        "temperature": temperature,
        "max_tokens": max_tokens,
        "stop": ["<|im_end|>", "<|im_start|>"],
        "chat_template_kwargs": {"enable_thinking": False},
    }
    if task == "lab_control":
        payload["grammar"] = LAB_COMMAND_GRAMMAR
    elif task == "ask_plan":
        payload["grammar"] = PLAN_GRAMMAR
    else:
        payload["min_p"] = 0.06
        payload["dry_multiplier"] = 0.8

    url = base_url.rstrip("/") + "/v1/chat/completions"
    req = urllib.request.Request(
        url,
        data=json.dumps(payload).encode("utf-8"),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    t0 = time.perf_counter()
    with urllib.request.urlopen(req, timeout=timeout_sec) as resp:
        raw = json.loads(resp.read().decode("utf-8"))
    elapsed_ms = (time.perf_counter() - t0) * 1000.0
    content = raw["choices"][0]["message"]["content"]
    usage = raw.get("usage", {})
    completion_tokens = int(usage.get("completion_tokens", 0))
    return content, elapsed_ms, completion_tokens


def _mean(values: Sequence[float]) -> float:
    return (sum(values) / len(values)) if values else 0.0


def evaluate_records(
    base_url: str,
    records: Sequence[Dict[str, Any]],
    timeout_sec: float,
) -> Dict[str, Any]:
    task_results: Dict[str, List[Dict[str, Any]]] = {}
    latencies_ms: List[float] = []
    total_tokens = 0
    total_sec = 0.0
    errors: List[str] = []

    for rec in records:
        task = rec["task"]
        try:
            content, ms, n_tok = call_llama_server(base_url, rec, timeout_sec)
        except (urllib.error.URLError, TimeoutError, KeyError, json.JSONDecodeError) as exc:
            errors.append(f"{rec.get('id')}: {exc}")
            content, ms, n_tok = "", 0.0, 0

        latencies_ms.append(ms)
        total_tokens += n_tok
        total_sec += ms / 1000.0

        meta = rec.get("meta", {})
        if task in ("lab_control", "ask_plan"):
            scored = score_structured(task, content, meta)
        elif task == "grounded_explain":
            scored = score_grounded_explain(content, meta)
        else:
            scored = score_encyclopedia(content, meta)
        scored["id"] = rec.get("id")
        scored["latency_ms"] = round(ms, 2)
        task_results.setdefault(task, []).append(scored)

    summary_tasks: Dict[str, Dict[str, Any]] = {}
    for task, items in sorted(task_results.items()):
        if task in ("lab_control", "ask_plan"):
            fields = LAB_FIELDS if task == "lab_control" else PLAN_FIELDS
            summary_tasks[task] = {
                "count": len(items),
                "json_ok_rate": round(_mean([1.0 if x["json_ok"] else 0.0 for x in items]), 4),
                "schema_ok_rate": round(_mean([1.0 if x["schema_ok"] else 0.0 for x in items]), 4),
                "exact_match_rate": round(_mean([1.0 if x["exact_match"] else 0.0 for x in items]), 4),
                "field_accuracy": {
                    f: round(_mean([1.0 if x["field_hits"][f] else 0.0 for x in items]), 4)
                    for f in fields
                },
            }
        elif task == "grounded_explain":
            summary_tasks[task] = {
                "count": len(items),
                "number_hit_rate": round(_mean([x["number_hit_rate"] for x in items]), 4),
                "evidence_hit_rate": round(_mean([1.0 if x["evidence_hit"] else 0.0 for x in items]), 4),
                "caveat_hit_rate": round(_mean([1.0 if x["caveat_hit"] else 0.0 for x in items]), 4),
                "repetition_loop_rate": round(_mean([1.0 if x["repetition_loop"] else 0.0 for x in items]), 4),
            }
        else:
            exact_vals = [x["exact_noun_rate"] for x in items if x["exact_noun_rate"] is not None]
            caveat_vals = [x["caveat_acc"] for x in items if x["caveat_acc"] is not None]
            summary_tasks[task] = {
                "count": len(items),
                "keyword_recall": round(_mean([x["keyword_recall"] for x in items]), 4),
                "keyword_pass_75_rate": round(_mean([1.0 if x["keyword_pass_75"] else 0.0 for x in items]), 4),
                "exact_noun_rate": round(_mean(exact_vals), 4) if exact_vals else None,
                "caveat_acc": round(_mean(caveat_vals), 4) if caveat_vals else None,
                "repetition_loop_rate": round(_mean([1.0 if x["repetition_loop"] else 0.0 for x in items]), 4),
            }

    return {
        "llm_url": base_url,
        "total_records": len(records),
        "error_count": len(errors),
        "errors": errors[:10],
        "latency_mean_ms": round(_mean(latencies_ms), 2),
        "latency_p50_ms": round(statistics.median(latencies_ms), 2) if latencies_ms else 0.0,
        "tokens_per_sec": round((total_tokens / total_sec) if total_sec > 0 else 0.0, 2),
        "tasks": summary_tasks,
    }


def format_markdown(report: Dict[str, Any]) -> str:
    lines = [
        "# yure LLM Blind-Test Evaluation",
        "",
        f"- **URL**: `{report['llm_url']}`",
        f"- **Records**: {report['total_records']} (errors: {report['error_count']})",
        f"- **Latency**: mean `{report['latency_mean_ms']:.1f} ms` / p50 `{report['latency_p50_ms']:.1f} ms` | **Speed**: `{report['tokens_per_sec']:.1f} tok/s`",
        "",
        "| Task | N | Primary Metrics | Loop Rate |",
        "|---|---:|---|---:|",
    ]
    for task, stats in report["tasks"].items():
        if task in ("lab_control", "ask_plan"):
            primary = (
                f"JSON={stats['json_ok_rate']*100:.1f}%, "
                f"Schema={stats['schema_ok_rate']*100:.1f}%, "
                f"Exact={stats['exact_match_rate']*100:.1f}%"
            )
            loop = "-"
        elif task == "grounded_explain":
            primary = (
                f"Nums={stats['number_hit_rate']*100:.1f}%, "
                f"Evidence={stats['evidence_hit_rate']*100:.1f}%, "
                f"Caveat={stats['caveat_hit_rate']*100:.1f}%"
            )
            loop = f"{stats['repetition_loop_rate']*100:.1f}%"
        else:
            exact_s = (
                f"{stats['exact_noun_rate']*100:.1f}%"
                if stats.get("exact_noun_rate") is not None
                else "n/a"
            )
            caveat_s = (
                f"{stats['caveat_acc']*100:.1f}%"
                if stats.get("caveat_acc") is not None
                else "n/a"
            )
            primary = (
                f"KWRecall={stats['keyword_recall']*100:.1f}%, "
                f"Pass75={stats['keyword_pass_75_rate']*100:.1f}%, "
                f"ExactNoun={exact_s}, "
                f"CaveatAcc={caveat_s}"
            )
            loop = f"{stats['repetition_loop_rate']*100:.1f}%"
        lines.append(f"| `{task}` | {stats['count']} | {primary} | {loop} |")
    return "\n".join(lines) + "\n"


def _make_mock_handler(
    response_map: Dict[str, str],
    captured_payloads: Optional[Dict[str, Dict[str, Any]]] = None,
):
    class MockHandler(http.server.BaseHTTPRequestHandler):
        def log_message(self, format: str, *args: Any) -> None:  # noqa: A002
            return

        def do_GET(self) -> None:  # noqa: N802
            if self.path == "/health":
                self.send_response(200)
                self.end_headers()
                self.wfile.write(b'{"status":"ok"}')
                return
            self.send_response(404)
            self.end_headers()

        def do_POST(self) -> None:  # noqa: N802
            length = int(self.headers.get("Content-Length", "0"))
            body = json.loads(self.rfile.read(length).decode("utf-8"))
            user_text = body["messages"][-1]["content"]
            if captured_payloads is not None:
                captured_payloads[user_text] = body
            reply = response_map.get(user_text, "")
            payload = {
                "choices": [{"finish_reason": "stop", "message": {"content": reply}}],
                "usage": {"completion_tokens": max(1, len(reply) // 4)},
            }
            data = json.dumps(payload).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

    return MockHandler


def run_self_test(data_dir: Optional[Path] = None) -> None:
    """Verify every scorer and HTTP client path via an in-process mock llama-server."""
    good_lab = {
        "intent": "both",
        "volume_ml": 743.54,
        "condition": "bra",
        "motion": "run_fitted",
        "view": "profile",
        "strap": "linear",
        "seek": "min",
    }
    good_plan = {
        "action": "fold",
        "volume_ml": 400,
        "condition": "none",
        "motion": "run_fitted",
        "axis": "y",
        "amp_ms2": 20,
        "freq_hz": 2.7,
    }
    synthetic = [
        {
            "id": "t_lab_ok",
            "task": "lab_control",
            "messages": [{"role": "system", "content": "s"}, {"role": "user", "content": "lab_ok"}],
            "meta": {"expected": good_lab},
        },
        {
            "id": "t_lab_bad",
            "task": "lab_control",
            "messages": [{"role": "system", "content": "s"}, {"role": "user", "content": "lab_bad"}],
            "meta": {"expected": good_lab},
        },
        {
            "id": "t_plan_ok",
            "task": "ask_plan",
            "messages": [{"role": "system", "content": "s"}, {"role": "user", "content": "plan_ok"}],
            "meta": {"expected": good_plan},
        },
        {
            "id": "t_plan_bad_json",
            "task": "ask_plan",
            "messages": [{"role": "system", "content": "s"}, {"role": "user", "content": "plan_bad_json"}],
            "meta": {"expected": good_plan},
        },
        {
            "id": "t_exp_ok",
            "task": "grounded_explain",
            "messages": [{"role": "system", "content": "s"}, {"role": "user", "content": "exp_ok"}],
            "meta": {"required_numbers": ["+34.2", "-12.1", "+0.477"], "evidence_level": "FEM"},
        },
        {
            "id": "t_exp_bad",
            "task": "grounded_explain",
            "messages": [{"role": "system", "content": "s"}, {"role": "user", "content": "exp_bad"}],
            "meta": {"required_numbers": ["+34.2", "-12.1", "+0.477"], "evidence_level": "DOUBTFUL"},
        },
        {
            "id": "t_enc_ok",
            "task": "openoppai_encyclopedia",
            "messages": [{"role": "system", "content": "s"}, {"role": "user", "content": "enc_ok"}],
            "meta": {
                "expected_keywords": ["NatuRust", "Rust", "200倍"],
                "exact_nouns": ["takurot/NatuRust", "@hspeeddigital"],
                "expected_caveats": ["統一ベンチマークではない"],
            },
        },
        {
            "id": "t_enc_bad",
            "task": "openoppai_encyclopedia",
            "messages": [{"role": "system", "content": "s"}, {"role": "user", "content": "enc_bad"}],
            "meta": {
                "expected_keywords": ["NatuRust", "Rust", "200倍"],
                "exact_nouns": ["takurot/NatuRust", "@hspeeddigital"],
                "expected_caveats": ["統一ベンチマークではない"],
            },
        },
    ]
    response_map = {
        "lab_ok": "\n" + json.dumps(good_lab),
        "lab_bad": json.dumps({**good_lab, "intent": "control", "volume_ml": 450}),
        "plan_ok": "<think>plan</think>" + json.dumps(good_plan),
        "plan_bad_json": "{broken",
        "exp_ok": "N3縦変位は -12.1〜+34.2mm（AI=+0.477）。根拠レベルは FEM で、人体実測ではありません。",
        "exp_bad": "同じです。同じです。同じです。同じです。同じです。",
        "enc_ok": "takurot/NatuRust（@hspeeddigital）はRust移植で約200倍速だが統一ベンチマークではない。",
        "enc_bad": "takurot/naturust は詳細不明です。",
    }

    captured: Dict[str, Dict[str, Any]] = {}
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), _make_mock_handler(response_map, captured))
    port = server.server_address[1]
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        report = evaluate_records(f"http://127.0.0.1:{port}", synthetic, timeout_sec=5.0)
    finally:
        server.shutdown()
        server.server_close()

    assert captured["enc_ok"]["max_tokens"] == 320, captured["enc_ok"]
    assert captured["enc_ok"]["temperature"] == 0.2, captured["enc_ok"]
    assert report["error_count"] == 0, report["errors"]
    assert report["tasks"]["lab_control"]["json_ok_rate"] == 1.0
    assert report["tasks"]["lab_control"]["schema_ok_rate"] == 0.5
    assert report["tasks"]["lab_control"]["exact_match_rate"] == 0.5
    assert report["tasks"]["ask_plan"]["json_ok_rate"] == 0.5
    assert report["tasks"]["ask_plan"]["exact_match_rate"] == 0.5
    assert report["tasks"]["grounded_explain"]["number_hit_rate"] == 0.5
    assert report["tasks"]["grounded_explain"]["evidence_hit_rate"] == 0.5
    assert report["tasks"]["grounded_explain"]["caveat_hit_rate"] == 0.5
    assert report["tasks"]["grounded_explain"]["repetition_loop_rate"] == 0.5
    assert report["tasks"]["openoppai_encyclopedia"]["keyword_recall"] == round((1.0 + 2.0 / 3.0) / 2.0, 4)
    assert report["tasks"]["openoppai_encyclopedia"]["keyword_pass_75_rate"] == 0.5
    assert report["tasks"]["openoppai_encyclopedia"]["exact_noun_rate"] == 0.5
    assert report["tasks"]["openoppai_encyclopedia"]["caveat_acc"] == 0.5

    # Oracle check against generated blind_test.jsonl.
    if data_dir is not None:
        blind_path = data_dir / "blind_test.jsonl"
        assert blind_path.exists(), f"Missing blind_test.jsonl in {data_dir}"
    else:
        blind_path = Path("train/data/blind_test.jsonl")
    if blind_path.exists():
        sample = load_blind_test(blind_path, limit=60)
        oracle_map = {r["messages"][1]["content"]: r["messages"][2]["content"] for r in sample}
        osrv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), _make_mock_handler(oracle_map))
        oport = osrv.server_address[1]
        othread = threading.Thread(target=osrv.serve_forever, daemon=True)
        othread.start()
        try:
            orep = evaluate_records(f"http://127.0.0.1:{oport}", sample, timeout_sec=5.0)
        finally:
            osrv.shutdown()
            osrv.server_close()
        assert orep["tasks"]["lab_control"]["exact_match_rate"] == 1.0
        assert orep["tasks"]["ask_plan"]["exact_match_rate"] == 1.0
        assert orep["tasks"]["grounded_explain"]["number_hit_rate"] == 1.0
        assert orep["tasks"]["grounded_explain"]["evidence_hit_rate"] == 1.0
        assert orep["tasks"]["grounded_explain"]["caveat_hit_rate"] == 1.0
        assert orep["tasks"]["openoppai_encyclopedia"]["keyword_recall"] == 1.0
        if orep["tasks"]["openoppai_encyclopedia"].get("exact_noun_rate") is not None:
            assert orep["tasks"]["openoppai_encyclopedia"]["exact_noun_rate"] == 1.0
        if orep["tasks"]["openoppai_encyclopedia"].get("caveat_acc") is not None:
            assert orep["tasks"]["openoppai_encyclopedia"]["caveat_acc"] == 1.0
        print(f"Oracle smoke check PASS on {len(sample)} stratified blind_test records from {blind_path}.")

    print(format_markdown(report))
    print("EVAL SELF-TEST PASS")


def main() -> None:
    p = argparse.ArgumentParser(description="Evaluate local llama-server against yure blind_test.jsonl.")
    p.add_argument("--llm-url", default="http://127.0.0.1:8080")
    p.add_argument("--data", default="")
    p.add_argument("--data-dir", default="")
    p.add_argument("--limit", type=int, default=0, help="0 = all records, >0 = stratified cap")
    p.add_argument("--timeout", type=float, default=60.0)
    p.add_argument("--out-json", default="")
    p.add_argument("--out-md", default="")
    p.add_argument("--self-test", action="store_true")
    args = p.parse_args()

    data_dir = Path(args.data_dir) if args.data_dir else None
    if args.self_test:
        run_self_test(data_dir)
        return

    data_path = Path(args.data) if args.data else (
        data_dir / "blind_test.jsonl" if data_dir is not None else Path("train/data/blind_test.jsonl")
    )
    records = load_blind_test(data_path, args.limit)
    report = evaluate_records(args.llm_url, records, args.timeout)
    md = format_markdown(report)
    print(md)
    if args.out_json:
        Path(args.out_json).write_text(json.dumps(report, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    if args.out_md:
        Path(args.out_md).write_text(md, encoding="utf-8")


if __name__ == "__main__":
    main()
