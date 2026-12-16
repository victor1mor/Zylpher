# Changelog do Zylpher

## v1.3.0 — 16/12/2026

### Alterações incompatíveis

- A API HTTP agora usa `127.0.0.1:7360` como endereço padrão. Atualize
  clientes e serviços que dependiam da porta `8080`. O endereço
  continua configurável por `ZYLPHER_ADDR`.
- O receptor de webhooks agora escuta em `127.0.0.1:7361`. Instalações
  que apontavam para o receptor na porta `18441` precisam atualizar
  `ZYLPHER_WEBHOOK_URL` para `http://127.0.0.1:7361/webhook`.
- Enviar para um número sem conta no WhatsApp agora retorna
  `422 recipient_not_on_whatsapp`, e não mais `500 internal_error`. Vale
  para texto, mídia, álbum, localização, contato, enquete, voto, Status e
  mensagens temporárias. O caso comum é um celular brasileiro cadastrado
  sem o nono dígito e chamado com ele: tente o número sem o `9`.

### Correções

- Toda resposta `5xx` agora gera uma linha no log, com método, rota,
  sessão, código e a causa do erro. Números de telefone e JIDs aparecem
  só com os quatro últimos dígitos. Antes, um `500` não deixava rastro com
  `ZYLPHER_LOG_LEVEL=info`.
