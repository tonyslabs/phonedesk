#!/usr/bin/env python3
"""Manda a phonedesk el consumo de cada agente de IA (y la flota, si hay PhoneBox).

Cada fuente es independiente: la que falle no afecta a las demás. Claude, la VM y
Antigravity se leen del PhoneBox de esta máquina; Codex, de sus sesiones locales.
"""
import json
import subprocess
import time
import urllib.request
from datetime import datetime
from pathlib import Path

PHONEBOX = "http://127.0.0.1:8770/agent/api/"
PHONEDESK = "http://127.0.0.1:7421/push/"
CACHE = Path.home() / ".local/state/phonedesk/usage"
CODEX = Path.home() / ".codex/sessions"


def get(path):
    request = urllib.request.Request(PHONEBOX + path, headers={"X-PhoneBox-Panel": "1"})
    with urllib.request.urlopen(request, timeout=10) as response:
        return json.load(response)


def push(key, body):
    request = urllib.request.Request(PHONEDESK + key, json.dumps(body).encode(), {"X-Phonedesk": "1"})
    urllib.request.urlopen(request, timeout=5).close()


def bar(label, percent, reset=None):
    return {"label": label, "percent": percent, "reset": reset}


def claude():
    for provider in get("quotas")["providers"]:
        if provider["id"] == "claude" and provider["limits"]:
            push("claude", {"title": "Claude TUF", "bars": [
                bar(x["label"], x["percent"], x.get("resetsAt")) for x in provider["limits"][:2]]})


def claude_vm(items):
    """La VM suele estar apagada: se conserva el último dato, marcado como tal."""
    saved = CACHE / "claude-vm.json"
    if "claude-vm" in items:
        data = items["claude-vm"]["data"]
        body = {"title": "Claude VM", "bars": [
            bar("5 h", data["five"]["pct"]), bar("Semana", data["week"]["pct"])]}
        CACHE.mkdir(parents=True, exist_ok=True)
        saved.write_text(json.dumps(body))
    elif saved.exists():
        body = json.loads(saved.read_text())
        age = int((time.time() - saved.stat().st_mtime) // 3600)
        # Pasada la ventana, el porcentaje guardado ya no es real: se pone en cero.
        for item, window in zip(body["bars"], (5, 168)):
            if age >= window:
                item["percent"] = 0
        body["note"] = f"VM apagada · hace {age} h" if age else "VM apagada"
    else:
        body = {"title": "Claude VM", "bars": [], "note": "VM apagada"}
    push("claude-vm", body)


def antigravity(items):
    bars = [bar(label, items[key]["data"]["value"]) for key, label in (("agy-5h", "5 h"), ("agy-week", "Semana"))
            if key in items and isinstance(items[key]["data"].get("value"), (int, float))]
    reset = str(items.get("agy-5h", {}).get("data", {}).get("sub", "")).replace("se reinicia en ", "")
    body = {"title": "Antigravity", "bars": bars}
    if not bars:
        body["note"] = "sin datos"
    elif reset:
        body["note"] = f"sem {bars[-1]['percent']}% · {reset}"
    push("agy", body)


def codex_limits():
    """Último límite de 5 h y semanal que Codex anotó en sus sesiones recientes."""
    recent = sorted(CODEX.rglob("*.jsonl"), key=lambda p: p.stat().st_mtime, reverse=True)[:30]
    for path in recent:
        with path.open("rb") as file:
            file.seek(max(0, path.stat().st_size - 400_000))
            tail = file.read().decode(errors="replace").splitlines()
        for line in reversed(tail):
            if '"rate_limits"' not in line:
                continue
            try:
                limits = json.loads(line)["payload"]["rate_limits"]
            except (ValueError, KeyError, TypeError):
                continue
            if limits and limits.get("primary"):
                return limits
    return None


def codex():
    limits = codex_limits()
    if not limits:
        return push("codex", {"title": "Codex", "bars": [], "note": "sin datos"})
    bars = []
    for name, label in (("primary", "5 h"), ("secondary", "Semana")):
        window = limits.get(name)
        if window:
            expired = window.get("resets_at", 0) < time.time()
            bars.append(bar(label, 0 if expired else window["used_percent"],
                            None if expired else window["resets_at"] * 1000))
    push("codex", {"title": "Codex", "bars": bars})


def grok():
    result = subprocess.run(["grok", "usage", "--json"], capture_output=True, text=True, timeout=40,
                            stdin=subprocess.DEVNULL, cwd="/")
    if result.returncode != 0:
        push("grok", {"title": "Grok", "bars": [], "note": "ver /usage en grok"})
        return
    data = json.loads(result.stdout)
    percent = data.get("usedPercent", data.get("used_percent"))
    push("grok", {"title": "Grok", "bars": [] if percent is None else [bar("Plan", percent)]})


def fleet(items):
    for key, name in (("fleet-home", "homelab"), ("fleet-vps", "vps")):
        if key in items:
            push(name, items[key]["data"])


def attempt(source, *args):
    try:
        source(*args)
    except (OSError, ValueError, KeyError, TypeError, subprocess.TimeoutExpired) as error:
        print(f"{source.__name__}: {error}", flush=True)


def main():
    rounds = 0
    while True:
        try:
            items = get("push")["items"]
        except (OSError, ValueError, KeyError) as error:
            print(f"phonebox: {error}", flush=True)
            items = None
        attempt(claude)
        if items is not None:
            attempt(claude_vm, items)
            attempt(antigravity, items)
            attempt(fleet, items)
        attempt(codex)
        # Grok arranca un proceso pesado: basta cada 5 minutos, renovando antes de que caduque.
        if rounds % 8 == 0:
            attempt(grok)
        rounds += 1
        time.sleep(30)


if __name__ == "__main__":
    main()
