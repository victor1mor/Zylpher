# Status do Zylpher

Atualizado em 2026-12-30.

A [v1.4.0](https://github.com/victor1mor/Zylpher/releases/tag/v1.4.0) inclui 100 operações autenticadas, painel pelo navegador e integrações opcionais. Veja as [provas e pendências](docs/entrega-local.md) e o [roadmap](ROADMAP.md).

## Portas

O Zylpher usa o bloco `7360–7369` do Panteão.

| Serviço | Endereço padrão | Configuração |
| --- | --- | --- |
| API HTTP | `127.0.0.1:7360` | `ZYLPHER_ADDR` |
| Receptor local de webhooks | `127.0.0.1:7361` | Bind fixo. O motor aponta para o receptor com `ZYLPHER_WEBHOOK_URL`. |
| [Painel Aurea](docs/painel.md) | `127.0.0.1:7362` | Serviço opcional iniciado separadamente com Node.js 24. |

As portas `7363–7369` ficam reservadas para o Zylpher.

Na prova local, `/health` retornou HTTP 200 na porta `7360` e `/ready`
retornou HTTP 204 na porta `7361`, com os binds padrão. O motor também
respondeu em uma porta alternativa definida por `ZYLPHER_ADDR`.
`go test ./...` passou.
