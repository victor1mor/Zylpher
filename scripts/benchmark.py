"""Meça consultas autenticadas em instâncias de teste."""

import argparse
import http.client
import json
import math
import os
import platform
import time
from datetime import datetime, timezone
from urllib.parse import quote, urlsplit


AUTH = {
    "zylpher": ("ZYLPHER_API_KEY", "Authorization"),
    "waha-gows": ("WAHA_API_KEY", "X-Api-Key"),
    "evolution-baileys": ("EVOLUTION_API_KEY", "apikey"),
}
ROUTES = {
    "sessions": {
        "zylpher": "/sessions",
        "waha-gows": "/api/sessions?all=true",
        "evolution-baileys": "/instance/fetchInstances",
    },
    "session-status": {
        "zylpher": "/sessions/{session}",
        "waha-gows": "/api/sessions/{session}",
        "evolution-baileys": "/instance/connectionState/{session}",
    },
    "groups": {
        "zylpher": "/sessions/{session}/groups",
        "waha-gows": "/api/{session}/groups?exclude=participants",
        "evolution-baileys": "/group/fetchAllGroups/{session}?getParticipants=false",
    },
}
GROUP_FIELDS = {
    "zylpher": ("jid", "name"),
    "waha-gows": ("JID", "Name"),
    "evolution-baileys": ("id", "subject"),
}


def response_signature(body, workload, engine, paired_session=None):
    data = json.loads(body)
    if workload == "session-status":
        if engine == "evolution-baileys":
            actual = data["instance"]["instanceName"], data["instance"]["state"]
            expected = paired_session, "open"
        else:
            actual = data["name"], data["status"]
            expected = paired_session, "WORKING"
        if actual != expected:
            raise RuntimeError("a consulta precisa retornar a sessão de teste ativa")
        return (paired_session,)

    if not isinstance(data, list):
        raise RuntimeError("a resposta não é uma lista JSON")
    if workload == "sessions":
        if paired_session is not None:
            state_field, ready = ("connectionStatus", "open") if engine == "evolution-baileys" else ("status", "WORKING")
            if (len(data) != 1 or not isinstance(data[0], dict)
                    or data[0].get("name") != paired_session or data[0].get(state_field) != ready):
                raise RuntimeError("a listagem precisa conter a sessão de teste pareada e ativa")
            return (paired_session,)
        if data:
            raise RuntimeError("a listagem de sessões requer uma instância vazia")
        return ()

    id_field, name_field = GROUP_FIELDS[engine]
    groups = {}
    for item in data:
        group_id, name = item[id_field], item[name_field]
        if not isinstance(group_id, str) or not group_id.endswith("@g.us") or not isinstance(name, str):
            raise RuntimeError("a resposta contém um grupo sem JID ou nome válido")
        if group_id in groups:
            raise RuntimeError("a listagem contém um JID duplicado")
        groups[group_id] = name
    if not groups:
        raise RuntimeError("a listagem de grupos requer ao menos um grupo de teste")
    return tuple(sorted(groups.items()))


def measure(connection, route, headers, workload, engine, paired_session):
    start = time.perf_counter_ns()
    connection.request("GET", route, headers=headers)
    response = connection.getresponse()
    body = response.read()
    elapsed_ms = (time.perf_counter_ns() - start) / 1_000_000
    if response.status != 200:
        raise RuntimeError(f"HTTP {response.status}; a medição foi interrompida")
    return elapsed_ms, len(body), response_signature(body, workload, engine, paired_session)


def percentile(ordered, percent):
    return ordered[math.ceil(len(ordered) * percent / 100) - 1]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("workload", choices=ROUTES)
    parser.add_argument("--target", action="append", nargs=3, required=True,
                        metavar=("MOTOR", "URL", "VERSAO"))
    parser.add_argument("--session", default="default", help="nome da sessão de teste nas três instâncias")
    parser.add_argument("--paired", action="store_true", help="medir sessions com uma sessão de teste pareada")
    args = parser.parse_args()
    if args.paired and args.workload != "sessions":
        parser.error("--paired é uma opção da listagem de sessões")
    paired_session = args.session if args.paired or args.workload == "session-status" else None

    targets = {}
    common_origin = None
    for engine, url, version in args.target:
        if engine not in AUTH or engine in targets or not version.strip() or version.lower() == "latest":
            parser.error("use um alvo por motor (zylpher, waha-gows ou evolution-baileys) com versão fixa")
        try:
            origin = urlsplit(url)
            port = origin.port
        except ValueError:
            parser.error("URL de origem inválida")
        if (origin.scheme not in ("http", "https") or not origin.hostname
                or origin.username is not None or origin.path not in ("", "/")
                or origin.query or origin.fragment):
            parser.error("use a URL de origem HTTP(S), sem credenciais ou caminho")
        host = origin.scheme, origin.hostname
        if common_origin is not None and host != common_origin:
            parser.error("use o mesmo host e protocolo para todos os motores")
        common_origin = host
        key_env, header = AUTH[engine]
        key = os.environ.get(key_env)
        if not key:
            parser.error(f"defina {key_env} no ambiente")
        headers = {header: f"Bearer {key}" if engine == "zylpher" else key, "Accept": "application/json"}
        targets[engine] = origin, port, version, headers
    if len(targets) not in (1, len(AUTH)):
        parser.error("informe um motor para uma linha de base ou os três para o comparativo")

    rounds = 3
    warmup, samples, pause = (2, 10, 1) if args.workload == "groups" else (30, 300, 0)
    readings = {engine: [] for engine in targets}
    expected = None
    order = list(targets)
    started_at = datetime.now(timezone.utc).isoformat(timespec="seconds")
    for run in range(rounds):
        for engine in order[run:] + order[:run]:
            origin, port, _, headers = targets[engine]
            route = ROUTES[args.workload][engine].format(session=quote(args.session, safe=""))
            connect = http.client.HTTPConnection if origin.scheme == "http" else http.client.HTTPSConnection
            connection = connect(origin.hostname, port, timeout=20)
            try:
                for sample in range(warmup + samples):
                    elapsed, size, signature = measure(connection, route, headers, args.workload, engine, paired_session)
                    if expected is None:
                        expected = signature
                    if signature != expected:
                        raise RuntimeError("o resultado do cenário mudou ou difere entre os motores")
                    if sample >= warmup:
                        readings[engine].append((elapsed, size))
                    if pause:
                        time.sleep(pause)
            except RuntimeError as error:
                parser.exit(1, f"{engine}: {error}\n")
            except (KeyError, TypeError, ValueError, OSError, http.client.HTTPException) as error:
                parser.exit(1, f"{engine}: resposta inválida ou falha de transporte ({type(error).__name__})\n")
            finally:
                connection.close()

    results = {}
    for engine, measurements in readings.items():
        times = sorted(elapsed for elapsed, _ in measurements)
        sizes = sorted(size for _, size in measurements)
        results[engine] = {
            "versao": targets[engine][2],
            "amostras": len(times),
            **{f"p{p}_ms": round(percentile(times, p), 4) for p in (50, 95, 99)},
            "corpo_p50_bytes": percentile(sizes, 50),
        }
    print(json.dumps({
        "tipo": "linha_de_base" if len(targets) == 1 else "comparativo",
        "inicio_utc": started_at,
        "sistema_do_cliente": platform.platform(),
        "operacao": args.workload,
        **({"estado_sessoes": "pareada"} if paired_session is not None else {}),
        "itens_por_resposta": len(expected),
        "rodadas": rounds,
        "primeira_rodada": order,
        "aquecimento_por_rodada": warmup,
        "pausa_entre_requisicoes_s": pause,
        "resultados": results,
    }, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
