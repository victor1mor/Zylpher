"""Plano offline e observações de leitura em duas sessões de laboratório."""

import http.client
import json
import os
import re
import sys
from datetime import datetime, timezone
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
REQUIRED = ("ZYLPHER_API_KEY", "ZYLPHER_PROVA_A", "ZYLPHER_PROVA_B")
CATALOGS = ("chats", "contacts", "groups", "labels", "channels", "communities", "privacy")
SESSION = "/sessions/{name}"
LIMIT = 8 * 1024 * 1024


def plan():
    paths = json.loads((ROOT / "openapi.json").read_text(encoding="utf-8"))["paths"]
    routes = ["/health", SESSION, SESSION + "/statuses", SESSION + "/groups/{jid}",
              SESSION + "/chats/{jid}/messages", *(SESSION + "/" + key for key in CATALOGS)]
    guide = (ROOT / "docs/provas/aparelhos.md").read_text(encoding="utf-8")
    matrix = (ROOT / "docs/entrega-local.md").read_text(encoding="utf-8").split("## Matriz ampliada")[-1]
    lines = [str(n) for n in range(1, 20)]
    checks = {
        "rotas_get": all("get" in paths.get(route, {}) for route in routes),
        "matriz_e_roteiro": all(re.findall(r"^\| (\d+)\. ", text, re.M) == lines for text in (matrix, guide)),
    }
    return {"modo": "plano", "rede": False, "checagens": checks, "variaveis_para_leitura": REQUIRED,
            "linhas_sem_aceite": 19, "roteiro": "docs/provas/aparelhos.md"}, all(checks.values())


def get(port, token, path):
    # Direct loopback only. No redirects, proxies, response excerpts or URL in diagnostics.
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=10)
    try:
        conn.request("GET", path, headers={"Authorization": "Bearer " + token})
        res = conn.getresponse()
        if res.status != 200:
            return res.status, None
        raw = res.read(LIMIT + 1)
        if len(raw) <= LIMIT:
            return 200, json.loads(raw)
    except (OSError, http.client.HTTPException, ValueError, RecursionError):
        pass
    finally:
        conn.close()
    return 0, None


def utc():
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds")


def individual(value):
    # The webhook may include a device. History and Status use the bare sender.
    match = re.fullmatch(r"([1-9][0-9]{0,19})(?::([1-9][0-9]{0,4}))?@(lid|s\.whatsapp\.net)", value)
    if not match or int(match[1]) >= 2**64 or int(match[2] or 0) > 65535:
        return None
    if match[3] != "lid" and not 8 <= len(match[1]) <= 15:
        return None
    return match[1] + "@" + match[3]


def valid_id(value):
    return isinstance(value, str) and re.fullmatch(r"[!-~]{1,256}", value) is not None


def valid_group(value):
    return (re.fullmatch(r"[0-9]{1,20}(?:-[0-9]{1,20})?@g\.us", value) is not None
            and all(0 < int(n) < 2**64 for n in value.split("@")[0].split("-")))


def valid_entry(key, row):
    if not isinstance(row, dict):
        return False
    value = row.get("id" if key == "labels" else "jid")
    if not valid_id(value):
        return False
    if key == "labels":
        return re.fullmatch(r"[a-zA-Z0-9_-]{1,64}", value) is not None
    if key == "channels":
        return re.fullmatch(r"[1-9][0-9]{0,19}@newsletter", value) is not None and int(value.split("@")[0]) < 2**64
    if key in ("groups", "communities"):
        return valid_group(value)
    return individual(value) is not None or key == "chats" and valid_group(value)


def read_history(port, token, path, pages, sender, temporary, control, previous):
    start = utc()
    seen = set()
    received = set()
    found = other = previous_seen = False
    cursor = ""
    for page in range(1, pages + 1):
        code, body = get(port, token, path + ("?cursor=" + cursor if cursor else ""))
        items = body.get("items") if isinstance(body, dict) else None
        valid = isinstance(items, list) and len(items) <= 50 and all(
            isinstance(item, dict) and valid_id(item.get("id")) and isinstance(item.get("from"), str)
            and individual(item["from"]) for item in items)
        if not valid:
            break
        for item in items:
            same = individual(item["from"]) == sender
            if item["id"] == temporary:
                found |= same
                other |= not same
            if item["id"] == previous:
                previous_seen = True
            if (item["id"] in (control, previous) and same and item.get("from_me", False) is False
                    and isinstance(item.get("text"), str) and item["text"].strip()):
                received.add(item["id"])
        cursor = body.get("next_cursor", "")
        if "next_cursor" not in body:
            break
        valid = (isinstance(cursor, str) and re.fullmatch(r"[a-zA-Z0-9_-]{1,4096}", cursor) is not None
                 and cursor not in seen and bool(items))
        if not valid:
            break
        seen.add(cursor)
    common = {"http": code, "inicio_utc": start, "fim_utc": utc(), "formato": valid,
              "paginas": page, "mais_paginas": bool(cursor)}
    checks = {}
    passed = valid
    if temporary:
        checks["temporaria"] = dict(common, encontrado=found, controle_encontrado=control in received,
                                   inconclusiva=not found and (not valid or bool(cursor) or other or control not in received))
        passed &= not (found or checks["temporaria"]["inconclusiva"])
    if previous:
        checks["anterior"] = dict(common, encontrado=previous in received,
                                  inconclusiva=not valid or previous not in received and (previous_seen or bool(cursor)))
        passed &= previous in received
    return checks, passed


def observe(env):
    token, a, b = (env.get(k, "") for k in REQUIRED)
    addr = re.fullmatch(r"127\.0\.0\.1:([0-9]{1,5})", env.get("ZYLPHER_ADDR", "127.0.0.1:7360"))
    group = env.get("ZYLPHER_PROVA_GRUPO", "")
    author = env.get("ZYLPHER_PROVA_AUTOR", "")
    status_author = env.get("ZYLPHER_PROVA_AUTOR_STATUS", "")
    chat = env.get("ZYLPHER_PROVA_CONVERSA", "")
    control = env.get("ZYLPHER_PROVA_CONTROLE", "")
    status = env.get("ZYLPHER_PROVA_STATUS", "")
    temporary = env.get("ZYLPHER_PROVA_TEMPORARIA", "")
    previous = env.get("ZYLPHER_PROVA_ANTERIOR", "")
    pages = env.get("ZYLPHER_PROVA_PAGINAS", "1")
    unread = env.get("ZYLPHER_PROVA_NAO_LIDAS_B", "")
    admins = env.get("ZYLPHER_PROVA_SO_ADM", "")
    conversation = individual(chat)
    if (not addr or not 0 < int(addr[1]) <= 65535 or not re.fullmatch(r"[!-~]{1,4096}", token)
            or a == b or not all(re.fullmatch(r"[a-zA-Z0-9_-]{1,64}", name) for name in (a, b))
            or group and not valid_group(group)
            or status_author and not status
            or status and not individual(status_author or author)
            or author and (not (temporary or previous or status) or not individual(author))
            or not re.fullmatch(r"[1-9]|10", pages) or pages != "1" and not (temporary or previous)
            or admins and (not group or admins not in ("0", "1"))
            or unread and not re.fullmatch(r"0|[1-9][0-9]{0,9}", unread)
            or (temporary or previous) and not author
            or (temporary or previous or unread) and not conversation
            or chat and not (temporary or previous or unread)
            or bool(temporary) != bool(control) or control and control == temporary
            or previous and previous in (control, temporary)
            or any(value and not valid_id(value) for value in (status, temporary, control, previous))):
        return {"erro": "configuracao_invalida", "rede": False}, False

    port = int(addr[1])
    report = {"modo": "leitura", "inicio_utc": utc(), "aceite_manual": "pendente"}
    code, health = get(port, token, "/health")
    report["saude"] = code == 200 and isinstance(health, dict) and health.get("status") == "ok"
    if not report["saude"]:
        return report, False
    ok = True
    for label, name in (("B", b), ("A", a)):
        root = SESSION.format(name=name)
        code, session = get(port, token, root)
        active = (isinstance(session, dict) and session.get("name") == name and session.get("status") == "WORKING"
                  and all(isinstance(session.get(key), str) and session[key] for key in ("created_at", "updated_at")))
        data = report[label] = {"http": code, "conectada": active}
        if not active:
            ok = False
            continue
        if label == "B" and status:
            start = utc()
            code, items = get(port, token, root + "/statuses")
            valid = isinstance(items, list) and all(isinstance(item, dict) and
                    valid_id(item.get("id")) and isinstance(item.get("from"), str)
                    and individual(item["from"]) for item in items)
            check = data["status"] = {"http": code, "inicio_utc": start, "fim_utc": utc(), "formato": valid}
            if valid:
                matches = [item for item in items if item["id"] == status]
                check["encontrado"] = any(individual(item["from"]) == individual(status_author or author)
                                          for item in matches)
                check["inconclusiva"] = bool(matches) and not check["encontrado"]
                ok &= not check["inconclusiva"]
            ok &= valid
        if label == "B" and (temporary or previous):
            checks, passed = read_history(port, token, root + f"/chats/{conversation}/messages", int(pages),
                                          individual(author), temporary, control, previous)
            data.update(checks)
            ok &= passed
        for key in CATALOGS:
            code, rows = get(port, token, root + "/" + key)
            valid = isinstance(rows, dict) if key == "privacy" else isinstance(rows, list) and all(
                valid_entry(key, row) for row in rows)
            data[key] = {"http": code, "formato": valid}
            if valid and key != "privacy":
                data[key]["total"] = len(rows)
            if label == "B" and key == "chats" and unread:
                counts = [row.get("local_unread_count") for row in rows if row["jid"] == conversation] if valid else []
                matches = len(counts) == 1 and type(counts[0]) is int and counts[0] == int(unread)
                data[key]["nao_lidas_conferem"] = matches
                ok &= matches
            ok &= valid
        if group:
            code, details = get(port, token, root + "/groups/" + group)
            valid = isinstance(details, dict) and details.get("jid") == group
            seconds = details.get("disappearing_seconds") if valid else None
            valid = valid and type(seconds) is int and 0 <= seconds < 2**32
            data["grupo"] = {"http": code, "confere": valid,
                             "prazo": str(seconds) if valid else "ausente_ou_invalido"}
            if admins:
                matches = valid and details.get("only_admins_can_send") is (admins == "1")
                data["grupo"]["envio_confere"] = matches
                ok &= matches
            ok &= valid
        _, after = get(port, token, root)
        data["vinculo_estavel"] = isinstance(after, dict) and all(
            after.get(key) == session[key] for key in ("name", "status", "created_at", "updated_at"))
        ok &= data["vinculo_estavel"]
    report["fim_utc"] = utc()
    return report, ok


def self_test():
    from http.server import BaseHTTPRequestHandler, HTTPServer
    from threading import Thread

    calls = []
    assert valid_entry("chats", {"jid": "22@g.us"}) and valid_entry("contacts", {"jid": "1001@lid"})
    assert not valid_entry("groups", {"jid": "1001@lid"}) and not valid_entry("channels", {"jid": "abc"})
    assert valid_entry("channels", {"jid": "5@newsletter"}) and not valid_entry("labels", {"id": " "})
    env = dict(zip(REQUIRED, ("teste-secreto", "origem", "destino")))
    env.update(ZYLPHER_PROVA_GRUPO="22@g.us", ZYLPHER_PROVA_AUTOR="1001:2@lid",
               ZYLPHER_PROVA_CONVERSA="1002@lid", ZYLPHER_PROVA_CONTROLE="comum",
               ZYLPHER_PROVA_TEMPORARIA="sintetica", ZYLPHER_PROVA_STATUS="reservado",
               ZYLPHER_PROVA_AUTOR_STATUS="1003@lid")

    class Fake(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def do_GET(self):
            calls.append((self.path, self.headers.get("Authorization")))
            _, *parts = self.path.split("/")
            if self.path == "/health":
                body = {"status": "ok"}
            elif len(parts) == 2:
                body = {"name": parts[1], "status": "WORKING", "created_at": "1", "updated_at": "2"}
            elif parts[-1] == "statuses":
                body = [{"from": "1003@lid", "id": "reservado", "text": "nao-exibir"}]
            elif parts[-1] == "messages?cursor=proxima":
                body = older
            elif parts[-1] == "messages":
                body = history if parts[-2] == "1002@lid" else {"items": []}
            elif parts[-1] == "chats":
                body = chats
            elif parts[-1] == "22@g.us":
                body = group
            elif parts[-1] == "labels":
                body = labels
            elif parts[-1] == "privacy":
                body = {}
            else:
                body = []
            self.send_response(200)
            self.end_headers()
            self.wfile.write(json.dumps(body).encode())

    with HTTPServer(("127.0.0.1", 0), Fake) as server:
        env["ZYLPHER_ADDR"] = "127.0.0.1:" + str(server.server_port)
        thread = Thread(target=server.serve_forever)
        thread.start()
        try:
            labels = [{"id": "demo"}]
            group = {"jid": "22@g.us", "disappearing_seconds": 0, "only_admins_can_send": False}
            chat = {"jid": "1002@lid", "local_unread_count": 0, "unread_at_sync": 8}
            chats = [chat]
            control = {"id": "comum", "from": "1001@lid", "text": "nao-exibir"}
            history = {"items": [control]}
            report, ok = observe(env)
            assert ok and report["B"]["status"]["encontrado"] and not report["B"]["temporaria"]["encontrado"]
            assert report["B"]["temporaria"]["controle_encontrado"] and report["B"]["grupo"]["prazo"] == "0"
            assert not any(value in json.dumps(report) for value in (*env.values(), "nao-exibir"))
            report, ok = observe(dict(env, ZYLPHER_PROVA_AUTOR_STATUS="1004@lid"))
            assert not ok and report["B"]["status"]["inconclusiva"]
            history = {"items": [control], "next_cursor": "proxima"}
            report, ok = observe(env)
            assert not ok and report["B"]["temporaria"]["inconclusiva"]
            probe = dict(env, ZYLPHER_PROVA_ANTERIOR="marcador-antigo", ZYLPHER_PROVA_PAGINAS="2",
                         ZYLPHER_PROVA_NAO_LIDAS_B="0", ZYLPHER_PROVA_SO_ADM="0")
            marker = dict(control, id="marcador-antigo")
            older = {"items": [marker]}
            report, ok = observe(probe)
            assert ok and report["B"]["anterior"]["encontrado"] and report["B"]["anterior"]["paginas"] == 2
            assert report["B"]["chats"]["nao_lidas_conferem"]
            assert all(report[k]["grupo"]["envio_confere"] for k in ("A", "B"))
            assert not any(value in json.dumps(report) for value in (*env.values(), marker["id"], "proxima", "nao-exibir"))
            standalone = {k: env[k] for k in (*REQUIRED, "ZYLPHER_ADDR", "ZYLPHER_PROVA_CONVERSA")}
            assert observe(dict(standalone, ZYLPHER_PROVA_NAO_LIDAS_B="0"))[1]
            assert observe(dict(standalone, ZYLPHER_PROVA_AUTOR="1001@lid",
                                ZYLPHER_PROVA_ANTERIOR=marker["id"], ZYLPHER_PROVA_PAGINAS="2"))[1]
            assert not observe(dict(probe, ZYLPHER_PROVA_PAGINAS="1"))[1]
            for cursor in ("proxima", "privado&search=vazar", None):
                older = {"items": [marker], "next_cursor": cursor}
                assert not observe(probe)[1]
            for item in (dict(marker, from_me=True), {**marker, "from": "1004@lid"}, dict(marker, text="")):
                older = {"items": [item]}
                report, ok = observe(probe)
                assert not ok and report["B"]["anterior"]["inconclusiva"]
            older = {"items": []}
            report, ok = observe(probe)
            assert not ok and not report["B"]["anterior"]["inconclusiva"]
            older = {"items": [marker, dict(control, id="sintetica")]}
            report, ok = observe(probe)
            assert not ok and report["B"]["temporaria"]["encontrado"]
            older = {"items": [marker]}
            for chats in ([], [chat, chat], [{"jid": "1002@lid", "unread_at_sync": 0}],
                          [dict(chat, local_unread_count=False)], [dict(chat, local_unread_count=1)]):
                assert not observe(probe)[1]
            chats = [chat]
            for flag in (True, 0, None):
                group["only_admins_can_send"] = flag
                assert not observe(probe)[1]
            group["only_admins_can_send"] = True
            assert observe(dict(probe, ZYLPHER_PROVA_SO_ADM="1"))[1]
            group["only_admins_can_send"] = False
            assert observe(probe)[1]
            history = {"items": [{"from": "1001@lid", "id": "sintetica"}]}
            report, ok = observe(env)
            assert not ok and report["B"]["temporaria"]["encontrado"] and not report["B"]["temporaria"]["inconclusiva"]
            for items in ([], [dict(control, from_me=True)], [{**control, "from": "1004@lid"}],
                          [control, {"from": "1004@lid", "id": "sintetica"}]):
                history = {"items": items}
                report, ok = observe(env)
                assert not ok and report["B"]["temporaria"]["inconclusiva"]
            history = {"items": [control]}
            group.pop("disappearing_seconds")
            assert not observe(env)[1]
            for value in (False, -1, "0"):
                group["disappearing_seconds"] = value
                assert not observe(env)[1]
            group["disappearing_seconds"] = 86400
            labels = [{"id": ""}]
            assert not observe(env)[1]
            assert all(auth == "Bearer teste-secreto" and "/qr" not in path for path, auth in calls)
            count = len(calls)
            assert not observe(dict(env, ZYLPHER_ADDR="example.invalid:80"))[1]
            for key, value in (("PAGINAS", "0"), ("PAGINAS", "11"), ("SO_ADM", "sim"), ("GRUPO", ""),
                               ("NAO_LIDAS_B", "-1"), ("ANTERIOR", "comum"), ("ANTERIOR", "sintetica")):
                assert not observe({**probe, "ZYLPHER_PROVA_" + key: value})[1] and len(calls) == count
            for key, value in (("A", "../qr"), ("AUTOR", "1001:65536@lid"), ("GRUPO", "0@g.us"),
                               ("CONTROLE", ""), ("CONTROLE", "sintetica"), ("CONVERSA", "22@g.us")):
                assert not observe({**env, "ZYLPHER_PROVA_" + key: value})[1] and len(calls) == count
        finally:
            server.shutdown()
            thread.join()
    return {"modo": "autoteste", "leituras_simuladas": count}, True


def main(args):
    if args == []:
        return plan()
    if args == ["--ler"]:
        return observe(os.environ)
    if args == ["--autoteste"] and __debug__:
        return self_test()
    return {"uso": "prova_aparelhos.py [--autoteste | --ler]"}, False


if __name__ == "__main__":
    try:
        result, success = main(sys.argv[1:])
    except (Exception, KeyboardInterrupt):
        result, success = {"erro": "prova_interrompida_ou_invalida"}, False
    print(json.dumps(result, ensure_ascii=True, indent=2))
    sys.exit(0 if success else 1)
