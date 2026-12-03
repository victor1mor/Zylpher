# Status do Zylpher

Atualizado em 2026-12-03.

## Portas

O Zylpher usa o bloco `7360–7369` do Panteão.

| Serviço | Endereço padrão | Configuração |
| --- | --- | --- |
| API HTTP | `127.0.0.1:7360` | `ZYLPHER_ADDR` |
| Receptor local de webhooks | `127.0.0.1:7361` | Bind fixo. O motor aponta para o receptor com `ZYLPHER_WEBHOOK_URL`. |

As portas `7362–7369` ficam reservadas para o Zylpher.

Na prova local, `/health` retornou HTTP 200 na porta `7360` e `/ready`
retornou HTTP 204 na porta `7361`, com os binds padrão. O motor também
respondeu em uma porta alternativa definida por `ZYLPHER_ADDR`.
`go test ./...` passou.
