#!/usr/bin/env python3
"""Ejemplo de fuente de datos: toma cuotas y flota de PhoneBox y las manda a phonedesk."""
import json
import time
import urllib.request

PHONEBOX = "http://127.0.0.1:8770/agent/api/"
PHONEDESK = "http://127.0.0.1:7421/push/"


def get(path):
    request = urllib.request.Request(PHONEBOX + path, headers={"X-PhoneBox-Panel": "1"})
    with urllib.request.urlopen(request, timeout=10) as response:
        return json.load(response)


def push(key, body):
    request = urllib.request.Request(PHONEDESK + key, json.dumps(body).encode(), {"X-Phonedesk": "1"})
    urllib.request.urlopen(request, timeout=5).close()


def main():
    for provider in get("quotas")["providers"]:
        if provider["limits"]:
            push(provider["id"], {"title": provider["name"], "bars": [
                {"label": limit["label"], "percent": limit["percent"]} for limit in provider["limits"][:2]]})
    items = get("push")["items"]
    for key, name in (("fleet-home", "homelab"), ("fleet-vps", "vps")):
        if key in items:
            push(name, items[key]["data"])


if __name__ == "__main__":
    while True:
        try:
            main()
        except (OSError, ValueError, KeyError) as error:
            print(error, flush=True)
        time.sleep(30)
