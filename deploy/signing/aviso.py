#!/usr/bin/env python3
"""Corre en el homelab (cron): avisa por ntfy un día antes y al caducar la firma de PhoneDesk."""
import sys
import urllib.request
from datetime import datetime, timedelta, timezone
from pathlib import Path

HERE = Path(__file__).resolve().parent
ENV = Path.home() / "docker/apps/backend-manager/.env"
TOPIC = "bakman-jobs"


def stage(expiry, now):
    if now >= expiry:
        return "vencida"
    return "pronto" if expiry - now <= timedelta(days=1) else ""


def send(title, body, priority):
    env = dict(line.split("=", 1) for line in ENV.read_text().splitlines()
               if line.startswith(("NTFY_TOKEN=", "NTFY_PUBLIC_URL=")))
    url = env["NTFY_PUBLIC_URL"].strip().strip('"').rstrip("/")
    request = urllib.request.Request(f"{url}/{TOPIC}", data=body.encode(), method="POST", headers={
        "Authorization": "Bearer " + env["NTFY_TOKEN"].strip().strip('"'),
        "Title": title, "Priority": priority, "Tags": "iphone"})
    urllib.request.urlopen(request, timeout=15).read()


def main():
    if "--probar" in sys.argv:
        return send("PhoneDesk: prueba", "Así llegará el aviso de refirma.", "default")
    try:
        expiry = datetime.fromisoformat((HERE / "expiry").read_text().strip())
    except (OSError, ValueError):
        return
    now = stage(expiry, datetime.now(timezone.utc))
    mark = HERE / "avisado"
    key = f"{expiry.isoformat()} {now}"
    if not now or (mark.exists() and mark.read_text() == key):
        return
    send("PhoneDesk: refirmar", "La firma ya venció." if now == "vencida" else "La firma vence en menos de un día.",
         "high")
    mark.write_text(key)


if __name__ == "__main__":
    main()
