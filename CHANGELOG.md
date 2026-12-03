# Changelog do Zylpher

## Em desenvolvimento

### Alterações incompatíveis

- A API HTTP agora usa `127.0.0.1:7360` como endereço padrão. Atualize
  clientes e serviços que dependiam da porta `8080`. O endereço
  continua configurável por `ZYLPHER_ADDR`.
- O receptor de webhooks agora escuta em `127.0.0.1:7361`. Instalações
  que apontavam para o receptor na porta `18441` precisam atualizar
  `ZYLPHER_WEBHOOK_URL` para `http://127.0.0.1:7361/webhook`.
