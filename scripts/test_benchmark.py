"""Execute com python scripts/test_benchmark.py."""

from benchmark import response_signature, percentile


groups = (
    ("zylpher", b'[{"jid":"123@g.us","name":"Teste"}]'),
    ("waha-gows", b'[{"JID":"123@g.us","Name":"Teste"}]'),
    ("evolution-baileys", b'[{"id":"123@g.us","subject":"Teste"}]'),
)
for engine, body in groups:
    assert response_signature(b"[]", "sessions", engine) == ()
    paired = (b'[{"name":"default","connectionStatus":"open"}]' if engine == "evolution-baileys"
              else b'[{"name":"default","status":"WORKING"}]')
    assert response_signature(paired, "sessions", engine, "default") == ("default",)
    status = (b'{"instance":{"instanceName":"default","state":"open"}}' if engine == "evolution-baileys"
              else b'{"name":"default","status":"WORKING"}')
    assert response_signature(status, "session-status", engine, "default") == ("default",)
    assert response_signature(body, "groups", engine) == (("123@g.us", "Teste"),)

for body, workload in (
        (b"{}", "sessions"), (b"[{}]", "sessions"), (b"[]", "groups"),
        (b'{"name":"default","status":"STOPPED"}', "session-status"),
        (b'{"name":"other","status":"WORKING"}', "session-status"),
):
    try:
        response_signature(body, workload, "zylpher", "default" if workload == "session-status" else None)
    except RuntimeError:
        pass
    else:
        raise AssertionError("resposta fora do cenário de medição foi aceita")

assert [percentile(range(1, 101), p) for p in (50, 95, 99)] == [50, 95, 99]
