# Zylpher - Plano de continuidade

Este arquivo e a fonte de verdade para continuar o projeto em novas sessoes.
Atualize os checkboxes e o checkpoint somente depois de uma implementacao
validada.

- Repositorio: `https://github.com/victor1mor/Zylpher`
- Branch principal: `main`
- Atualizado em: `2026-12-30`
- **[Zylpher v1.5.0](https://github.com/victor1mor/Zylpher/releases/tag/v1.5.0).** A API cresce de 100 para 106 operações. Confira o [inventário](docs/cobertura.md), o [cliente](client/client.gen.go), a [validação](docs/provas/validacao-local.md) e o [painel](docs/painel.md).
- **Entregas.** A confirmação recebida durante o encerramento normal é gravada antes de liberar a fila. O [ensaio de interrupção](docs/provas/infra-destinos.md) separa falha de transporte de chegada à aplicação. A fila do catálogo conserva 32 ms e sincronização completa. Os [picos de gravação](docs/desempenho.md#duração-das-gravações-e-sincronização-do-disco-na-v150) se repetiram sob carga.
- **Próximas provas.** O suporte encerrou o chamado do erro 130497 sem orientação técnica. A [Cloud](docs/provas/cloud.md) exige remetente habilitado e confirmação no aparelho. Os itens 7 e 8 exigem o painel e as integrações em contas de teste. Nos itens 9 e 10 faltam SQS e S3 na AWS. Confira os [19 critérios de paridade](docs/provas/aparelhos.md#conferência-por-linha).
- **Versão anterior.** A [v1.4.0](https://github.com/victor1mor/Zylpher/releases/tag/v1.4.0) inclui as 47 operações anteriores e outras 53. Veja a [entrega integrada](docs/entrega-local.md).

## Inicio de toda nova sessao

```powershell
git status -sb
git log -1 --oneline
go test ./...
```

Depois:

1. Ler `AGENTS.md`, `README.md` e este arquivo.
2. Confirmar o estado real antes de confiar neste checkpoint.
3. Escolher apenas o primeiro item pendente da fase atual.
4. Explicar evidencia, correcao minima e riscos.
5. Aguardar `PODE IMPLEMENTAR`.
6. Implementar, validar e atualizar este arquivo.

## Objetivo final

Entregar um motor local e auto-hospedado em Go que permita:

- criar varias sessoes WhatsApp independentes;
- autenticar cada sessao por QR code;
- preservar credenciais entre reinicios;
- enviar e receber mensagens de texto reais;
- integrar agentes de IA por API HTTP e webhooks;
- executar continuamente no Debian 13;
- operar sem SaaS intermediario, bridge Node ou navegador automatizado.

O WhatsApp continua sendo uma rede externa. "Local" significa que API,
credenciais, estado e integracoes do Zylpher ficam sob controle do usuario.

## Fora do escopo inicial

- dashboard web;
- compatibilidade completa com WAHA;
- Puppeteer, webjs, wpp ou bridge Node;
- Redis, MongoDB, PostgreSQL ou filas obrigatorias;
- chamadas, stories e administracao de grupos (midia entrou na Fase 9);
- arquitetura de plugins ou varios engines antes de existir necessidade real;
- Docker antes de a instalacao nativa no Debian estar validada.

## Estado confirmado

- [x] Modulo Go inicial sem dependencias externas.
- [x] Servidor HTTP com `net/http`.
- [x] Configuracao por variaveis de ambiente.
- [x] Logs estruturados com `log/slog`.
- [x] Criacao, listagem, inicio e parada de sessoes.
- [x] Persistencia atomica dos metadados em `data/sessions.json`.
- [x] Endpoint de texto e webhook `message.sent`.
- [x] Testes de API, config, engine fake, sessao, storage e webhook.
- [x] Repositorio Git com branch `main` publicada.
- [x] Conexao real com WhatsApp.
- [x] QR code e credenciais reais.
- [x] Envio e recebimento reais.
- [x] Operacao validada no Debian 13.

Baseline funcional confirmado: `cmd/zylpher/main.go` usa `engine.NewWhatsApp()`
para ciclo de vida, envio e recebimento reais.

## Contratos que devem permanecer estaveis

Rotas atuais:

| Metodo | Rota |
| --- | --- |
| `GET` | `/health` |
| `GET` | `/sessions` |
| `GET` | `/sessions/{name}` |
| `DELETE` | `/sessions/{name}` |
| `GET` | `/sessions/{name}/qr` |
| `POST` | `/sessions` |
| `POST` | `/sessions/{name}/start` |
| `POST` | `/sessions/{name}/stop` |
| `POST` | `/sessions/{name}/logout` |
| `GET` | `/sessions/{name}/contacts` |
| `POST` | `/sessions/{name}/numbers/check` |
| `GET` | `/sessions/{name}/chats` |
| `GET` | `/sessions/{name}/groups` |
| `POST` | `/sessions/{name}/groups` |
| `GET` | `/sessions/{name}/groups/{jid}` |
| `POST` | `/sessions/{name}/messages/text` |
| `POST` | `/sessions/{name}/messages/media` |
| `GET` | `/sessions/{name}/media/{id}` |
| `DELETE` | `/sessions/{name}/media/{id}` |

Estados atuais: `STOPPED`, `STARTING`, `WORKING` e `FAILED`.

O destino `to` de texto e midia aceita telefone ou o `payload.from` de
`message.received` na mesma sessao para contatos com JID
`@s.whatsapp.net` ou `@lid`. O envio usa o JID do contato ao receber
um endereco que inclui o dispositivo. Também aceita o JID `@g.us` de um
grupo de que a sessão participa, listado em `GET /sessions/{name}/groups`.

Regras:

- mudancas incompativeis exigem autorizacao explicita;
- segredos e credenciais nunca entram em respostas HTTP, logs ou Git;
- o engine fake permanece apenas para testes depois da integracao real;
- handlers nao devem conhecer detalhes do protocolo WhatsApp;
- cada sessao deve isolar cliente, credenciais, estado e falhas.

## Definicao de pronto para uso pessoal

- [x] Parear uma conta de teste por QR code.
- [x] Enviar texto real para um numero autorizado.
- [x] Receber texto real e entregar webhook padronizado.
- [x] Reiniciar o processo sem exigir novo QR code.
- [x] Executar duas sessoes simultaneas sem misturar dados.
- [x] Recuperar conexoes apos perda de rede.
- [x] Proteger a API e assinar webhooks.
- [x] Executar como servico no Debian 13 e voltar apos reboot.
- [x] Passar testes, race detector e teste manual ponta a ponta.
- [x] Documentar instalacao, backup, restauracao e limites conhecidos.

## Fase 0 - Fundacao local

Status: **concluida**.

- [x] Criar modulo, dominio, config, logging e servidor HTTP.
- [x] Criar session manager e persistencia local.
- [x] Criar engine fake e envio de texto simulado.
- [x] Criar webhook HTTP simples.
- [x] Cobrir o comportamento atual com testes.
- [x] Criar README, `.gitignore` e baseline Git.

Criterio de aceite cumprido: `go test ./...` e `go build ./cmd/zylpher`
passam sem dependencia externa.

## Fase 1 - Escolha e prova do motor WhatsApp

Objetivo: provar o menor cliente Go nativo capaz de sustentar o v1 antes de
acopla-lo a API.

### Ciclo 1.1 - Decisao tecnica

- [x] Avaliar primeiro um cliente Go nativo mantido para WhatsApp Multi-Device.
- [x] Confirmar suporte a QR, envio de texto, eventos, persistencia de aparelho,
  varias contas e execucao no Windows e Debian.
- [x] Verificar licenca, atividade de manutencao e arvore de dependencias.
- [x] Comparar o candidato com a opcao de nao integrar ainda.
- [x] Registrar neste arquivo a decisao e a versao escolhida.

Primeiro candidato investigado: `whatsmeow`. Nao implementar o protocolo
WhatsApp do zero.

Decisao em 2026-07-10: aprovado para a prova isolada o `whatsmeow`
`v0.0.0-20260709092057-73fe7355f59f` (MPL-2.0, sem release versionada). A
documentacao confirma QR, envio, eventos, persistencia de aparelho e varias
sessoes; a arvore completa compilou para `windows/amd64` e `linux/amd64`. A
versao exige Go 1.25 e adiciona dez dependencias diretas; por isso o requisito
minimo do Zylpher passa a ser Go 1.25. A dependencia entra somente no ciclo
1.2, junto da prova com uma conta dedicada.

### Ciclo 1.2 - Prova isolada

- [x] Adicionar somente as dependencias aprovadas.
- [x] Conectar uma conta autorizada e exibir o QR no terminal.
- [x] Confirmar evento de conexao e desconexao.
- [x] Persistir credenciais fora do Git e reconectar sem novo QR.
- [x] Provar compilacao no Windows e no Debian 13.
- [x] Documentar comandos e resultado no checkpoint.

Status: **concluida em 2026-07-10**.

Criterio de aceite cumprido: a conta pareou pelo QR no probe, desconectou por
`Ctrl+C` e reconectou com `data/whatsapp.db`, sem alterar os endpoints publicos.
Validacao manual feita com uma conta pessoal autorizada; nenhuma mensagem foi
enviada ou recebida nesta fase.

## Fase 2 - Pareamento e ciclo de vida real

Objetivo: substituir o comportamento falso de start/stop por conexao real.

Status: **concluida em 2026-07-10**.

### Ciclo 2.1 - Contrato minimo do engine

- [x] Estender o contrato existente apenas com operacoes necessarias de
  conectar, desconectar e observar estado.
- [x] Manter a implementacao fake para testes.
- [x] Criar a implementacao real sem expor tipos da biblioteca fora de
  `internal/engine`.

Status: **concluida em 2026-07-10**. `engine.WhatsApp` encapsula cliente,
SQLite, pareamento e ciclo de vida; a API continua usando `engine.NewFake()`
ate o ciclo 2.2.

### Ciclo 2.2 - Estados da sessao

- [x] Fazer `start` transicionar `STOPPED -> STARTING -> WORKING`.
- [x] Fazer falhas transicionarem para `FAILED` com erro seguro para log.
- [x] Fazer `stop` desconectar e transicionar para `STOPPED`.
- [x] Impedir dois starts concorrentes da mesma sessao.

Status: **concluida em 2026-07-10**. Validacao manual local: a API criou a
sessao `default`, retornou `WORKING` no start real e `STOPPED` apos stop, sem
enviar mensagem. Falhas externas retornam erro generico pela API e nao gravam
detalhes de credenciais.

### Ciclo 2.3 - QR e consulta individual

- [x] Adicionar `GET /sessions/{name}`.
- [x] Adicionar `GET /sessions/{name}/qr` para consultar o QR atual.
- [x] Retornar inicialmente o payload textual do QR.
- [x] Manter sem PNG: nenhum consumidor provou precisar dele.
- [x] Expirar e remover o QR da memoria depois do pareamento.

Status: **concluida em 2026-07-10**. Validacao manual local: a sessao de
teste retornou `STARTING`, disponibilizou o QR pela rota, pareou, passou a
`WORKING`, removeu o QR (`404`) e reconectou depois de reiniciar a API sem
novo QR.

Criterio de aceite cumprido: criar sessao, iniciar, ler QR, parear, consultar
`WORKING`, parar e iniciar novamente sem perder credenciais.

## Fase 3 - Envio real de texto

Objetivo: preservar o endpoint atual e trocar apenas a implementacao interna.

Status: **concluida em 2026-07-10**.

- [x] Normalizar e validar telefone no limite da API.
- [x] Converter telefone para identificador WhatsApp dentro do engine.
- [x] Enviar texto usando a sessao indicada.
- [x] Retornar ID, sessao, destino, status e horario reais quando disponiveis.
- [x] Mapear sessao desconectada, destino invalido, timeout e falha remota para
  erros HTTP consistentes.
- [x] Disparar `message.sent` somente depois de aceite pelo cliente WhatsApp.
- [x] Testar o contrato com fake e realizar um teste manual com conta dedicada.

Criterio de aceite da fase: uma chamada ao endpoint existente entrega uma
mensagem real e uma falha nunca retorna um falso `sent`.

Status local em 2026-07-10: o contrato com o engine fake esta coberto pelos
testes de API; o envio manual para uma conta dedicada autorizada foi aceito
pelo WhatsApp e teve recebimento confirmado visualmente.

## Fase 4 - Recebimento e webhooks

Objetivo: permitir que as IAs recebam eventos sem conhecer o engine.

Status: **concluida em 2026-07-10**.

- [x] Converter evento recebido para um modelo proprio do dominio.
- [x] Incluir ID, sessao, remetente, destinatario, texto e timestamp.
- [x] Ignorar eventos sem texto no v1 sem falhar a sessao.
- [x] Definir e testar `message.received` e `session.status`.
- [x] Entregar os eventos pelo dispatcher existente com timeout.
- [x] Nao bloquear o loop do engine durante chamada ao webhook.
- [x] Registrar falha de entrega sem registrar conteudo sensivel.
- [x] Avaliar deduplicacao; nao adicionar sem evidencia de repeticao do mesmo ID.

Criterio de aceite da fase: uma mensagem recebida pela conta de teste gera um
unico webhook JSON com o contrato documentado.

Status local em 2026-07-10: uma mensagem enviada manualmente entre as duas
contas autorizadas gerou exatamente um webhook `message.received`, com ID,
sessao e timestamp reais. A prova tambem revelou texto em
`ExtendedTextMessage`; o conversor foi corrigido e coberto por teste. Contrato,
timeout, entrega assincrona e logs sem payload foram validados localmente.

## Fase 5 - Varias sessoes e recuperacao

Objetivo: operar continuamente sem misturar contas.

Status: **concluida em 2026-07-11**.

- [x] Manter um cliente real por sessao com acesso concorrente seguro.
- [x] Isolar credenciais e estado por nome de sessao.
- [x] Recarregar sessoes persistidas na inicializacao.
- [x] Reconectar sessoes previamente ativas com espera limitada.
- [x] Tratar logout remoto, credencial invalida e perda de rede.
- [x] Encerrar todos os clientes durante shutdown gracioso.
- [x] Provar duas sessoes simultaneas com contas de teste.
- [x] Executar `go test -race ./...` e corrigir toda corrida encontrada.

Criterio de aceite da fase: duas sessoes enviam e recebem separadamente e se
recuperam de reinicio e perda de rede.

Status local em 2026-07-10: `default` e `second` enviaram e receberam texto
nas duas direcoes sem mistura de eventos. Depois de encerrar o processo
abruptamente, ambas reconectaram em poucos segundos, sem novo QR, e repetiram
o teste bidirecional. O teste de corrida continua bloqueado neste Windows:
`CGO_ENABLED=0` e nao ha compilador C instalado; nenhum software foi instalado
apenas para contornar o ambiente.

Em 2026-07-11, a CI Linux executou `go test -race ./...` sem encontrar
corridas. No Debian 13 real, os dois sockets externos do cgroup
`zylpher.service` foram interrompidos enquanto o trafego nao-local estava
bloqueado apenas para o servico: `default` e `second` passaram a `STARTING` e
voltaram a `WORKING` depois da restauracao, sem QR e sem envio de mensagem.

## Fase 6 - Seguranca minima de operacao

Objetivo: impedir que uma API funcional vire uma porta aberta.

Status: **concluida em 2026-07-11**.

- [x] Restringir o endereço padrão ao loopback. A porta inicial em 2026-07-11 era 8080.
- [x] Exigir chave de API configurada por ambiente fora do modo de teste.
- [x] Comparar credenciais sem vazamento por timing.
- [x] Limitar tamanho de body JSON e validar nomes de sessao.
- [x] Remover telefone, mensagem, QR e segredos dos logs.
- [x] Assinar webhooks com HMAC e validar o contrato em teste.
- [x] Proteger arquivos de credenciais com permissoes restritas.
- [x] Usar TLS em proxy reverso se houver acesso remoto; nao criar TLS proprio.
- [x] Adicionar rate limit apenas se a API for exposta alem de localhost.

Criterio de aceite da fase: chamadas sem chave falham, webhooks podem ser
verificados e nenhum segredo aparece em Git, resposta ou log.

Criterio cumprido localmente: todas as rotas exigem Bearer, a chave e
comparada por hashes em tempo constante, webhooks usam HMAC-SHA256, inputs e
arquivos tem limites seguros e os logs nao recebem payloads ou URLs sensiveis.
TLS e rate limit ficam no proxy somente quando existir exposicao remota.

## Fase 7 - Debian 13

Objetivo: executar como servico nativo e recuperavel.

Status: **concluida em 2026-07-14**.

- [x] Compilar e testar no Debian 13 com a versao Go definida no `go.mod`.
- [x] Criar usuario de sistema sem login para o Zylpher.
- [x] Usar diretorio de dados persistente com permissao restrita.
- [x] Guardar configuracao e segredos em arquivo de ambiente fora do repo.
- [x] Criar unidade `systemd` com restart em falha e shutdown gracioso.
- [x] Validar start, stop, restart, reboot e perda temporaria de rede.
- [x] Documentar backup e restauracao de metadados e credenciais.
- [x] Documentar firewall e proxy apenas para o modo de acesso escolhido.

Criterio de aceite da fase: depois de reboot, o servico inicia, recupera as
sessoes autorizadas e passa em `/health` sem novo pareamento.

Status final em 2026-07-14: a CI dentro de `debian:13` passou formatacao, vet,
testes, race detector, build, permissoes POSIX e `systemd-analyze verify`. No
host Debian 13 real, o servico habilitado iniciou 48 segundos apos o boot, sem
restart, respondeu ao `/health`, recuperou `default` e `second` como `WORKING`
e manteve os dois QR codes ausentes. Start, stop, restart e perda temporaria de
rede ja haviam sido validados.

## Fase 8 - Validacao final e publicacao gratuita

Objetivo: publicar uma primeira versao honesta, reproduzivel e utilizavel.

Status: **validacao tecnica concluida para uso pessoal; tag e publicacao
adiadas por decisao do Victor em 2026-07-14**.

- [x] Executar `gofmt -l .`, `go vet ./...`, `go test ./...` e
  `go test -race ./...`.
- [x] Executar roteiro ponta a ponta com conta dedicada.
- [x] Atualizar README com instalacao, API, seguranca e limites reais.
- [x] Escolher e adicionar uma licenca open source explicita.
- [x] Adicionar CI minima para build e testes somente quando o fluxo local passar.
- [x] Verificar que nenhum dado, telefone, QR ou credencial entrou no historico.
- [ ] Criar tag `v0.1.0` apenas depois de todos os criterios anteriores.
- [ ] Tornar o repositorio publico somente com autorizacao do Victor.

Criterio de aceite da fase: um terceiro consegue compilar, configurar, parear
uma conta de teste e reproduzir o fluxo documentado no Debian 13.

Em 2026-11-18, o roteiro do README foi reproduzido em um Debian 13.7 amd64
limpo no WSL 2, com systemd e Go 1.27.3. O clone usou um espelho local da
arvore revisada. A instalacao gerou a chave, preservou-a na segunda execucao
e passou no `/health` autenticado. A conta dedicada pareou pelo QR da API e
voltou a `WORKING` apos reiniciar o servico e a distro, sem outro QR. O
exemplo de backup GnuPG foi criptografado e conferido com dados de teste.

## Fase 9 - Midia (v1.1.0)

Status: **concluida no codigo em 2026-10-27**, com prova real de foto e voz em
2026-11-18.

- [x] Receber foto, audio (inclusive voz), video e documento; guardar em pasta
  `0700` com arquivos `0600`; webhook com `media` e `media_error`.
- [x] Buscar (`GET`) e apagar (`DELETE`) o anexo; limpeza automatica pelo prazo.
- [x] Enviar foto, audio, mensagem de voz (OGG/Opus), video e documento.
- [x] Limite de tamanho configuravel; tipos aceitos por `kind`; legenda e nome
  de arquivo validados; ID do anexo nunca sai da pasta da sessao.
- [x] Go `1.27.3` pela diretiva `toolchain` (o `1.26.4` tinha 16 falhas da
  biblioteca padrao no caminho usado); `whatsmeow` e `x/net` atualizados;
  `govulncheck`: 0 falhas no caminho do codigo.
- [x] Limitar a leitura HTTP de cada anexo e a dois downloads simultaneos no
  processo. Baixar novos anexos somente com webhook configurado.
- [x] Prova real: receber e mandar foto e voz pela conta dedicada
  seguindo o [roteiro de prova](docs/prova-midia.md).

Prova de 2026-11-18 em Windows amd64, Go 1.27.3 e `c0fa741` com os ajustes
locais de recebimento. A sessao pareou por QR e entrou em `WORKING`. A foto
JPEG (157603 bytes) e a nota Opus (6581 bytes) chegaram com webhooks HMAC
validos. Para os dois arquivos, a resposta do GET, o header e o webhook
concordaram no SHA-256. O DELETE retornou `204` e o GET seguinte, `404`.
Os dois reenvios retornaram `200` com status `sent` e webhooks assinados. No
segundo aparelho, Victor abriu a foto e reproduziu a nota de voz.

Prova de resposta `@lid` em 2026-11-18 no Windows amd64, Go 1.27.3, com
`c0fa741` e os ajustes locais. Um texto recebido gerou `message.received`
com HMAC valido e `payload.from` terminado em `@lid`. Esse mesmo valor
foi usado em `to` para responder com texto e imagem PNG na mesma sessao.
As duas chamadas voltaram `200` e `sent`, com o mesmo LID e webhooks
assinados. O destinatario confirmou o recebimento das duas respostas.

## Fase 10 - Webhooks persistentes

- [x] Enfileirar webhooks em SQLite antes de tentar a entrega, preservando
  o JSON e a assinatura sobre o corpo.
- [x] Persistir as retentativas com espera crescente de 1 segundo a
  5 minutos e recuperar as pendencias na inicializacao.
- [x] Confirmar em teste com receptor local: apos `503` e encerramento
  abrupto, o binario retomou o mesmo evento assinado. Uma URL diferente
  recebeu apenas o proprio evento. O `204` removeu a pendencia.
- [x] Expor pendencias, falhas, retentativas e idade do evento mais antigo
  no `GET /metrics` autenticado e validar com SQLite e receptor local.
- [x] Acompanhar a fila da `v1.2.0` por 20 minutos com um consumidor
  dedicado que valida HMAC, deduplica pelo hash do corpo e grava em SQLite
  antes de confirmar a entrega.

### Prova continua da fila na v1.2.0

Em 2026-11-19, o binario limpo de `81ec19b` rodou sob systemd no Debian
13.7 em WSL 2, com unidades e dados isolados. A API gerou 60 eventos
`session.status` ao parar sessoes de teste. O receptor gravou 60 eventos
unicos no SQLite e observou zero duplicatas. A janela durou 1203 segundos,
com 236 leituras autenticadas de `/metrics`.

| Momento | Pendencias | Falhas | Retentativas | Idade do mais antigo (s) |
| --- | ---: | ---: | ---: | ---: |
| Antes de reiniciar o Zylpher, com receptor parado | 3 | 17 | 14 | 61,636 |
| Apos reiniciar o Zylpher, com receptor ainda parado | 3 | 0 | 0 | 63,008 |
| Fim da observacao | 0 | 21 | 24 | 0 |

A parada controlada do receptor durou 123 segundos. O pico observado foi
de 7 pendencias e 124,37 segundos de idade. A fila drenou em 48 segundos
apos o retorno do receptor. Os contadores recomeçaram com o novo processo,
e a unidade principal manteve seu PID durante a prova.

### Prova com mensagens reais na v1.2.0

Em 2026-11-19, o binario limpo de `81ec19b` rodou em uma instancia
isolada no Windows amd64. A conta dedicada recebeu texto, foto e nota de
voz do mesmo remetente. O receptor validou o HMAC de cada tentativa e
retornou `503` uma vez por mensagem. A retentativa manteve o corpo e
foi confirmada apos a gravacao em SQLite.

| Evento `message.received` | Resultado persistido |
| --- | --- |
| Texto | Texto de prova conferido |
| Foto | JPEG de 153060 bytes, com SHA-256 igual no webhook, no header e nos bytes baixados |
| Voz | Ogg Opus de 7670 bytes, com `voice=true` e o mesmo SHA-256 nas tres fontes |

O SQLite reaberto apos encerrar os processos continha os tres eventos
e os dois anexos. Em 1417 leituras de `/metrics` durante a prova, o
pico foi de 1 pendencia e 1,805 s de idade. A fila terminou vazia, com
3 falhas controladas e 3 retentativas. A consulta da sessao ainda mostrou
`WORKING` depois do `/stop`. Os processos isolados foram encerrados.

O gerenciador passou a preservar `STOPPED` apos um `/stop` bem-sucedido,
mesmo quando o motor ainda informa `WORKING` ou entrega um evento atrasado.
O teste HTTP cobre a consulta e a listagem, confirma o estado salvo em
disco e verifica que `/start` permite novas atualizacoes do motor.

### Prova de parada e reconexão com a conta dedicada

Em 2026-11-19, o binário de `d000fa3` rodou em uma instância isolada no
Windows amd64. Com a conta pareada por QR, o `/stop` retornou HTTP 200 e
`STOPPED`. Em 16 rodadas de consulta individual e listagem ao longo
de 30,2 segundos, a sessão manteve esse estado e o mesmo `updated_at`.
O estado salvo em disco confirmou `STOPPED` e a conexão da sessão fechou.

O `/start` seguinte retornou HTTP 200, abriu uma nova conexão e restaurou
`WORKING` na API e em disco. A rota de QR retornou 404, indicando que o
pareamento existente foi reutilizado. A parada final fechou a conexão
novamente. A instância foi encerrada e o aparelho de teste foi desvinculado
da conta dedicada.

### Atualização e prova da v1.2.1 no WSL

Em 2026-11-19, a unidade `zylpher.service` instalada no Debian 13.7 em
WSL 2 foi atualizada de `7fe7f5f` para `604a68f` (`v1.2.1`). Como o
serviço estava sem destino de webhook, a prova usou um receptor local
temporário que verificou o HMAC e gravou os eventos em SQLite. A sessão
da conta dedicada usou um diretório de dados separado na mesma unidade.

O `/stop` manteve `STOPPED` em disco e em 16 rodadas de consulta e
listagem durante 30 segundos. O `/start` voltou a `WORKING` na API e
em disco sem novo QR. O receptor confirmou os webhooks `STOPPED`,
`STARTING` e `WORKING`, seguidos de `STOPPED` na parada final.

O receptor gravou 10 eventos no total, cada um recebido uma vez. Em
929 amostras da fila, o pico foi de 1 pendência e 0,047 s de idade.
A fila terminou com zero pendências, falhas e retentativas. A configuração
original foi restaurada e o receptor temporário foi encerrado. A unidade
permaneceu habilitada e o `/health` respondeu com a `v1.2.1` em execução.

### Receptor permanente da integração no WSL

Em 2026-11-19, o receptor local de `f16a2e0` foi instalado como
`zylpher-webhook-receiver.service` no Debian 13.7 em WSL 2. O emissor
permaneceu na `v1.2.1`. As duas unidades ficaram habilitadas e o destino
permanente ficou em `http://127.0.0.1:18441/webhook`. O receptor rejeitou
uma requisição sem assinatura com HTTP 401.

A API instalada gerou dois eventos `session.status` com estado `STOPPED`.
O primeiro foi confirmado com a fila vazia. O receptor foi parado para o
segundo evento, que ficou pendente no Zylpher. Após religar o receptor,
os dois eventos estavam gravados no SQLite, uma vez cada.

Em 31 amostras, o pico foi de 1 pendência e 7,034 s de idade. Ao fim da
prova, a fila tinha zero pendências e idade zero, com 3 falhas e 3
retentativas acumuladas durante a interrupção e a recuperação. As sessões
criadas para a prova foram retiradas do cadastro ativo.

### Texto, foto e nota de voz com o receptor permanente

Em 2026-11-19, a conta dedicada recebeu as três mensagens no Zylpher
`v1.2.1` instalado no Debian 13.7 em WSL 2. O receptor permanente de
`f16a2e0` gravou três webhooks `message.received` com IDs distintos, uma
cópia de cada. O texto enviado para a prova foi conferido no SQLite.

O cliente Go baixou a foto JPEG de 191146 bytes e a nota de voz Ogg Opus
de 9568 bytes, marcada com `voice=true`. Nos dois anexos, o SHA-256 do
conteúdo coincidiu com o valor do webhook e com o cabeçalho da API.

Nas 1115 amostras, a fila não apresentou pendências. Os contadores de
falhas e retentativas ficaram em zero, assim como a idade do evento mais
antigo. A sessão de prova foi parada e o emissor voltou ao diretório de
dados original. O receptor permaneceu ativo sem reiniciar durante o ciclo.

### Operação contínua da v1.2.1 com mensagens reais

Em 2026-11-19, o Zylpher `v1.2.1` e o receptor permanente de `f16a2e0`
rodaram no Debian 13.7 em WSL 2. O receptor gravou dois webhooks
`message.received` da conta dedicada, com IDs distintos e uma cópia de
cada. As entregas ficaram separadas por 7 min 32 s. A janela prevista
de 20 minutos foi encurtada a pedido do operador.

Nas 230 amostras da janela, com intervalo máximo de 5 s, a
sessão manteve `WORKING` e a API de métricas respondeu em todas as
leituras. Pendências, falhas, retentativas e idade do evento mais antigo
ficaram em zero. Emissor e receptor mantiveram os mesmos processos
durante a prova. Ao final, a sessão foi parada, a fila estava vazia e o
emissor voltou ao diretório de dados original.

## Fase 11 - Contrato da API

- [x] Descrever as rotas HTTP e os webhooks no [contrato OpenAPI 3.1](openapi.json).
- [x] Validar o documento pelo esquema oficial e testar as operacoes contra
  o roteador Go, incluindo autenticacao, midia binaria e metricas.
- [x] Gerar o cliente Go sem dependencias externas, conferir a reproducao
  a partir do contrato e testar as 12 operacoes contra a API por HTTP.
- [x] Validar o cliente gerado contra o binario instalado sob systemd no
  Debian 13.7 em WSL 2. A prova usou uma unidade isolada, uma sessao
  `STOPPED` e um anexo sintetico. O reinicio preservou a sessao e o
  anexo excluido continuou retornando `404`.
- [x] Importar `zylpher/client` de outro modulo com `replace` local e
  validar `go mod tidy` e chamadas HTTP com cache de modulos vazio e
  downloads desativados.
- [x] Baixar o cliente do Git privado com cache vazio e `replace` para a
  pseudo-versao de `fcbd523`. O consumidor importa `zylpher/client` e passa
  em `go mod tidy` e nas chamadas HTTP. Na prova, o `go get` pelo caminho
  GitHub falhou porque a raiz ainda declarava `module zylpher`.
- [x] Avaliar o caminho canonico em `codex/prova-modulo-canonico-go`.
  O `go get` autenticado com a pseudo-versao do candidato e os consumidores
  com `replace` passaram. A tag `v1.1.0` era selecionada sem versao
  explicita. Usar os dois caminhos expõe identidades distintas.
- [x] Promover o caminho canonico no `main` e preparar a `v1.2.0` para
  instalacao direta. O README documenta os consumidores com `replace`
  e a migracao de imports no modulo consumidor.

Antes da tag, execute a CI manual com `release_gate=true` e confira o
resultado em Linux, Windows e macOS para o mesmo commit. Depois da tag,
valide o `go get` autenticado sem versao em um modulo consumidor limpo.

### Toolchain da v1.2.2

Em 2026-11-20, a toolchain passou para Go 1.27.4, que corrige
[GO-2026-6859](https://pkg.go.dev/vuln/GO-2026-6859). A versão mínima do
módulo continua em Go 1.26.0 e os módulos requeridos seguem nas mesmas versões.
Os testes locais, o detector de corridas e o `go vet` passaram. O
`govulncheck` em Windows e Linux amd64 retornou zero chamadas afetadas e
sinalizou apenas um aviso de OpenPGP no grafo de módulos.

### Instalação da candidata à v1.2.2 em Debian 13

Em 2026-11-20, um clone limpo e autenticado do GitHub privado no Debian
13.7 em WSL 2 compilou o motor, o utilitário de QR e o receptor de
webhooks com Go 1.27.4. Os três binários identificaram o commit `218967d`,
e a suíte de testes passou no clone.

As duas unidades systemd foram instaladas para a prova com caminhos e
rede isolados. A API e o receptor responderam, e ambos retornaram HTTP 401
para requisições sem a credencial ou assinatura exigida. Ao parar uma
sessão de teste, o receptor gravou um webhook assinado `session.status`
com estado `STOPPED`. O estado e a única cópia do evento em SQLite
persistiram após reiniciar as duas unidades. As métricas da fila
terminaram zeradas. As unidades de teste foram encerradas, e os processos
e os arquivos de configuração das instâncias instaladas foram conferidos.

### Prova real da v1.2.9 no WSL

Em 2026-11-27, a integração no Debian 13.7 amd64 em WSL usou o servidor e
o receptor permanente da [v1.2.9](https://github.com/victor1mor/Zylpher/releases/tag/v1.2.9)
no commit `1817ce2`. A conta dedicada foi pareada em uma sessão de teste.
O receptor verificou a assinatura HMAC e gravou no SQLite três eventos
`message.received` de um mesmo remetente de teste, com texto, foto JPEG
(158.507 bytes) e nota de voz OGG/Opus (10.133 bytes). Os dois anexos foram
lidos pela API. O tamanho, o SHA-256 dos bytes e o header
`X-Zylpher-SHA256` corresponderam aos webhooks.

Nas cinco leituras finais, de 10:52:22 a 10:52:35 (UTC−03), a fila
registrou 0 pendências, 0 falhas de entrega, 0 retentativas e 0 segundos
de idade do evento pendente mais antigo. O receptor respondeu HTTP 204
em todas as leituras.

Após a desvinculação confirmada pelo operador, a sessão de teste foi
encerrada pela API e retornou `STOPPED`. A fila continuou zerada e o
receptor permaneceu ativo. O ciclo da v1.2.9 foi encerrado.

## Plano de evolução após a v1.2.9

A sequência a partir da v1.2.9 foi priorizada pelo impacto
na integração em uso e pelas dependências entre entregas.

Em 2026-12-01, o Victor antecipou a primeira parte do item 4 (texto e
mídia em grupos). Em 2026-12-02, o item 1B foi publicado. Em 2026-12-03,
o primeiro ciclo do item 2, listagem de contatos por sessão, foi publicado.
A consulta de conversas observadas foi aplicada na pasta canônica e
validada com as duas contas. A validação de números foi confirmada com
a conta dedicada. O recibo de leitura e o indicador de digitação foram
confirmados no segundo aparelho. O arquivamento individual persistiu
após reiniciar e foi revertido pela API. A edição de texto individual
foi confirmada na mesma mensagem no segundo aparelho. O último ciclo
do item 2 confirmou o envio da revogação e a substituição do texto pelo
aviso de mensagem apagada no segundo aparelho. O item 3, WhatsApp
Business Cloud API, segue em validação.

| Ordem | Entrega | Critério de conclusão |
| --- | --- | --- |
| 1 | **Sessões.** 1A: logout pela API. 1B: exclusão da sessão e dos dados dela. | O logout desvincula o aparelho, persiste o estado e exige novo pareamento no próximo início. A exclusão preserva as demais sessões. |
| 2 | **Conversas e contatos.** Consultar contatos e chats, validar números, marcar mensagens como lidas, enviar presença, arquivar, editar e apagar mensagens. | As operações passam com a conta dedicada e um segundo aparelho. |
| 3 | **WhatsApp Business Cloud API.** Canal oficial opcional por sessão, com texto, mídia, templates e webhooks da Meta. | Uma conta de teste da Meta passa no fluxo de ponta a ponta, com a suíte do `whatsmeow` verde. |
| 4 | **Grupos.** Primeiro texto e mídia. Depois criação, consulta e administração de participantes e convites. | Um grupo de teste confirma mensagens, mídia, permissões e mudanças de participantes. |
| 5 | **Histórico.** Armazenamento opcional no SQLite, consulta por conversa e período, paginação e retenção. Validar sincronização inicial nos canais compatíveis. | O histórico persiste após reiniciar, deduplica mensagens e respeita a retenção configurada. |
| 6 | **Formatos de mensagem.** Reações, localização, cartões de contato, figurinhas, enquetes e Status, nessa ordem. | Cada formato é confirmado no WhatsApp e documentado para os canais compatíveis. |
| 7 | **Painel web em Aurea UDS.** Gerenciar sessões, parear por QR e acompanhar a fila. | As operações já validadas na API passam pelo painel. |
| 8 | **Integrações.** Chatwoot, Typebot, Dify e OpenAI, incluindo transcrição de áudio. | Cada integração passa em uma conversa real e em uma prova de falha e recuperação. |
| 9 | **Destinos de eventos.** Socket.IO, RabbitMQ, SQS e Kafka, um de cada vez. | Cada destino recebe eventos e passa em um cenário de indisponibilidade. |
| 10 | **Armazenamento de mídia.** Adaptadores configuráveis para S3 e MinIO. | Upload, download, verificação de integridade e expiração passam nos dois serviços. |

**Estado na v1.5.0 em 30/12/2026.** As [provas locais](docs/provas/validacao-local.md) cobrem 106 operações no contrato, o painel com API simulada, Chatwoot CE com recuperação real no laboratório, servidores RabbitMQ e Kafka e a prova anterior do MinIO. A disponibilidade de recursos do canal vinculado está descrita no [inventário do adaptador](docs/provas/canal-vinculado.md). Os critérios de aparelho, região e conta não foram encerrados por simulação.

**Estado na v1.4.0 em 30/12/2026.** Depois dos três ciclos iniciais, a
[entrega integrada](docs/entrega-local.md) ampliou o contrato de 47 para
100 operações autenticadas. O callback da Meta tem contrato próprio.
O relatório detalha os dez itens, as 19 linhas abertas da matriz e o
que ainda requer aparelho, conta habilitada ou serviço externo. A pausa
da fila continua em 32 ms.

Os itens 3, 7, 8, 9 e 10 estão implementados na v1.4.0 e ainda exigem as
provas indicadas no relatório. Os recursos novos de grupos e histórico
também precisam de confirmação entre aparelhos. O item 6 mantém os
limites documentados de formato e audiência. As provas anteriores valem
para as operações e versões que foram testadas.

Preserve a compatibilidade com as rotas,
os webhooks e os dados da v1.2.9. Em mudanças de contrato, atualize o OpenAPI
e regenere o cliente Go. Reuse os componentes atuais e isole dependências
específicas nos adaptadores que as precisarem. O Zylpher permanece independente
da Evolution API.

O repositório público reúne o plano e as evidências técnicas da evolução.

## Matriz de paridade com o WhatsApp

A linha de base de 9 de dezembro de 2026 avaliou 53 fluxos, com 15
cobertos, nove parciais e 29 ausentes na `main` (`41b59c7`). Isso representa
28,3% de cobertura integral da matriz e 45,3% com os fluxos parciais.
Cada fluxo tem o mesmo peso. Uma implementação local só atualiza a linha de
base pública depois de publicada e validada no cenário correspondente.
Recursos adicionais abaixo ampliam o inventário e precisam ter o próprio
denominador registrado antes de entrar na porcentagem.

A ordem preserva os dez itens do plano de evolução. Para cada novo fluxo,
documentar as operações de envio, recebimento e administração aplicáveis,
as diferenças entre privado e grupo, o canal suportado e a prova no
WhatsApp. Marcar recursos restritos por versão, região, conta Business ou
plataforma. Quando dependerem de um serviço proprietário, registrar a
integração disponível, as restrições e o custo externo.

### Mensagens e mídia

- [x] Validar o envio de localização fixa, cartão de contato, figurinha WebP e enquete de texto em privado e grupo. Confirmar o voto pelo celular e seu webhook assinado nos dois destinos.
- [x] Confirmar em prova real a entrada de localização fixa e cartão de contato no privado, de criação de enquete no grupo e de figurinha WebP nos dois destinos, pelo webhook assinado. [Prova](docs/cobertura.md#recebimento-real-pelo-webhook-assinado).
- [x] Validar o envio de uma reação a uma mensagem recebida no privado e em grupo. [Prova](docs/cobertura.md#reação-a-uma-mensagem-recebida).
- [x] Validar a troca e a remoção de reações no privado e em grupo. [Prova](docs/cobertura.md#reação-a-uma-mensagem-recebida).
- [x] Expor os eventos de reações recebidas no privado e em grupo. [Prova](docs/cobertura.md#reação-a-uma-mensagem-recebida).
- [x] Editar texto próprio e apagar para todos uma mensagem própria em grupo, com prova no WhatsApp. [Prova](docs/cobertura.md#edição-e-exclusão-de-mensagens-próprias-em-grupo).
- [x] Enviar e receber resposta citada, encaminhamento de texto com metadados, links estruturados e menções individuais e coletivas. [Prova](docs/cobertura.md#contexto-de-mensagens-de-texto).
- **Restrito no vínculo.** Localização ao vivo. Em 14/12 houve um evento de início com posição simulada. O Web exibiu indisponibilidade. Duas janelas de 210 segundos e o documento técnico sobre aparelhos principais não sustentam uma API de atualização, expiração ou encerramento. Reabrir com sinal novo do canal ou movimento e término confirmáveis, sem repetir a posição fixa. [Prova](docs/cobertura.md#localização-ao-vivo-em-sessão-vinculada).
- [x] Enviar múltiplos cartões, figurinha WebP animada, GIF nativo e vídeo circular. Confirmar recebimento pelo webhook assinado no privado e em grupo. [Prova](docs/cobertura.md#quatro-formatos-no-privado-e-em-grupo).
- [x] Criar figurinhas estáticas a partir de PNG e JPEG, com prova no privado e no grupo. [Prova](docs/cobertura.md#criação-de-figurinhas-pacotes-e-visualização-única)
- [x] Receber os metadados de pacotes de figurinhas no webhook assinado, no privado e em grupo. [Prova](docs/cobertura.md#criação-de-figurinhas-pacotes-e-visualização-única)
- [x] Enviar pacote nativo pela rota de mídia no privado e em grupo. Confirmados os dois recebimentos assinados da implementação final. A inclusão na coleção do celular foi confirmada com o pacote da prova encaminhado à outra conta. [Prova](docs/cobertura.md#criação-de-figurinhas-pacotes-e-visualização-única)
- **Restrito no vínculo.** A transcrição nativa apareceu no celular em um sentido. As duas sessões receberam somente o áudio. Avaliar transcritor local no item 8. [Prova](docs/cobertura.md#criação-de-figurinhas-pacotes-e-visualização-única).
- [x] Proteger o recebimento de fotos e vídeos de visualização única no privado e em grupo. O webhook contém apenas metadados e a API retorna 404 para o arquivo protegido. [Prova](docs/cobertura.md#criação-de-figurinhas-pacotes-e-visualização-única)
- [x] Apurar enquetes comuns por eleitor em SQLite com histórico ativo. Validar mudança, retirada e totais no privado e em grupo. Encerrar a apuração local agora ou em horário programado. Votos anteriores ao corte podem chegar depois dele. Antes da criação, até 256 votos aguardam 30 segundos em memória, sem recuperação após reiniciar. [Prova](docs/cobertura.md#enquetes-comuns-e-apuração).
- [x] Confirmar no grupo que duas escolhas contam um eleitor. Após o corte em uma conta, confirmar o novo voto assinado e comparar a contagem fechada com a da outra conta ainda aberta. Proteger o eleitor após edição indecifrável e reinício. [Provas](docs/cobertura.md#enquetes-comuns-e-apuração).
- **Restrito na prova de grupo.** O Web indicou zero votos mesmo com voto duplo recebido e decifrado pelo vínculo da autora em uma enquete criada no próprio Web. A apuração do Zylpher cobre os eventos observados. A causa da divergência visual segue indeterminada. [Controle](docs/cobertura.md#enquetes-comuns-e-apuração).
- **Restrito no vínculo.** Edição, encerramento nativo, agendamento nativo, ocultação de votantes e adição de opções não têm envio comprovado pela API. A sonda de dois campos chegou ao vínculo, mas ficou em espera no Web. O adaptador interpreta campos e mudanças recebidas compatíveis e protege a identidade quando a privacidade for incerta. O fechamento local não impede votar no WhatsApp.
- [x] Configurar mensagens temporárias no privado e em grupo. Validar envio e retorno com prazo de 24 horas, proteção do histórico, anexos e fila, retorno à configuração anterior e falha do receptor. [Prova](docs/cobertura.md#mensagens-temporárias-e-armazenamento).
- **Restrito no vínculo.** Sem qualquer controle ou evidência de configuração individual anterior, o envio segue comum. Definir o prazo antes de enviar quando a expiração for obrigatória. Com indício de proteção sem duração conhecida, o envio retorna 409.
- [x] Enviar visualização única de foto, vídeo e voz. Validar álbuns, legendas, ordem, integridade, limites locais do vínculo e JPEG e MP4 HD com associação entre prévia e original. O Web exibiu um único balão por par. O selo não foi comprovado. A partir da v1.4.0, o adaptador Cloud oferece envio de mídia. A prova com a Meta continua pendente. [Prova](docs/cobertura.md#mídia-álbuns-e-envio-protegido).
- [x] **Conferência das mensagens temporárias em 28/12.** No WhatsApp Web, o grupo de teste manteve os avisos de ativação por 24 horas e desativação de 14/12. O texto e a foto entre eles já não apareciam. No privado, os dois textos temporários da rodada corrigida das 13h10 também estavam ausentes e o controle comum continuava visível. Na primeira tentativa, das 13h04, ainda apareciam um texto de teste e o controle. Essa tentativa teve um envio sem marca de expiração. [Registro da falha e da correção](docs/cobertura.md#mensagens-temporárias-e-armazenamento).
- **Limite da prova.** A consulta foi feita 14 dias depois, em uma conta no WhatsApp Web. Não houve observação na virada das 24 horas nos dois aparelhos. A ausência é compatível com a expiração, mas não comprova a hora nem a causa da remoção.

[Mensagens](https://www.whatsapp.com/messaging) · [Mídia, contatos e localização](https://faq.whatsapp.com/453914586839706/) · [Localização ao vivo](https://faq.whatsapp.com/480865177351335/) · [Reações](https://faq.whatsapp.com/424198503229937/) · [Enquetes e menções em grupos](https://about.fb.com/news/2026/08/were-upgrading-your-whatsapp-group-chats/)

### Contatos, conversas e histórico

- [ ] Completar a lista sincronizada de conversas, distinguindo não lidas, grupos, arquivadas, favoritas, silenciadas e listas personalizadas.
- [ ] Criar, editar e remover contatos. Validar nomes, avatares, QR de contato e equivalência entre JID de telefone e LID.
- [ ] Estender arquivamento, confirmação de leitura, marcação como não lida e presença de digitação/gravação aos grupos e aos cenários compatíveis. Expor os eventos de entrega e leitura que o canal fornece.
- [ ] Fixar conversas e mensagens, marcar mensagens com estrela, silenciar e configurar alertas, bloquear e desbloquear contatos e tratar denúncia pelo canal disponível.
- [ ] Completar histórico com mensagens próprias, mídia e formatos estruturados, busca por conteúdo, navegação por mensagens antigas, exportação e tratamento de alteração, revogação e expiração.
- [ ] Cobrir listas de transmissão com destinatários autorizados e respostas em privado. Conferir diferenças por região e tipo de conta.

[Filtros de conversas](https://about.fb.com/news/2024/04/whatsapp-chat-filters/) · [Listas de transmissão](https://faq.whatsapp.com/861663048350950/) · [Privacidade e controles](https://www.whatsapp.com/privacyquestions)

### Administração e colaboração em grupos

- [ ] Editar nome, descrição e foto. Controlar quem pode enviar, editar dados, convidar ou incluir membros. Confirmar a matriz de permissões de administrador e membro.
- [ ] Entrar, sair e aceitar convite. Consultar, aprovar ou recusar solicitações de entrada. Conferir ordenação e limites para operar com vários membros.
- [ ] Completar eventos com criação, convite, RSVP, atualização, lembretes, cancelamento e configurações de privacidade do anfitrião.
- [ ] Cobrir anúncios, histórico compartilhado para novos membros, temas de grupo, marcadores de membros e formação de uma nova conversa a partir de um grupo, conforme o suporte do canal.

[Recursos de grupo](https://www.whatsapp.com/groups) · [Eventos](https://about.fb.com/news/2026/11/whatsapp-events-brings-people-together-beyond-the-group-chat/) · [Marcadores e lembretes](https://about.fb.com/news/2026/01/whatsapp-group-chats-member-tags-text-stickers-event-reminders/)

### Status, Canais, Comunidades e chamadas

- [x] **Status.** Confirmar texto e foto publicados pelo WhatsApp Web com audiência exclusiva, consulta, webhook sem conteúdo, recibos de visualização, resposta e reação privadas pelo Zylpher. Restaurar a seleção original. Testar revogação e expiração locais. [Prova](docs/cobertura.md#status-no-vínculo).
- **Restrito no vínculo.** Audiência consultável. O envio do adaptador volta a resolver o público e pode incluir demais contatos. Não expor publicação de texto ou mídia nem alteração de audiência sem controle do destinatário. O editor de texto não mostrou menções. Compartilhamento externo fora do escopo das contas de teste.
- [x] **Recibos de Status.** Abrir as duas listas de visualizações na conta autora e confirmar a outra conta de teste como única visualizadora do texto e da foto. [Prova](docs/cobertura.md#status-no-vínculo).
- [x] **Revogação de Status.** A autora apagou só a foto das 13h16. Os dois vínculos receberam `REVOKE` com o mesmo alvo e a destinatária aplicou o marcador. O Web manteve apenas o texto. A lista já estava vazia após reinício. A remoção seletiva com dois itens em memória foi comprovada em teste local. [Prova](docs/cobertura.md#status-no-vínculo).
- [x] **Conferência do Status em 28/12.** A conta autora mostrava “Clique para atualizar seu status” no WhatsApp Web. O texto das 12h33 de 14/12 já não estava disponível. Não houve observação em 15/12 para confirmar a causa ou o horário da remoção. A foto foi revogada em 14/12 e fica fora desta prova. [Registro original](docs/cobertura.md#status-no-vínculo).
- [ ] **Canais:** descobrir, seguir, publicar e receber atualizações, administrar papéis, trabalhar com reações, enquetes, compartilhamento e edição ou exclusão. Mapear restrições de assinatura e promoção.
- [ ] **Comunidades:** criar, consultar e administrar comunidade, subgrupos e anúncios. Confirmar entrada, saída, convites, permissões e respostas a anúncios.
- [ ] **Chamadas:** iniciar, receber, aceitar e recusar voz e vídeo individuais e em grupo; eventos de estado, histórico, links, chamadas agendadas e chats de voz. Avaliar separadamente transferência, convidados sem conta, compartilhamento de tela, áudio, vídeo e controles de acessibilidade no cliente.

[Status e Canais](https://about.fb.com/news/2025/06/helping-you-find-more-channels-businesses-on-whatsapp/) · [Comunidades](https://www.whatsapp.com/groups) · [Chamadas](https://www.whatsapp.com/calling) · [Chamadas no navegador](https://about.fb.com/news/2026/07/whatsapp-web-calling-new-features/)

### Conta, privacidade, interface e WhatsApp Business

- [ ] Inventariar controles de perfil, foto, recado, visibilidade, últimas atividades, confirmações de leitura, bloqueio de conversas e contatos confiáveis. Validar com duas contas e decisões observáveis de privacidade.
- [ ] Avaliar migração de aparelho, restauração de backup criptografado, gerenciamento de aparelhos conectados, verificação em duas etapas, chaves de acesso, alertas de segurança e recuperação de conta. Registrar o que continua sob controle do aplicativo oficial.
- [ ] Completar o painel Aurea UDS com caixa de entrada, agenda, busca, notificações, acessibilidade e fluxos de mídia. Avaliar clientes móveis, web e desktop pelo conjunto de fluxos suportados.
- [ ] Validar o canal Cloud de ponta a ponta. Mapear perfil comercial, templates, mídia, webhooks, opt-in, rótulos, respostas rápidas, horário e ausência, catálogos, carrinho, pedidos, mensagens interativas, Flows e cobrança conforme a conta e a região.
- [ ] Avaliar integrações regionais, incluindo pagamentos, interoperabilidade com terceiros e recursos do ecossistema Meta, como IA, tradução e compartilhamento externo. Tratar cada integração pelo que o canal permite, sem prometer equivalência de serviço, políticas ou disponibilidade.
- [ ] Revisar periodicamente o inventário oficial e registrar fluxos novos com fonte, região e critério de aceite. Comparar WAHA e Evolution API em uma matriz própria de integrações, com as mesmas operações e condições de teste.

[Privacidade](https://www.whatsapp.com/privacyquestions) · [Novidades de segurança e interoperabilidade](https://about.fb.com/news/category/technologies/whatsapp/)

### Item 1A — Logout pela API

Em 2026-11-27, o checkout público de `1817ce2` recebeu
`POST /sessions/{name}/logout` e `client.LogoutSession`. A operação usa o
`whatsmeow`, preserva os metadados da sessão e devolve `STOPPED` após a
desvinculação. O próximo `start` pede novo pareamento. O teste HTTP cobre
erro `502 logout_failed`, preservação do estado salvo na falha, repetição
do logout e isolamento de outra sessão.

Os testes Go, o detector de corridas e o `go vet` passaram no Windows e no
Debian 13.7. A compilação passou nos dois ambientes.

O código, o OpenAPI, o cliente Go e o exemplo no README foram publicados
na `main` do repositório público. O hash foi conferido no remoto.
[Commit 0b7194d](https://github.com/victor1mor/Zylpher/commit/0b7194d49e4708bc71cd0560f9657be95e661473)

Na instância isolada do Debian 13.7 em WSL, a conta dedicada pareou e
voltou a `WORKING` sem QR após `/stop` e `/start`. A primeira tentativa
de logout após parar retornou `502`. Uma reconexão posterior removeu o
registro local de credenciais, mas o operador ainda viu o aparelho no
celular. Após ajustar a conexão usada para o logout de uma sessão parada,
um novo pareamento permitiu concluir essa chamada com HTTP 200. A contagem
de dispositivos no SQLite passou de 1 para 0. A repetição devolveu a
mesma sessão `STOPPED`, com o mesmo `updated_at`, e a sessão de controle
permaneceu como estava.

O binário final preservou as duas sessões após reiniciar o serviço. O
`start` da sessão desvinculada devolveu `STARTING` e a rota de QR voltou a
responder 200. O WhatsApp exibiu o nome genérico “Outro dispositivo”
também com o identificador temporário `Zylpher 1A`.

Com uma entrada na lista do celular, a instância de prova reconectou a
sessão em `WORKING`. Às 15:32:46 (UTC−03), o logout da sessão ativa
retornou HTTP 200 e gravou `STOPPED`. A repetição e o reinício
preservaram a resposta completa e o SQLite ficou com zero dispositivos.
A sessão de controle permaneceu igual. O operador confirmou que a lista
de dispositivos conectados da conta dedicada passou de uma entrada para
zero. A unidade de prova foi encerrada e as unidades permanentes
continuaram ativas.

Em uma sessão separada, a API exigiu Bearer, cancelou o QR pendente no
logout e devolveu o mesmo `STOPPED` na repetição. O próximo `start` gerou
outro QR.

### Item 1B — Exclusão de sessão pela API

Em 2026-12-02, o checkout público local recebeu `DELETE /sessions/{name}`
e `client.DeleteSession`. A rota exige Bearer e uma sessão `STOPPED`.
A operação reaproveita o logout, apaga o SQLite e os anexos da sessão,
remove seus webhooks pendentes mesmo com a entrega desativada e grava
o cadastro por último. O sucesso retorna HTTP 204. Uma falha na limpeza
mantém a sessão cadastrada para nova tentativa. Nomes que diferem só
por maiúsculas e minúsculas bloqueiam a exclusão porque podem apontar
para a mesma pasta de mídia.

A prova automatizada iniciou dois processos do motor em sequência no
mesmo diretório isolado, com dados de duas sessões. No Windows e no
Debian 13.7 em WSL, após o reinício, a sessão excluída retornou HTTP 404,
seu SQLite e seus anexos estavam ausentes e a sessão de controle manteve
o cadastro, o SQLite, o anexo e os webhooks de dois destinos. Recriar
o nome abriu credenciais novas que exigem pareamento. A prova usou
dados sintéticos e dispensou uma conta real do WhatsApp.

`go test -count=1 ./...`, `go test -race ./...`, `go vet ./...` e
`go build ./cmd/...` passaram no Windows e no Debian 13.7 em WSL.

O commit `a6a0fd1` foi publicado em `origin/main` em 2026-12-02. O hash
completo foi conferido no remoto.

### Item 2, primeiro ciclo — Listagem de contatos por sessão

Em 2026-12-02, o checkout local recebeu `GET /sessions/{name}/contacts` e
`client.ListContacts`. Com Bearer e uma sessão `WORKING`, a rota consulta
o cache do dispositivo vinculado e retorna JIDs individuais em ordem de
JID, com o nome quando disponível. A cobertura depende da sincronização
e cada JID aparece separadamente.

Os testes confirmaram que a sessão de controle não recebe o contato da
outra sessão, que uma lista vazia retorna `[]` e que uma sessão parada
retorna `409 session_not_working`. Esse `409` também foi confirmado após
`/stop` em um processo isolado no Windows. Testes, detector de corridas,
`go vet` e compilação passaram no Windows e no Debian 13.7 em WSL.

Em 2026-12-03, a instância isolada no Windows pareou a conta dedicada e
a conta do segundo aparelho em duas sessões `WORKING`. A listagem da
conta dedicada retornou um contato cujo JID corresponde à conta do
segundo aparelho. A API devolveu 458 entradas na sessão dedicada e
2.727 na de controle. Cada resposta correspondeu exatamente ao cache
SQLite da sua sessão, com JIDs exclusivos em ambas as listas.

Após `/stop` na conta dedicada, a consulta dela retornou HTTP 409
`session_not_working`. A sessão de controle permaneceu `WORKING` e sua
consulta retornou HTTP 200. O logout das duas sessões de prova retornou
HTTP 200, os dois bancos ficaram sem dispositivo vinculado e a instância
isolada foi encerrada.

O commit `58ecb7c` foi publicado em `origin/main` em 2026-12-03. O hash
completo foi conferido no remoto.

### Item 2, segundo ciclo — Consulta de conversas observadas

Em 2026-12-03, o resgate do código foi aplicado na pasta canônica sobre
`58ecb7c`. Os 16 arquivos conferiram com os hashes do resgate.
`GET /sessions/{name}/chats` e `client.ListChats` consultam o catálogo
local da sessão `WORKING`. O catálogo guarda o JID da conversa e a data
da última mensagem observada, inclusive com webhooks desativados.
Desvincular ou excluir a sessão remove o catálogo.

Na instância isolada no Windows, a troca individual registrou o JID
da outra conta nas duas sessões. A mensagem no grupo de teste registrou
um novo JID de grupo apenas na sessão de controle, a única das duas que
participava dele. A API devolveu uma conversa na dedicada e nove na de
controle, cada lista exatamente igual ao SQLite do dispositivo.

O processo foi reiniciado com o binário compilado na pasta canônica.
As duas sessões voltaram a `WORKING`, com os mesmos JIDs e horários nas
duas listas. Após `/stop` na dedicada, sua consulta retornou
`409 session_not_working` e a de controle retornou HTTP 200. Os logouts
de teste retornaram HTTP 200, os dois bancos ficaram com zero dispositivos
e zero conversas, e a instância isolada foi encerrada.

Os testes Go, o detector de corridas, o `go vet` e a compilação passaram
na pasta canônica no Windows e no Debian 13.7 em WSL.

Em uma rodada complementar, as duas contas foram pareadas novamente e
a API confirmou um único grupo em comum. O envio de uma mensagem de
teste pela sessão dedicada retornou HTTP 200 com estado `sent`. O
mesmo JID e horário da mensagem apareceram nas duas listas e nos dois
bancos SQLite. Após reiniciar, as duas sessões voltaram a `WORKING` e
preservaram o JID e o horário desse grupo. Os logouts retornaram HTTP
200, zeraram os dispositivos e os catálogos da prova, e a instância
isolada foi encerrada.

O commit `2582a0f94b6667a0fb2a59fb7d0fb7d5cefd9897` foi publicado em
`origin/main` em 2026-12-03 e conferido na cadeia remota.

### Item 2, terceiro ciclo — Validação de números

Em 2026-12-03, a pasta canônica recebeu
`POST /sessions/{name}/numbers/check` e `client.CheckNumber`. A rota
exige Bearer e uma sessão `WORKING`. Ela recebe um número internacional,
reaproveita a validação de formato do destino e consulta o WhatsApp
pela sessão indicada. O HTTP 200 retorna `registered`. Uma falha
remota ou uma resposta inconclusiva retorna `502 remote_failure`.

O binário isolado confirmou HTTP 400 `invalid_input` e HTTP 409
`session_not_working`. Os testes HTTP com motor simulado confirmaram os
dois valores de `registered`, a normalização do prefixo `+` e o HTTP
502 em falha remota. Testes, detector de corridas, `go vet` e compilação
passaram no Windows. Testes e compilação passaram no Debian 13.7 em WSL.

Em 2026-12-03, duas cópias isoladas de vínculos de provas anteriores
retornaram HTTP 500 ao iniciar e ficaram em `STOPPED`. Em 2026-12-04,
a conta dedicada foi pareada por QR em uma instância isolada no Windows.
A consulta ao número do segundo aparelho retornou HTTP 200 com
`registered: true`. Um número de teste da [faixa fictícia reservada
pela NANPA](https://www.nanpa.com/numbering/555-line-numbers) retornou
HTTP 200 com `registered: false`.

Na mesma instância, o formato inválido retornou `400 invalid_input` e a
consulta depois de `/stop` retornou `409 session_not_working`. O logout
retornou HTTP 200, o SQLite ficou com zero dispositivos vinculados e a
instância foi encerrada. A prova registrou apenas os resultados e os
códigos HTTP.

O commit `c41ae5fdaa5334a1c57ecde3818d735a5338b019` foi publicado em
`origin/main` em 2026-12-04. O hash completo foi confirmado no GitHub.

### Item 2, quarto ciclo — Recibo de leitura individual

Em 2026-12-04, a pasta canônica recebeu
`POST /sessions/{name}/messages/read` e `client.MarkRead`. A rota exige
Bearer e uma sessão `WORKING`. Recebe o ID de uma mensagem individual
e o JID da conversa. Para um `message.received` de conversa individual,
os valores vêm de `payload.id` e `payload.from`. O motor usa a hora
atual e a exibição do recibo segue a privacidade do WhatsApp.

A conta dedicada foi pareada por QR numa instância isolada no Windows.
O segundo aparelho enviou uma mensagem de teste no privado. A chamada
com os dados do webhook devolveu HTTP 204 sem corpo e o Victor confirmou
que a mensagem apareceu como lida no aparelho remetente. O ID vazio e o
JID de grupo devolveram HTTP 400 `invalid_input`. O mesmo pedido válido
depois de `/stop` devolveu HTTP 409 `session_not_working`.

O logout retornou HTTP 200, o SQLite ficou com zero dispositivos
vinculados e os processos da prova foram encerrados. O contrato HTTP e
o envio do JSON pelo cliente Go têm cobertura automatizada. Passaram
`go test ./...`, `go test -race ./...` e `go vet ./...` no Windows.

O commit `4bbbc74ca0b81aadb02db112002995b0ce82f295` foi publicado em
`origin/main` em 2026-12-04. O hash completo foi confirmado no GitHub.

### Item 2, quinto ciclo — Presença individual

Em 2026-12-04, a pasta canônica recebeu `POST /sessions/{name}/presence`
e `client.SendChatPresence`. A rota exige Bearer e uma sessão `WORKING`.
Ela recebe um JID individual em `chat` e envia ao WhatsApp o estado
`composing` ou `paused` informado em `state`.

Na instância isolada no Windows, a conta dedicada pareou por QR. Uma
mensagem individual enviada pelo segundo aparelho forneceu o JID da prova.
`composing` e `paused` retornaram HTTP 204 sem corpo. Victor confirmou
que “digitando…” apareceu e sumiu no segundo aparelho na mesma tentativa.
Um estado inválido e um JID de grupo retornaram HTTP 400 `invalid_input`.
Após parar a sessão, `composing` retornou HTTP 409 `session_not_working`.

O logout retornou HTTP 200, o SQLite ficou com zero dispositivos
vinculados e a instância de prova foi encerrada. Passaram
`go test ./...`, `go test -race ./...` e `go vet ./...` no Windows.

O commit `4131031fb4bb743e5102b5f84c77a42e4a5977fd` foi publicado em
`origin/main` em 2026-12-04. O hash completo foi confirmado no GitHub.

### Item 2, sexto ciclo — Arquivamento de conversas individuais

Em 2026-12-04, a pasta canônica recebeu `POST /sessions/{name}/chats/archive`
e `client.SetChatArchived`. A rota exige Bearer, uma sessão `WORKING`,
um JID individual em `chat` e um booleano obrigatório em `archived`.
O motor envia a atualização de estado ao WhatsApp via `SendAppState`.

Na instância isolada no Windows, o segundo aparelho enviou uma mensagem
individual para identificar a conversa. A conta dedicada confirmou o
estado inicial na lista principal, sem fixação. Arquivar retornou HTTP
204 sem corpo, gravou `archived=true` no cache do dispositivo e moveu a
conversa para **Arquivadas** no celular da conta dedicada. Um JID de grupo
e a ausência de `archived` retornaram HTTP 400 `invalid_input`.

Após `/stop`, a mesma solicitação retornou HTTP 409
`session_not_working`. O processo foi substituído e a mesma sessão
voltou a `WORKING` com o vínculo existente. O cache manteve
`archived=true` e o Victor confirmou que a conversa continuava em
**Arquivadas**. Desarquivar retornou HTTP 204 sem corpo. O cache passou
a `archived=false` e a conversa voltou à lista principal no celular.

Passaram `go test ./...`, `go test -race ./...` e `go vet ./...`
no Windows. A instância foi parada com um dispositivo ainda vinculado no
SQLite. Para a próxima prova autorizada com a mesma conta, reutilizar o
diretório de dados `data/prova-arquivo-20261204-d4g6h8/instance` e iniciar
a sessão `dedicada` com `/start`.

O commit `14881af223841001025fb8569550428be200b193` foi publicado em
`origin/main` em 2026-12-04. O hash completo foi confirmado no GitHub.

### Item 2, sétimo ciclo — Edição de texto individual

Em 2026-12-04, a pasta canônica recebeu `POST /sessions/{name}/messages/edit`
e `client.EditText`. A rota exige Bearer e uma sessão `WORKING`. Recebe
o ID devolvido no envio do texto pela própria sessão, o JID individual
em `chat` e o novo texto. O motor usa `BuildEdit` para referenciar a
mensagem original e resolve o JID de telefone para o LID do destinatário.

Na instância isolada no Windows, a conta dedicada voltou a `WORKING`
com o vínculo preservado no sexto ciclo. O envio inicial retornou
HTTP 200 e forneceu o ID usado na chamada de edição. A edição pelo JID
de telefone retornou HTTP 204 sem corpo. Victor confirmou que o texto
mudou na mesma mensagem no segundo aparelho.

Texto em branco, ID com espaço e JID de grupo retornaram HTTP 400
`invalid_input`. Depois de `/stop`, o mesmo pedido válido retornou
HTTP 409 `session_not_working`. A instância foi encerrada com o vínculo
preservado no mesmo diretório de dados do sexto ciclo. Passaram
`go test ./...`, `go test -race ./...` e `go vet ./...` no Windows.

O commit `23d592ecaf772f3af2569e53656452070c7cad97` foi publicado em
`origin/main` em 2026-12-04. O hash completo foi confirmado no GitHub.

### Item 2, oitavo ciclo — Apagar para todos em conversa individual

Em 2026-12-04, a pasta canônica recebeu
`POST /sessions/{name}/messages/revoke` e `client.RevokeMessage`. A
rota exige Bearer, a sessão `WORKING` que enviou a mensagem, o ID
original e o JID individual do destinatário. A revogação usa
`BuildRevoke` com a chave de uma mensagem própria. A edição e a
revogação reaproveitam a resolução de JID de telefone para LID.

Na instância isolada no Windows, a conta dedicada voltou a `WORKING`
com o vínculo salvo. O envio de um texto novo devolveu HTTP 200 e o ID
original. Victor confirmou a chegada do texto no segundo aparelho. A
revogação pelo JID de telefone devolveu HTTP 204 sem corpo, e Victor
confirmou que o aviso de mensagem apagada tomou o lugar do texto.

ID com espaço e JID de grupo retornaram HTTP 400 `invalid_input`.
Depois de `/stop`, o mesmo pedido válido retornou HTTP 409
`session_not_working`. A instância foi encerrada com o vínculo
preservado no mesmo diretório de dados do sexto ciclo. Passaram
`go test ./...`, `go test -race ./...` e `go vet ./...` no Windows.

O commit `779bf1f53a50cc0d65e2277861d67cc25298de32` foi publicado em
`origin/main` em 2026-12-04. O hash completo foi confirmado no GitHub.

### Item 3, primeiro ciclo — Template de teste pela Cloud API

Em 2026-12-04, a pasta canônica recebeu
`POST /sessions/{name}/messages/template` e `client.SendHelloWorld`.
O nome da sessão Cloud, a versão Graph, o Phone Number ID e o token
da Meta vêm da configuração do processo. A rota exige a chave Bearer
do Zylpher, recebe o número internacional em `to` e envia
`hello_world` em `en_US`. A resposta `accepted` indica que a Meta
aceitou a solicitação e trouxe um ID `wamid`.

O teste HTTP com a Graph API simulada conferiu URL, autenticação,
template, normalização do número, retorno do ID e falhas do provedor.
O binário isolado foi iniciado com credenciais fictícias e confirmou
HTTP 200 em `/health`, 400 para destinatário inválido, 404 para outra
sessão na rota de templates e 409 ao tentar cadastrar uma sessão com
o nome reservado. Passaram `go test ./...`, `go test -race ./...`
e `go vet ./...` no Windows.

Em uma prova com a Graph API `v25.0`, a Meta aceitou `hello_world`
e devolveu um `wamid`. A entrega ao segundo aparelho segue pendente.
Na última consulta, `health_status` retornou `can_send_message: BLOCKED`.
O próximo teste deve confirmar a entrega após a liberação da conta de teste.

### Item 4, primeira parte — Texto e mídia em grupos

Em 2026-12-01, o checkout público de `0b7194d` recebeu:

- destino `to` com JID de grupo `@g.us`, no formato numérico atual e no
  formato antigo `criador-carimbo`, no texto e na mídia;
- `GET /sessions/{name}/groups`, que devolve só JID e nome, por ordem de
  nome, sem participantes nem telefones;
- erro `404 group_not_found` quando o grupo não existe ou a sessão não
  participa dele;
- `client.ListGroups` no cliente Go regenerado, OpenAPI e README;
- `whatsmeow` atualizado para `189ca997a8a8` (2026-11-30), que inclui a
  correção `7582b2e` de corrida de dados no cache de grupo usado pelo envio.

Nesse ciclo, passaram a ser aceitos os destinos `@g.us`, antes recusados
com `400`. O webhook `message.received` ainda identificava apenas o
autor em `from` para mensagens de grupo.

`gofmt`, `go vet`, testes, detector de corridas e compilação passaram no
Windows e no Debian 13.7. O `govulncheck` não encontrou vulnerabilidades.

Na instância isolada do Debian 13.7 em WSL (porta própria, sem webhook), a
conta pareou por QR. A lista retornou HTTP 200 com oito grupos, incluindo
um JID no formato antigo. Texto e foto PNG com legenda foram enviados ao
grupo de teste com HTTP 200, e o operador confirmou os dois no celular. Um
grupo inexistente retornou `404 group_not_found`. O log da instância não
registrou nomes de grupo, participantes nem telefones.

O WSL encerrou a distribuição depois que o terminal do QR fechou, e a
unidade transitória de prova parou junto. Ela foi iniciada de novo, a
sessão reconectou em `WORKING` e o logout retornou HTTP 200 com `STOPPED`.
A repetição devolveu a mesma resposta e o SQLite da prova ficou com zero
dispositivos. As unidades permanentes continuaram ativas.

A conta pareada participa de grupos reais além do grupo de teste. Confirmar
se ela é mesmo um número dedicado ao robô.

O código, o OpenAPI, o cliente Go e o README foram publicados na `main` do
repositório público. O hash foi conferido no remoto.
[Commit 2b6d934](https://github.com/victor1mor/Zylpher/commit/2b6d934ec8b68e8673b20e549f63f14d6a5bb11e)

### Item 4, segundo ciclo — Origem de mensagens recebidas em grupo

Em 2026-12-07, `message.received` passou a incluir o campo opcional
`payload.group_jid` em texto e mídia de grupo. O JID `@g.us` vem da
conversa do evento e pode ser usado em `to` na mesma sessão para
responder no grupo. Em conversas individuais o campo é omitido.

Os testes conferiram texto, mídia e a omissão no JSON individual.
`go test ./...`, `go test -race ./...`, `go vet ./...` e a compilação
do servidor e do receptor passaram no Windows. OpenAPI e README
documentam o contrato. A regeneração não alterou o cliente Go.

A instância local da prova reutilizou o pareamento da conta dedicada
e voltou a `WORKING`. O receptor respondeu HTTP 204 em `/ready`, e
`GET /sessions/dedicada/groups` identificou o mesmo grupo de teste do
ciclo anterior. O segundo aparelho enviou texto e foto com legenda.
Os dois webhooks assinados e gravados no SQLite do receptor trouxeram
o mesmo `group_jid` e o autor em `from`. O download da foto retornou
HTTP 200, e o tamanho de 80.295 bytes e o SHA-256 corresponderam ao
webhook.

O Zylpher usou o JID do webhook em `to` e a rota de texto retornou
HTTP 200 com ID de mensagem e destino correspondente. Victor
confirmou que a resposta apareceu no mesmo grupo no segundo aparelho.
O `/stop` retornou HTTP 200, a sessão ficou `STOPPED` e o SQLite
preservou um dispositivo pareado.

O commit `d53b4338d84bbb6aa4e231a389fc1ea41a8ac376` foi publicado em
`origin/main` em 2026-12-07 e confirmado no GitHub. `go test ./...`
passou na cópia isolada do conteúdo desse commit.

### Item 4, terceiro ciclo — Detalhes de um grupo por sessão

Em 2026-12-07, a pasta canônica recebeu
`GET /sessions/{name}/groups/{jid}` e `client.GetGroup`. Com Bearer e a
sessão `WORKING`, a rota consulta o JID no WhatsApp e devolve `jid`,
`name`, `only_admins_can_send`, a descrição quando houver e a contagem
quando o WhatsApp informar o total.

A sessão `dedicada` reutilizou o vínculo e consultou o grupo da prova
anterior. O detalhe retornou HTTP 200 com o mesmo JID e nome da listagem,
dois participantes e envio aberto aos membros. A descrição foi omitida.
JID individual retornou 400, sessão ausente retornou `404 not_found`,
grupo ausente retornou `404 group_not_found` e a mesma consulta após
`/stop` retornou `409 session_not_working`. O SQLite preservou um
dispositivo vinculado.

No Windows, passaram `go test -count=1 ./...`, `go test -race ./...`,
`go vet ./...` e a compilação do servidor. OpenAPI e README registram
o contrato e o cliente Go foi regenerado.

### Item 4, quarto ciclo — Criação de grupo

Em 2026-12-07, a pasta canônica recebeu `POST /sessions/{name}/groups`
e `client.CreateGroup`. Com Bearer e uma sessão `WORKING`, a rota cria
um grupo com nome e um participante inicial. HTTP 201 devolve o JID e
o nome do grupo, com o resultado em `participant_added` quando informado.
Se a criação ficar sem confirmação, confira a listagem antes de repetir
o pedido.

Na prova real, a sessão `dedicada` reutilizou o vínculo e criou o grupo
`Zylpher Criacao 07DEZ`. O WhatsApp devolveu HTTP 201 e confirmou a inclusão
da conta do segundo aparelho. A listagem e o detalhe retornaram o mesmo
JID e o detalhe confirmou dois participantes. JID de grupo como participante
retornou 400. Após `/stop`, a rota retornou 409 e o SQLite preservou um
dispositivo vinculado. A exibição no segundo aparelho aguarda confirmação.

No Windows, passaram `go test -count=1 ./...`, `go test -race ./...`,
`go vet ./...` e a compilação do servidor. OpenAPI e README registram
o contrato, e o cliente Go foi regenerado.

A criação de grupos foi publicada em `origin/main` no commit
`e506263853d5a3b8325fbc2954c08a651b38ca7c`. O conteúdo desse commit passou
pelos testes, detector de corridas, `go vet` e compilação em cópia isolada.

### Item 5, primeiro ciclo — Gravação de textos recebidos

Com `ZYLPHER_HISTORY_ENABLED=true`, o adaptador WhatsApp grava novos textos
de conversas individuais e grupos no SQLite da sessão, inclusive sem
webhook. O recurso começa desligado. O SQLite deduplica por dispositivo,
conversa, remetente e ID da mensagem. Uma falha de gravação gera aviso
sem incluir o conteúdo da mensagem no log.

Em 2026-12-08, `TestReceivedTextHistory` usou bancos temporários e eventos
sintéticos. Confirmou ausência da tabela com a configuração padrão, duas
linhas após reabrir o banco (um texto privado e um de grupo), deduplicação
de um evento repetido, isolamento de outra sessão e remoção do histórico
ao excluir o dispositivo de teste. Mensagens próprias, antigas, edições
e legendas ficaram de fora. Desligar a opção preservou as linhas antigas
e impediu novas gravações.
[Teste](internal/engine/whatsapp_history_test.go).

No Windows, passaram `go test -count=1 ./...`, `go test -race ./...` e a
compilação de `./cmd/zylpher`. A prova usou somente bancos temporários.
O próximo ciclo do item 5 é a leitura paginada por sessão e conversa.

### Item 5, segundo ciclo — Consulta paginada de textos recebidos

`GET /sessions/{name}/chats/{jid}/messages` lê o SQLite da sessão
`WORKING` com histórico ativado. Aceita conversas individuais e grupos.
A página traz até 50 textos, com cursor da última mensagem quando houver
mais registros. A chave do cursor usa horário, remetente e ID.

Em 2026-12-09, a prova em SQLite temporário confirmou a migração do índice
no esquema anterior, páginas de 50 e três textos, desempate e isolamento
entre conversas e sessões. O teste HTTP usou um adaptador simulado para
validar a rota e o cliente Go gerado, incluindo cursor inválido ou usado
fora da origem, controles `400`, `401`, `404` e `409` e
`Cache-Control: no-store` na resposta de sucesso.
[Provas da consulta paginada](docs/cobertura.md#consulta-paginada-de-textos-recebidos).

No Windows passaram `go test -count=1 ./...`, `go test -race ./...` e a
compilação de `./cmd/zylpher`. A prova manteve os motores conectados.
O próximo ciclo do item 5 é o filtro por período.

### Item 5, terceiro ciclo — Filtro por período

`GET /sessions/{name}/chats/{jid}/messages` aceita `from` inclusivo e
`to` exclusivo. Cada limite é opcional e usa RFC 3339 com fuso explícito
e até três dígitos fracionários. Nas páginas seguintes, o cursor exige os
mesmos instantes. Cursores emitidos antes deste ciclo continuam válidos
em consultas sem período.

Em 2026-12-09, a prova em SQLite temporário conferiu as duas bordas, os
limites individuais e a passagem de 52 mensagens em páginas de 50 e duas.
O teste HTTP com adaptador simulado e cliente Go gerado confirmou fusos
equivalentes, compatibilidade do cursor anterior e retorno `400` para
limites inválidos ou incompatíveis com o cursor.
[Provas do filtro por período](docs/cobertura.md#filtro-por-período-no-histórico).

No Windows, passaram `go test -count=1 ./...`, `go test -race ./...` e a
compilação de `./cmd/zylpher`. A validação manteve as conexões existentes.
O próximo ciclo do item 5 é a retenção configurável.

### Item 5, quarto ciclo — Retenção configurável

`ZYLPHER_HISTORY_TTL` começa em `0`, que desliga a limpeza. Com o histórico
ativado, aceita prazo de pelo menos `1h`. A limpeza usa um índice por
dispositivo e horário para excluir textos estritamente anteriores ao
limite. Ela roda ao abrir o banco e a cada hora nos bancos já abertos.

Em 2026-12-09, a prova em três bancos SQLite temporários confirmou que
dois bancos perderam um texto vencido cada na abertura. As rodadas com
horário controlado removeram dois textos, depois zero para o mesmo
horário, e mais dois ao avançar um milissegundo. O terceiro banco
preservou o histórico até ser aberto com retenção ativada. A prova
também conferiu o padrão desligado, o catálogo de conversas e o
isolamento por dispositivo.
[Prova em SQLite temporário](docs/cobertura.md#retenção-configurável-do-histórico).

No Windows, passaram `go test -count=1 ./...`, `go test -race ./...` e a
compilação de `./cmd/zylpher`. O próximo ciclo do item 5 é avaliar a
sincronização inicial nos canais compatíveis.

### Item 5, quinto ciclo — Sincronização inicial de textos recebidos

`ZYLPHER_HISTORY_SYNC_ENABLED` começa em `false`. Com as duas opções de
histórico ativadas, o adaptador WhatsApp importa os textos recebidos dos
lotes `INITIAL_BOOTSTRAP` e `RECENT` para a tabela existente. A
importação aplica a retenção e a deduplicação e não dispara webhooks
de recebimento.

Em 2026-12-09, lotes sintéticos em SQLite temporário confirmaram a
gravação de um texto privado, um de grupo e 101 de outra conversa.
O teste repetiu os lotes, reabriu o banco e confirmou as linhas esperadas,
incluindo o texto original recebido ao vivo. O único webhook foi o
da mensagem ao vivo usada como controle. A prova também confirmou as
opções desligadas e a exclusão dos textos vencidos.
[Prova da sincronização inicial](docs/cobertura.md#sincronização-inicial-de-textos-recebidos).

No Windows, passaram `go test -count=1 ./...`, `go test -race ./...` e a
compilação de `./cmd/zylpher`. A prova posterior em sessão isolada confirmou
os lotes reais `INITIAL_BOOTSTRAP` e `RECENT` e a leitura de um texto
histórico pela API.
[Prova com lotes reais](docs/cobertura.md#prova-com-lotes-reais).

## Desempenho e registro das entregas

Cada ciclo registra no checkpoint o escopo entregue, o commit, os testes,
a prova real, as pendências e o próximo passo. O README resume o que está
publicado e aponta para os [resultados de desempenho](docs/desempenho.md).

A [matriz de cobertura](docs/cobertura.md) inventaria as 100 operações
da v1.4.0, três operações adicionais locais e os webhooks. A sequência é medir
e documentar o que já existe, confrontar os fluxos com os do WAHA e da
Evolution API e então priorizar as lacunas no roadmap. A meta é paridade
funcional com implementação própria, auto-hospedada sob Apache-2.0 e
sem cobrança pelo Zylpher.

O comparativo usa Zylpher, WAHA (GOWS) e Evolution API (Baileys). Em
2026-12-07, o Zylpher `e506263` registrou p95 entre 0,403 e 0,767 ms na
listagem de sessões vazias no Windows, em duas execuções de 900 requisições
locais cada. A primeira comparação real rodou em Ubuntu/WSL 2, com 2.700
requisições autenticadas de listagem vazia por motor. O p95 mediano foi
0,677 ms no Zylpher `e506263`, 4,502 ms no WAHA GOWS `2026.11.1` e
9,317 ms na Evolution API Baileys `2.3.8`. O Zylpher teve p95 85,0%
menor que o WAHA e 92,7% menor que a Evolution API nesse cenário.
As imagens, versões e execuções estão no [registro da prova](docs/benchmarks/2026-12-07-sessions-wsl2.json).

Com uma sessão pareada e ativa em cada motor, três séries adicionais
totalizaram 2.700 requisições por motor. O p95 mediano da listagem foi
0,641 ms no Zylpher, 5,006 ms no WAHA e 12,279 ms na Evolution API.
Os catálogos de contatos e conversas apresentaram contagens diferentes.
A prova de 8 de dezembro mediu [409 identificadores de contato e três
conversas lógicas em comum](docs/benchmarks/2026-12-08-contacts-chats-wsl2.json).
[Prova com sessão pareada](docs/benchmarks/2026-12-07-sessions-paired-wsl2.json)

Na consulta do estado pelo nome, o p95 mediano foi de 0,634 ms no
Zylpher, 5,192 ms no WAHA e 6,797 ms na Evolution API. Os três
pareamentos continuaram ativos após 2.700 consultas por motor.
[Prova da consulta de estado](docs/benchmarks/2026-12-07-session-status-wsl2.json)

Com a conta de teste pareada, os três motores retornaram o mesmo grupo.
Em 30 chamadas por motor, o p95 foi de 28,010 ms no WAHA, 107,396 ms no
Zylpher e 603,485 ms na Evolution API. O custo da consulta remota do
Zylpher e o comportamento do armazenamento local do WAHA são pontos
para uma futura prova de cache e atualização de grupos.
[Prova de listagem do grupo](docs/benchmarks/2026-12-07-groups-wsl2.json)

## Validacoes por ciclo

Para mudanca Go:

```powershell
gofmt -w <arquivos-alterados>
go test ./...
go build -o "$env:TEMP\zylpher-check.exe" ./cmd/zylpher
```

Adicionar quando houver concorrencia real:

```powershell
go test -race ./...
```

Para documentacao, executar `git diff --check` e conferir que somente os
arquivos autorizados mudaram.

## Bloco de portas do Zylpher

Em 2026-12-03, o Zylpher adotou o bloco `7360–7369`. A API passou a
usar `127.0.0.1:7360` por padrão, e o receptor local passou a escutar em
`127.0.0.1:7361`. A prova isolada na pasta canônica confirmou HTTP 200
em `/health`, HTTP 204 em `/ready` e HTTP 200 em uma porta alternativa
definida por `ZYLPHER_ADDR`. `go test ./...` passou.

O commit `a25bd1db45227d24bd5719bf58e6ea14bd49c342` foi publicado em
`origin/main` em 2026-12-03 e confirmado como a ponta da branch remota.

## Riscos permanentes

- Clientes nao oficiais podem quebrar quando o protocolo remoto muda.
- Uma dependencia abandonada pode bloquear autenticacao ou mensagens.
- Contas podem sofrer restricoes; usar conta dedicada durante desenvolvimento.
- Credenciais de sessao equivalem a acesso a conta e exigem protecao e backup.
- Reconexao e eventos concorrentes podem corromper estado sem testes de corrida.
- Expor a API sem autenticacao permite controle das contas conectadas.
- Copiar o WAHA inteiro recriaria a complexidade que o Zylpher quer evitar.

## ZYL-2 — isolamento das sessões em 28/12/2026

O [gerenciador](internal/session/manager.go) libera a trava geral enquanto
o motor conecta, consulta o estado ou desconecta. Na mesma sessão, um
segundo início ou uma exclusão durante o início retorna conflito. Parada e
logout aguardam o início sem bloquear as outras sessões. O gerenciador
descarta respostas que ficaram desatualizadas durante a consulta.

Com o [motor de teste](internal/session/manager_test.go#L242), antes da
correção, a segunda sessão ficou bloqueada até o limite de um segundo nos
três cenários. Depois, a listagem, a leitura, o início e a atualização da
segunda sessão terminaram juntos em menos de um segundo por cenário.
O teste manteve a primeira sessão bloqueada até o fim dessas operações.

A revisão da ZYL-2 levou a três correções em `3ab3867`. A nova revisão independente
do intervalo `051b958..3ab3867` não encontrou problemas no escopo.

- Um [aviso repetido](internal/session/manager_test.go#L350) também invalida uma consulta anterior. Antes, a resposta antiga substituiu o estado mais recente em 10 de 10 tentativas. Depois, houve 0 falhas em 200 tentativas de início e atualização.
- Se o motor [disparar um panic](internal/session/manager_test.go#L395), o gerenciador retoma a trava antes de limpar a operação em andamento. O teste recuperou o panic original e voltou a consultar a sessão nos quatro cenários.
- Cada sessão [abre seu banco SQLite](internal/engine/whatsapp_pool_test.go#L15) de forma independente. Com um banco bloqueado, consultar outra sessão e abrir uma terceira levou menos de 1 s no total. A exclusão do banco em abertura retornou conflito. Depois de liberar o banco, a nova tentativa funcionou.

No Windows e no Linux (Ubuntu em WSL), passaram `go test ./...`,
`go test -race ./...` e 100 repetições com `-race` dos testes de isolamento,
início duplicado, pedidos durante o início, resposta atrasada e panic. No Windows
também passaram `go vet ./...` e a compilação do servidor. O `gofmt -l .`
listou cópias locais e arquivos com quebras de linha do Windows. Em uma
cópia limpa do índice Git com LF, os 97 arquivos Go passaram sem diferenças.

A prova de isolamento não usou contas reais. Um envio
travado ainda pode atrasar operações da própria sessão no cliente WhatsApp.

## ZYL-3 — estado e QR durante um envio em 28/12/2026

Enquanto a sessão está vinculada e não foi encerrada, o
[cliente](internal/engine/whatsapp.go#L435) consulta os sinais de conexão
sem esperar pela confirmação de envio. Nessa fase, o QR está indisponível.
Durante o pareamento, a leitura do código continua protegida pela trava.

O [teste de regressão](internal/engine/fakeserver_test.go#L480) reteve a
confirmação por 5 s no servidor de teste. Antes, as duas consultas levaram
5,13 s. Depois, ambas levaram menos de 1 ms nas três repetições com
`-race` no Windows. O limite é 100 ms por consulta. Cada envio terminou
após a confirmação e o servidor recebeu uma única mensagem.

A prova HTTP local reteve a confirmação pelos mesmos 5 s. Na primeira
execução, um dos quatro envios excedeu os 3 s de espera após a confirmação
e houve um aviso de falha ao registrar a atividade da conversa. A causa
ficou em aberto. Na repetição isolada, com os mesmos limites, o estado
(HTTP 200) e o QR indisponível (HTTP 404) responderam em menos de 1 ms nas
quatro consultas. Os envios retornaram HTTP 200 entre 11,7 e 18 ms após a
confirmação.

Passaram `go test ./...` e `go test -race ./...` no Windows e no Linux
(Ubuntu em WSL). No Windows, após falta de memória na execução paralela,
as suítes, `go vet ./...` e a compilação do servidor passaram com um
pacote por vez. A revisão independente do código e do teste ficou sem
achados. Nenhuma conta real foi usada.

A listagem de conversas, o próximo envio, a parada e a desvinculação
da mesma sessão ainda podem aguardar o envio em curso.

## ZYL-4 — resposta após a confirmação de envio em 28/12/2026

O [registro da conversa](internal/engine/whatsapp_chats.go#L50) passou
para segundo plano em texto, mensagens formatadas, mídia, álbum e resposta
a Status. Cada sessão admite uma gravação de envio por vez. O próximo
envio que atualiza o catálogo espera a gravação anterior antes de começar. A
listagem, a desvinculação e o fechamento também aguardam a gravação.

Medições locais no Windows com `-race`, servidor de teste e webhook
desativado. Uma amostra por cenário em cada versão. O servidor reteve a
confirmação por 5 s. Os tempos abaixo vão da liberação dessa confirmação
até o retorno da rota HTTP de envio de texto.

| Cenário | Antes (ms) | Depois (ms) | Registro no catálogo |
| --- | ---: | ---: | --- |
| Banco livre | 43,98 | 1,07 | Sim |
| Escritor por 600 ms | 715,25 | 0,55 | Sim |
| Escritor por 4 s | 2.081,23 | 2,35 | Não, SQLite ocupado |
| Escritor e leitor concorrentes | 2.276,90 | 0,52 | Não, SQLite ocupado |
| Única conexão retida artificialmente | 3.003,08 | 0,52 | Não, prazo esgotado |
| Banco livre ao final | 47,44 | 0,31 | Sim |

Cada tentativa retornou HTTP 200 com uma única mensagem recebida. As seis
medições da ZYL-4 ficaram abaixo de 100 ms. O catálogo foi salvo nos mesmos
três cenários de antes. As falhas registraram duração e causa (`sqlite_5`
ou `timeout`) sem identificadores. O aviso antigo não permite atribuir a
ocorrência original da ZYL-3 a uma causa específica.

O [teste de regressão](internal/engine/whatsapp_chats_test.go#L19) falhou
antes da mudança e passou depois. A revisão independente pediu cobertura
da desvinculação e do fechamento. Após acrescentar o [teste de espera](internal/engine/whatsapp_chats_test.go#L80),
a nova revisão ficou sem achados. Uma prova temporária no Linux também
confirmou que o fechamento aguarda a gravação e que a conversa continua
na lista após reabrir o banco.

Passaram `go test ./...` e `go test -race ./...` no Windows e no Linux
(Ubuntu em WSL), além de `go vet ./...` e compilação do servidor no
Windows. Nenhuma conta real foi usada.

Uma interrupção abrupta do processo ou uma falha de gravação pode deixar
a última atividade fora do catálogo. O envio confirmado não é repetido.

## ZYL-5 — recuperação do catálogo de envios em 28/12/2026

Se o SQLite estiver ocupado ou o prazo de gravação expirar, o
[registro do envio](internal/engine/whatsapp_chats.go#L51) espera 250 ms
e tenta gravar mais uma vez, com novo prazo de 3 s. A segunda tentativa
usa o mesmo trabalho da sessão, o mesmo dispositivo, conversa e horário.
Ela não reenvia a mensagem. O recebimento continua com uma tentativa.

Na prova HTTP local do Windows com `-race`, o servidor de teste reteve a
confirmação por 5 s. Sem webhook, cada envio de texto retornou HTTP 200
e chegou uma única vez. Uma amostra por cenário, medida desde a confirmação.

| Cenário | Resposta HTTP | Resultado do catálogo |
| --- | ---: | --- |
| Banco livre, início e fim | 1,35 ms e 0,55 ms | Gravado na primeira tentativa |
| Escritor por 600 ms | 0,64 ms | Gravado na primeira tentativa |
| Escritor por 4 s | 2,94 ms | Recuperado em 4,03 s |
| Escritor e leitor concorrentes | 0,75 ms | Recuperado em 3,52 s |
| Única conexão retida por 4 s | 0,54 ms | Recuperado em 4,03 s |
| Escritor por 7 s | 1,01 ms | Falha após duas tentativas |

No Linux (Ubuntu em WSL), as três recuperações persistiram após reabrir
o banco. Repetições e registros atrasados preservaram uma única linha com
o horário mais recente. Dispositivo excluído não gerou nova tentativa.
Com a única conexão retida até o fim, o trabalho falhou em 6,28 s. Outra
sessão gravou e consultou o catálogo durante a espera. O aviso registrou
causa e tentativas sem identificadores nem caminho do banco.

Os [testes de regressão](internal/engine/whatsapp_chats_test.go#L19)
falharam antes da correção e passaram depois. Passaram `go test ./...` e
`go test -race ./...` no Windows e no Linux, além de `go vet ./...` e
compilação do servidor no Windows. Revisão independente sem achados.
As provas usaram dados sintéticos e nenhuma conta real.

A recuperação pode prolongar a espera pela listagem, pelo próximo envio
que registra atividade, pela desvinculação e pelo fechamento da sessão.
Uma interrupção abrupta ou a segunda falha ainda pode perder a atualização.

## ZYL-6 — pendências do catálogo de envios em 28/12/2026

Na ZYL-5, o bloqueio de 7 s esgotou as duas tentativas em 4,44 s.
O registro também se perdeu quando o processo saiu com a única conexão
ocupada. Nos dois casos, a reabertura restaurou o dispositivo e nenhuma
atividade. O controle com gravação concluída restaurou uma conversa.

A [fila por sessão](internal/engine/whatsapp_pending.go) usa um arquivo
SQLite separado em WAL com sincronização completa. Depois da confirmação
do WhatsApp, o motor tenta persistir os metadados antes de responder à API.
Conserva o último horário de cada conversa e remove a pendência depois de
atualizar o catálogo. Após as duas tentativas iniciais, o motor continua
em segundo plano com pausas de 1 s até 1 min. A fila também é lida ao
reabrir a sessão. A recuperação nunca envia mensagens.

O [teste de queda](internal/engine/whatsapp_pending_test.go) falhou antes
e passou depois. O processo filho sai sem fechar a sessão enquanto o
catálogo está bloqueado. O processo seguinte recupera a conversa e o
horário originais e esvazia a fila. Também foram verificados o isolamento
entre sessões, a atualização fora de ordem e a limpeza na desvinculação
local, remota e na exclusão.

A primeira revisão independente detectou que a fila ficava inativa após
novo pareamento na mesma instância. O teste reproduziu a falha. Cada
pareamento agora tem seu próprio contexto. O teste passou e a segunda
revisão do código de `6c8c383` terminou sem achados.

Prova HTTP no Windows com `-race` em `6c8c383`. O servidor sintético reteve
a confirmação por 5 s. Sem webhook, os nove envios retornaram HTTP 200
com uma mensagem recebida, uma linha no catálogo e fila vazia ao final
de cada cenário. Uma amostra por cenário. Tempos desde a confirmação.

| Cenário | Resposta HTTP | Tempo total até esvaziar a fila |
| --- | ---: | ---: |
| Banco livre, início | 5,16 ms | 55 ms |
| Escritor por 600 ms | 6,63 ms | 788 ms |
| Escritor por 4 s | 12,64 ms | 4,15 s |
| Escritor e leitor concorrentes | 21,57 ms | 3,67 s |
| Única conexão retida por 4 s | 5,28 ms | 4,07 s |
| Banco livre, fim | 23,67 ms | 85 ms |
| Escritor por 7 s | 13,18 ms | 7,64 s |
| Escritor por 30 s | 11,25 ms | 46,00 s |
| Escritor por 60 s | 4,89 ms | 79,65 s |

Em Linux (Ubuntu no WSL), um bloqueio da própria fila provocou o aviso
e o retorno em 54,42 ms. O catálogo recebeu o registro diretamente.
O banco da fila, o WAL e a memória compartilhada estavam com modo `0600`
no sistema de arquivos do Linux. Se a fila não gravar e o processo cair
antes de atualizar o catálogo, ainda pode haver perda de atividade.
O catálogo pode ficar desatualizado até a próxima tentativa.

Passaram `go test ./...` e `go test -race ./...` no Windows e no Linux,
além de `go vet ./...` e compilação do servidor no Windows. As provas
usaram dados sintéticos e nenhuma conta real.

## ZYL-7 — operações da mesma sessão em 28/12/2026

Em `ef1592e`, a [fila da sessão](internal/engine/whatsapp_pending.go)
assumiu a atualização do catálogo desde a primeira tentativa. Só a
gravação direta de emergência, usada quando não é possível confirmar a
persistência na fila, ainda exige espera. A [listagem](internal/engine/whatsapp_chats.go)
lê primeiro as pendências do pareamento e depois o catálogo. A fila só
remove um registro depois de gravá-lo no catálogo. Assim, uma transferência
durante a leitura pode aparecer nas duas consultas. A lista conserva o
horário mais recente por conversa e desempata pelo JID.

Na primeira prova HTTP, com o catálogo bloqueado por 30 s, a fila indicou
erro de gravação, mas a linha estava presente. A lista demorou 4,35 s e
a fila não esvaziou no prazo da prova. Em `eec4407`, o motor confere se
a atividade já está salva após um erro e sempre sinaliza a fila. O
[teste de regressão](internal/engine/whatsapp_pending_test.go) reproduziu
o estado com a linha persistida e o processamento em espera. Falhou antes e
passou três vezes seguidas depois.

Com leitura e escrita concorrentes, uma repetição ainda levou 3,45 s para
listar após uma confirmação lenta. Em `42f632d`, o prazo de 75 ms limita
a aquisição da conexão. O SQLite limita a 50 ms a espera por outro
escritor. Uma sincronização em disco já iniciada pode demorar mais.
Em prova sintética no Linux, uma operação SQL deliberadamente lenta
prolongou a gravação na fila para 4,66 s. A listagem seguinte levou
2,07 ms e exibiu a pendência. O teste de regressão passou novamente
três vezes seguidas. A revisão independente do delta final desde
`6625d28` terminou sem achados.

### Comparação com a ZYL-6

Uma amostra por cenário com servidor sintético e detector de concorrência.
Na listagem, um escritor reteve o banco por 7 s. A ZYL-6 devolveu a lista
vazia. A ZYL-7 exibiu a conversa uma vez, ainda pendente.

| Operação | ZYL-6 | ZYL-7 |
| --- | ---: | ---: |
| Listagem no Windows | 4,38 s | 32,43 ms |
| Listagem no Linux (WSL) | 4,29 s | 11,96 ms |
| Início da preparação do envio no Linux com a única conexão ocupada | 6,25 s | 0,054 ms |

No último caso, o teste parou antes do acesso ao banco pelo próprio envio.
Em outra prova no Linux, o segundo envio completo levou 10,11 ms com o
escritor ativo. O servidor recebeu duas mensagens em dois envios.
Com pendência, a desvinculação após liberar a conexão levou 120,98 ms e
o fechamento com a conexão ocupada levou 50,13 ms.

### Prova HTTP da ZYL-7 no Windows

No código revisado em `42f632d`, com `-race`, o servidor sintético reteve
a confirmação por 5 s. Foram nove cenários, com três amostras de leitura
e escrita concorrentes e uma nos demais. Nos onze envios, houve HTTP 200,
uma mensagem, uma linha no catálogo e fila vazia ao final. Nas dez consultas
com conexão de leitura disponível, a conversa apareceu exatamente uma vez
com o registro ainda na fila. Todas as consultas ficaram abaixo de 100 ms.

| Cenário | Resposta após confirmação | Listagem | Tempo total até esvaziar a fila |
| --- | ---: | ---: | ---: |
| Banco livre, início | 4,43 ms | 3,82 ms | 35 ms |
| Escritor por 600 ms | 9,28 ms | 2,54 ms | 792 ms |
| Escritor por 4 s | 5,52 ms | 60,25 ms | 4,13 s |
| Escritor e leitor concorrentes, três amostras | 3,71 a 6,29 ms | 7,17 a 26,19 ms | 3,53 a 3,60 s |
| Única conexão retida por 4 s | 4,07 s | Sem conexão para leitura | 4,24 s |
| Banco livre, fim | 7,35 ms | 3,36 ms | 91 ms |
| Escritor por 7 s | 13,11 ms | 39,55 ms | 7,16 s |
| Escritor por 30 s | 148,01 ms | 24,05 ms | 41,41 s |
| Escritor por 60 s | 4,41 ms | 3,23 ms | 75,29 s |

Essa execução simultânea às suítes completas falhou no limite adicional
de 100 ms para a resposta de envio em dois casos. Na repetição isolada,
com o mesmo código, a resposta com a única conexão retida levou
533,46 ms, 9,10 ms e 3,45 ms. Na amostra lenta, o rastreamento mostrou
`FlushFileBuffers` durante a confirmação do WAL. Com o escritor por 30 s,
as respostas levaram 4,48 ms e 8,08 ms e as consultas 22,35 ms e 17,29 ms.
Nas cinco repetições, a fila esvaziou, com uma mensagem por envio e uma
linha por conversa. O limite de 100 ms para listar com leitura disponível
foi atendido. A resposta de envio ainda depende da sincronização do disco.

Uma execução intermediária no Linux falhou durante a correção do prazo.
No código final passaram `go test ./...` e `go test -race ./...` no Windows
e no Linux, além de `go vet ./...` e compilação do servidor no Windows.
As provas usaram dados sintéticos e nenhuma conta real.

## ZYL-8 | Aviso de gravação lenta em 28/12/2026

A [fila de envios](internal/engine/whatsapp_pending.go#L104) emite o aviso
`slow WhatsApp chat queue write` quando inserir ou atualizar uma pendência
leva mais de 100 ms. O campo `duration` mede o comando SQL, incluindo a
sincronização em disco. A espera pela conexão e a atualização posterior do
catálogo ficam fora da medição. O SQLite continua em WAL com `synchronous=FULL`.

O [teste](internal/engine/whatsapp_pending_test.go#L22) atrasou a confirmação
do SQLite com relógio virtual. Com 100 ms exatos não houve aviso. Com 1 ns
a mais houve um único aviso, só com a duração. O teste falhou antes da mudança
e detectou duas falhas introduzidas em cópias temporárias, uma no limite e
outra que expunha o contato.

No Windows e no Linux em WSL passaram as suítes comum e com `-race`, além
de dez repetições do novo teste com `-race` em cada sistema. No Windows
também passaram `go vet ./...` e a compilação do servidor. A revisão
independente ficou sem achados. A prova usou dados sintéticos.

## ZYL-9 | Bloqueios do SQLite e gravação de emergência em 28/12/2026

Antes do envio, o Zylpher repete a leitura do prazo das mensagens temporárias
uma vez em `SQLITE_BUSY`, com até 500 ms adicionais. Um bloqueio persistente
impede o envio. Depois da confirmação, a espera pela conexão da fila passa
de 75 ms para 1 s. A gravação mantém WAL e `synchronous=FULL`. Se precisar
gravar diretamente no catálogo, o próprio envio aguarda o fim da tentativa.
Apenas a atualização local pode ser repetida. Se ambos os bancos falharem,
a atividade pode faltar mesmo com a mensagem confirmada.

### Comparação com a ZYL-8 em `ee92afb`

Por sistema, foram 120 envios com pausas de 650 ms, 120 em grupos de dez
com pausas de 50 ms dentro do grupo e 650 ms entre grupos, e 120 registros
após confirmação simulada. Na recuperação, cada lote de 40 começou com
o catálogo bloqueado por 4 s. Os envios usaram 12 conversas e servidor
local. Os aquecimentos e o controle positivo de 125 ms ficaram fora da conta.
A tabela mostra avisos acima de 100 ms por gravações na fila e a duração
de cada cenário, incluindo as pausas e a espera pelo esvaziamento da fila.

| Sistema e cenário | Avisos ZYL-8 | Avisos ZYL-9 | Tempo ZYL-8 | Tempo ZYL-9 |
| --- | ---: | ---: | ---: | ---: |
| Windows, regular | 3/120 | 7/120 | 84,06 s | 89,66 s |
| Windows, rajadas | 3/117 | 0/120 | 27,99 s | 15,55 s |
| Windows, recuperação | 3/120 | 0/120 | 36,94 s | 24,61 s |
| Linux em WSL, regular | 4/118 | 1/120 | 86,17 s | 78,87 s |
| Linux em WSL, rajadas | 0/120 | 0/120 | 16,14 s | 13,84 s |
| Linux em WSL, recuperação | 0/120 | 0/120 | 18,23 s | 18,65 s |
| **Total** | **13/715 (1,82%)** | **8/720 (1,11%)** | **269,53 s** | **241,18 s** |

As cinco emergências da ZYL-8 ocorreram antes do comando SQL por falta
de conexão. Na ZYL-9 foram zero em 720 operações. O servidor recebeu
480 mensagens em 480 envios. As filas esvaziaram e todos os horários finais
conferiram. O pico caiu de 1.616 para 623 ms. As gravações acima de 500 ms
passaram de uma para três. O aviso mede apenas a gravação na fila. A espera pela
conexão fica fora dele.

Em uma repetição separada dos 120 envios regulares no Windows, houve
zero avisos em 78,50 s. A espera acumulada pela conexão da fila, incluindo
o processamento em segundo plano, foi de 0,54 ms. A variação entre rodadas
impede atribuir a diferença de velocidade à mudança. Os números da tabela
usam a primeira rodada da ZYL-9. Na ZYL-8, a série regular do Linux foi
repetida após um bloqueio antes do envio.

### Provas de falha e recuperação

Antes da correção, os testes reproduziram o bloqueio da leitura do prazo,
o retorno antes da gravação de emergência e a perda da atividade ao encerrar
o processo com a conexão da fila ocupada. Nos dois sistemas, com o prazo
normal de 2 s do SQLite e um bloqueio exclusivo, a ZYL-9 suspendeu o envio
quando o bloqueio persistiu. Ao liberar o banco após 2,23 s, houve um único
envio. O teste de regressão conferiu a duração de 24 horas na mensagem.

Em outra prova, a exclusão da pendência anterior segurou a conexão por
250 ms. Ao encerrar o processo imediatamente após o retorno, a nova
atividade estava na fila. Com a conexão indisponível por mais de 1 s,
a atividade já estava no catálogo. As provas usaram bancos temporários,
sem conta real nem corte físico de energia.

Com as duas conexões retidas até esgotar as tentativas, a confirmação
voltou como `sent` após 7,27 s no Windows e 7,25 s no Linux. Houve uma
mensagem por envio e o aviso de falha após duas tentativas no catálogo.
A atividade ficou ausente, como esperado nessa condição. O teste conferiu
`synchronous=2` (`FULL`) nos dois bancos.

Passaram `go test ./...` e `go test -race ./...` nos dois sistemas.
No Windows, também passaram `go vet ./...` e a compilação do servidor.
A revisão independente do código terminou sem achados.

## Registro de checkpoint

| Data | Fase | Estado | Commit | Proximo ciclo |
| --- | --- | --- | --- | --- |
| 2026-07-10 | 0 | Concluida | `0d1e144` | 1.1 - decidir motor Go |
| 2026-07-10 | 1.1 | Concluida: `whatsmeow` aprovado | - | 1.2 - prova isolada |
| 2026-07-10 | 1.2 | Concluida: QR e reconexao persistida | - | 2.1 - contrato minimo do engine |
| 2026-07-10 | 2.1 | Concluida: contrato e adaptador real | - | 2.2 - estados da sessao |
| 2026-07-10 | 2.2 | Concluida: ciclo de vida real validado | - | 2.3 - QR e consulta individual |
| 2026-07-10 | 2.3 | Concluida: QR local e reconexao validados | - | 3 - envio real de texto |
| 2026-07-10 | 3.1 | Concluida: telefone E.164 normalizado na API | - | 3.2 - converter telefone para identificador WhatsApp |
| 2026-07-10 | 3.2 | Concluida: telefone convertido em JID WhatsApp | - | 3.3 - enviar texto usando a sessao indicada |
| 2026-07-10 | 3.3 | Concluida: texto enviado pelo cliente WhatsApp | - | 3.4 - retornar resultado real do envio |
| 2026-07-10 | 3.4 | Concluida: resultado real retornado pelo endpoint | - | 3.5 - mapear falhas de envio |
| 2026-07-10 | 3.5 | Concluida: falhas de envio mapeadas para HTTP | - | 3.6 - disparar webhook apos aceite |
| 2026-07-10 | 3.6 | Concluida: webhook restrito a envio aceito | - | 3.7 - testar contrato e validar conta dedicada |
| 2026-07-10 | 3.7 | Concluida: fake coberto e envio real aceito | - | confirmar recebimento e encerrar Fase 3 |
| 2026-07-10 | 3 | Concluida: envio aceito e recebido manualmente | - | Fase 4 - recebimento e webhooks |
| 2026-07-10 | 4.1 | Concluida: modelo de mensagem recebida | - | 4.2 - ignorar eventos sem texto |
| 2026-07-10 | 4.2 | Concluida: eventos sem texto ignorados no conversor | - | 4.3 - definir e testar eventos |
| 2026-07-10 | 4.3 | Concluida: contratos de eventos definidos e testados | - | 4.4 - entregar eventos com timeout |
| 2026-07-10 | 4.4-4.6 | Concluida: entrega com timeout, assincrona no engine e log seguro | - | 4.7 - avaliar deduplicacao |
| 2026-07-10 | 4.7 | Concluida: deduplicacao adiada sem evidencia de repeticao | - | validar recebimento real e encerrar Fase 4 |
| 2026-07-10 | 4 | Concluida: recebimento real gerou um webhook unico | - | 5.1 - isolar cliente real por sessao |
| 2026-07-10 | 5.1-5.2 | Concluida: cliente e credenciais isolados por sessao | - | 5.3 - recarregar sessoes persistidas |
| 2026-07-10 | 5.3 | Concluida: recarga persistida ja coberta pelo manager | - | 5.4 - reconectar sessoes antes ativas |
| 2026-07-10 | 5.4 | Concluida: reconexao ativa limitada a 30 segundos | - | 5.5 - tratar falhas de conexao |
| 2026-07-10 | 5.5 | Concluida: eventos remotos persistem estado seguro | - | 5.6 - shutdown de todos os clientes |
| 2026-07-10 | 5.6 | Concluida: shutdown fecha todos os clientes | - | 5.7 - provar duas sessoes simultaneas |
| 2026-07-10 | 5.7 | Concluida: `default` e `second` simultaneamente `WORKING` | - | 5.8 - executar race detector |
| 2026-07-10 | 5.7 | Concluida: envio cruzado e recuperacao apos reinicio sem QR | - | 5.8 - executar race detector em ambiente com CGO |
| 2026-07-11 | 6.1 | Concluida: bind padrao restrito ao loopback | - | 6.2 - exigir chave de API |
| 2026-07-11 | 6.2-6.3 | Concluida: Bearer obrigatorio e comparacao constante de hashes | - | 6.4 - limitar body e validar nomes |
| 2026-07-11 | 6.4 | Concluida: body limitado a 64 KiB e nomes restritos | - | 6.5 - auditar logs sensiveis |
| 2026-07-11 | 6.5-6.7 | Concluida: logs seguros, HMAC e dados restritos | - | 6.8 - documentar TLS e exposicao |
| 2026-07-11 | 6.8-6.9 | Concluida: TLS e rate limit delegados ao proxy remoto | - | 5.8 - executar race detector |
| 2026-07-11 | 7.2-7.5 | Concluida: usuario, diretorios, env e unidade systemd documentados | - | 7.1 - validar no Debian 13 |
| 2026-07-11 | 7.7-7.8 | Concluida: backup, restauracao, firewall e proxy documentados | - | 7.1 - validar no Debian 13 |
| 2026-07-11 | 5.8 | Concluida: race detector passou na CI Linux | `7bf2cdf` | validar perda real de rede |
| 2026-07-11 | 8.1, 8.5 | Concluida: validacoes e CI Linux verdes | `7bf2cdf` | concluir Fases 5 e 7 |
| 2026-07-11 | 8.4 | Concluida: Apache-2.0 adotada, compativel com dependencia MPL-2.0 | - | validar Debian 13 |
| 2026-07-11 | 8.3 | Concluida: instalacao, seguranca e limites documentados | - | validar Debian 13 |
| 2026-07-11 | 8.2 | Concluida: Bearer, HMAC e duas sessoes validados ponta a ponta | - | validar Debian 13 |
| 2026-07-11 | 7.1 | Concluida: build, testes, race e unidade verificados no Debian 13 | `d738023` | validar lifecycle em host systemd |
| 2026-07-11 | 8.6 | Concluida: refs publicaveis sem segredo, QR, banco ou telefone real | - | validar lifecycle em host systemd |
| 2026-07-11 | 7.6 parcial | Concluido: start, health, restart e stop via systemd | `b310c8a` | validar reboot e perda de rede |
| 2026-07-11 | 5 | Concluida: duas sessoes recuperaram perda real de rede no Debian 13 | - | Fase 7 - validar reboot |
| 2026-07-11 | 7.6 parcial | Concluido: perda de rede isolada e recuperacao das duas sessoes | - | validar reboot do host |
| 2026-07-14 | 7 | Concluida: boot iniciou servico, health e duas sessoes `WORKING` sem QR | - | validar no uso cotidiano |

Ao concluir um ciclo, adicionar uma linha com data, resultado, commit se houver
e exatamente um proximo ciclo. Nao marcar uma fase concluida sem cumprir seu
criterio de aceite.
| 2026-10-27 | 9 | Concluida no codigo: midia nos dois sentidos, Go 1.27.3 | - | prova real com a conta dedicada |
| 2026-11-18 | 9 | Recebimento limitado e roteiro de prova preparado | - | executar a prova de foto e voz com a conta dedicada |
| 2026-11-18 | 9 | Foto e voz validadas nos dois sentidos com a conta dedicada | `c0fa741` + ajustes locais | preparar o roteiro de instalacao publica |
| 2026-11-18 | 8 | README validado em Debian 13.7 com systemd, pareamento real e reconexao | `c0fa741` + ajustes locais | revisar o conteudo que ficara publico |
| 2026-11-18 | 9 | Destino do webhook aceito em texto e midia, incluindo `@lid`. Testes e prova real de resposta em texto e imagem aprovados | - | entrega persistente dos webhooks |
| 2026-11-18 | 10 | Fila SQLite, retentativas e recuperacao apos reinicio validadas com receptor local | - | avaliar observabilidade das entregas |
| 2026-11-18 | 10 | Metricas Prometheus da fila autenticadas, com testes de retentativa, migracao e isolamento por receptor | - | avaliar contrato OpenAPI |
| 2026-11-18 | 11 | Contrato OpenAPI 3.1 com 12 operacoes e tres eventos, validado pelo esquema oficial e por testes HTTP | - | validar consumo do contrato em um cliente gerado |
| 2026-11-18 | 11 | Cliente Go gerado e validado nas 12 operacoes, com geracao reproduzivel e testes HTTP | - | validar o cliente gerado contra o servico instalado no Debian 13 |
| 2026-11-19 | 11 | Cliente Go validado contra o servico no Debian 13.7, incluindo persistencia apos reinicio via systemd | - | validar o consumo do cliente em outro modulo Go |
| 2026-11-19 | 11 | Cliente consumido de outro modulo Go com `replace` local, cache vazio e chamadas HTTP validadas | - | avaliar instalacao do cliente a partir do Git privado |
| 2026-11-19 | 11 | Download autenticado do cliente pelo Git privado validado com `replace` remoto e cache vazio | - | avaliar caminho canonico Go e compatibilidade dos consumidores |
| 2026-11-19 | 11 | Caminho canonico validado em branch privada com `go get` na pseudo-versao do candidato, incluindo testes dos consumidores atuais | `8812fd6` (prova) | decidir quando promover o caminho canonico e coordenar a versao com os consumidores |
| 2026-11-19 | 11 | Caminho canonico promovido no `main`, com instalacao direta preparada para `v1.2.0` e teste de compatibilidade | - | acompanhar a adocao do import canonico pelos consumidores |
| 2026-11-19 | 10 | Fila da v1.2.0 acompanhada por 20 minutos com consumidor SQLite. 60 eventos gravados e fila drenada apos a parada do receptor | `81ec19b` (binario) | repetir com o consumidor da integracao quando estiver disponivel |
| 2026-11-19 | 10 | Texto, foto e voz reais persistidos com HMAC, retentativas e fila vazia | `81ec19b` (binario) | investigar estado WORKING depois de parar uma sessao pareada |
| 2026-11-19 | 2 | `/stop` manteve `STOPPED` na API e em disco, e `/start` reconectou a conta dedicada sem novo QR | `d000fa3` (binário) | acompanhar a correção na integração que usa a v1.2.1 |
| 2026-11-19 | 2 e 10 | Serviço instalado no WSL atualizado para a v1.2.1. Parada e reconexão reais confirmadas, com 10 webhooks gravados e fila drenada | `604a68f` (binário) | validar com o receptor da integração quando estiver configurado |
| 2026-11-19 | 10 | Receptor SQLite habilitado no WSL. Dois webhooks da v1.2.1 confirmados, com fila drenada após uma interrupção do receptor | `f16a2e0` (receptor) | acompanhar o uso da integração com mensagens reais |
| 2026-11-19 | 9 e 10 | Texto, foto e voz reais confirmados no receptor permanente do WSL, com SHA-256 conferido e fila sem falhas | `604a68f` (emissor), `f16a2e0` (receptor) | acompanhar a entrega na operação contínua |
| 2026-11-19 | 10 | Operação contínua no WSL por 7 min 32 s, com duas mensagens reais persistidas e fila zerada em 230 leituras | `604a68f` (emissor), `f16a2e0` (receptor) | acompanhar a fila no uso habitual |
| 2026-11-20 | 8 | Go 1.27.4 selecionado para a v1.2.2. Testes, detector de corridas, `go vet` e análise de vulnerabilidades passaram | - | validar a instalação da candidata a partir de um clone limpo |
| 2026-11-20 | 8 | Instalação da candidata validada em Debian 13.7 no WSL a partir de um clone limpo. Webhook assinado, persistência após reinício e fila zerada confirmados | `218967d` (binários) | preparar as notas da v1.2.2 |
| 2026-11-20 | 8 e 11 | [Notas da v1.2.2](docs/releases/v1.2.2.md) e tag anotada no Git privado. `go get` sem versão selecionou a v1.2.2 em um módulo limpo com cache vazio. `go mod tidy` e os testes HTTP do consumidor passaram | `534acfe` (tag) | revisar as referências internas antes de avaliar a abertura do repositório |
| 2026-11-27 | 9 e 10 | Prova real da v1.2.9 em WSL concluída. Texto, foto e voz persistidos no receptor permanente, anexos verificados e fila zerada | `1817ce2` (tag pública) | manutenção conforme demanda |
| 2026-11-27 | 1A | Concluído. Logout, OpenAPI e cliente Go validados. Debian 13 em WSL confirmou HTTP 200, SQLite sem vínculo, repetição, persistência e novo QR. Lista do WhatsApp confirmada vazia no celular | `0b7194d` | 1B — exclusão da sessão e dos dados dela, mediante autorização |
| 2026-12-01 | 4 (parte 1, antecipada) | Texto e mídia em grupos e `GET /sessions/{name}/groups`. Testes, race, vet e govulncheck verdes no Windows e no Debian. Texto e foto confirmados no grupo de teste. Logout da prova com SQLite sem vínculo | `2b6d934` | 1B — exclusão da sessão e dos dados dela, mediante autorização |
| 2026-12-02 | 1B | Concluído e publicado em `origin/main`. Exclusão persistiu após reinício no Windows e no Debian 13.7. A sessão de controle preservou cadastro, SQLite, mídia e webhooks | `a6a0fd1` | 2 — conversas e contatos, mediante autorização |
| 2026-12-02 | 2, listagem de contatos | Implementada localmente. Isolamento confirmado em teste HTTP e `409` confirmado também em um processo isolado | - | Validar a listagem e o isolamento com a conta dedicada e o segundo aparelho |
| 2026-12-03 | 2, listagem de contatos | Concluída e publicada em `origin/main`. Contato do segundo aparelho identificado, listas conferidas contra os dois bancos e HTTP 409 na sessão parada com a sessão de controle em HTTP 200 | `58ecb7c` | Consulta de conversas, mediante autorização |
| 2026-12-03 | 2, consulta de conversas | Publicada em `origin/main`. Conversa individual, isolamento e persistência confirmados com duas contas. O grupo em comum apareceu nas duas listas com o mesmo horário antes e depois do reinício. A sessão parada retornou 409 e os logouts limparam os catálogos | `2582a0f` | Validação de números, mediante autorização |
| 2026-12-03 | Portas | Publicadas em `origin/main`. Padrões 7360 e 7361 confirmados com os binários em execução. Override da API e suíte Go validados | `a25bd1d` | Validação de números, mediante autorização |
| 2026-12-03 | 2, validação de números | Implementada localmente. HTTP 400 e 409 confirmados no binário isolado. Respostas positiva, negativa e falha externa cobertas com motor simulado | - | Confirmar os dois números no WhatsApp com a conta dedicada conectada |
| 2026-12-04 | 2, validação de números | Publicada em `origin/main`. A conta dedicada recebeu HTTP 200 com `registered: true` para o segundo aparelho e `registered: false` para o número fictício. HTTP 400 e 409 confirmados na mesma instância | `c41ae5f` | Marcar mensagens como lidas, mediante autorização |
| 2026-12-04 | 2, recibo de leitura individual | Publicado em `origin/main`. HTTP 204 e leitura confirmada no segundo aparelho. HTTP 400 para ID vazio e JID de grupo. HTTP 409 após parar a conta dedicada | `4bbbc74` | Enviar presença, mediante autorização |
| 2026-12-04 | 2, presença individual | Publicada em `origin/main`. HTTP 204 em `composing` e `paused`. Indicador apareceu e sumiu no segundo aparelho. HTTP 400 para estado inválido ou grupo e HTTP 409 após parar a sessão | `4131031` | Arquivar conversas, mediante autorização |
| 2026-12-04 | 2, arquivamento individual | Publicado em `origin/main`. HTTP 204 ao arquivar e desarquivar, com efeito confirmado no celular. Arquivamento persistiu após reiniciar. HTTP 400 para entrada inválida e 409 após parar a sessão. Pareamento preservado | `14881af` | Editar mensagens, mediante autorização |
| 2026-12-04 | 2, edição de texto individual | Publicada em `origin/main`. HTTP 204 e texto substituído na mesma mensagem no segundo aparelho. HTTP 400 para entrada inválida e 409 após parar a sessão. Pareamento reutilizado e preservado | `23d592e` | Apagar mensagens, mediante autorização |
| 2026-12-04 | 2, apagar para todos em conversa individual | Publicado em `origin/main`. HTTP 204 e aviso de mensagem apagada confirmado no segundo aparelho. HTTP 400 para ID inválido ou JID de grupo e HTTP 409 após parar a sessão. Pareamento reutilizado e preservado | `779bf1f` | Item 3, WhatsApp Business Cloud API, mediante autorização |
| 2026-12-04 | 3, template de teste Cloud API | Implementado e testado com a Graph API simulada. Sessão por configuração exercitada no binário isolado | - | Confirmar `wamid` da Meta e chegada no segundo aparelho |
| 2026-12-04 | 3, template de teste Cloud API | O Zylpher recebeu HTTP 200 e um `wamid`. A consulta de status da Meta retornou `BLOCKED` | - | Confirmar a entrega quando a conta de teste estiver liberada |
| 2026-12-07 | 4, origem de mensagens recebidas em grupo | Validado e publicado em `origin/main`. Texto e foto chegaram com o mesmo `group_jid`. A resposta retornou HTTP 200 e apareceu no mesmo grupo no segundo aparelho. Pareamento preservado | `d53b433` | Retomar o primeiro ciclo da Cloud API após a decisão da Meta |
| 2026-12-07 | 4, detalhes de um grupo | Validado localmente no grupo de teste. JID e nome conferiram com a lista, a contagem retornou dois participantes e a parada preservou o vínculo | - | Retomar o primeiro ciclo da Cloud API após a decisão da Meta |
| 2026-12-07 | 4, criação de grupo | Publicada em `origin/main`. Criação e inclusão confirmadas pelo WhatsApp, JID conferido na listagem e no detalhe, com vínculo preservado | `e506263` | Confirmar a exibição do grupo no segundo aparelho |
| 2026-12-07 | Desempenho | Linha de base medida no binário `e506263` e protocolo de comparação documentado em `docs/desempenho.md` | - | Rodar a listagem de sessões com Zylpher, WAHA e Evolution API no mesmo host |
| 2026-12-07 | Desempenho | Comparação autenticada de sessões vazias concluída no mesmo Ubuntu/WSL 2. p95 mediano de 0,677 ms no Zylpher, 4,502 ms no WAHA e 9,317 ms na Evolution API | - | Medir listagem dos mesmos grupos com a conta dedicada pareada nos três |
| 2026-12-07 | Desempenho | Sessão ativa e grupo real medidos nos três motores. O WAHA teve menor p95 na listagem de grupos e o Zylpher na listagem de sessões. Pareamentos preservados | - | Validar envio de texto nos três motores no grupo de teste |
| 2026-12-07 | Desempenho | Uma mensagem sintética por motor no mesmo grupo. As três APIs retornaram HTTP 2xx com ID. As três mensagens foram encontradas no histórico do WAHA e confirmadas no celular de teste. Pareamentos preservados | - | Medir a consulta do estado de uma sessão ativa |
| 2026-12-07 | Desempenho | Estado da sessão ativa confirmado em 2.700 consultas por motor. p95 mediano de 0,634 ms no Zylpher, 5,192 ms no WAHA e 6,797 ms na Evolution API. Pareamentos preservados | - | Validar o envio de mídia ao grupo de teste |
| 2026-12-07 | Desempenho | Mesmo PNG enviado pelos três motores ao grupo de teste. As APIs retornaram HTTP 2xx com ID e o operador abriu as três imagens no celular. Pareamentos preservados | - | Medir o preparo de sessões descartáveis até o QR |
| 2026-12-07 | Desempenho | Criação, QR e exclusão comprovados em contêineres descartáveis nos três motores. Parada confirmada no Zylpher e no WAHA. Pareamentos originais preservados | - | Medir a consulta de número na conta de teste |
| 2026-12-07 | Desempenho | Cadastro do próprio número de teste confirmado em 30 consultas por motor. Menor p95 na Evolution API, 12,719 ms, seguida de Zylpher, 94,443 ms, e WAHA, 99,414 ms. As três sessões permaneceram ativas | - | Comparar os fluxos de conversa individual com duas contas de teste |
| 2026-12-07 | Desempenho | Envio, edição e revogação de um texto de teste por motor em conversa individual. Três edições e três revogações confirmadas no celular. Sondas autenticadas do Zylpher validadas no mesmo ambiente | - | Provar presença, arquivamento e recibo de leitura em conversa individual |
| 2026-12-07 | Desempenho | Recibo real do Zylpher confirmado no celular. Presença aceita pelos três motores. Arquivo e retorno ao estado anterior confirmados no cache do Zylpher. Arquivamento na Evolution API pendente de confirmação independente. Pareamentos ativos | - | Preparar rodada de webhooks e anexos com receptor local |
| 2026-12-07 | Desempenho | Receptor isolado armazenou `session.status` assinado no estado `STARTING`. Fila vazia, zero falhas e pareamentos originais preservados. A conta principal informou limite de aparelhos | - | Parear a instância isolada com a segunda conta de teste e provar os eventos de mensagem e anexos |
| 2026-12-07 | Desempenho | Instância extra pareada à conta principal de teste. Receptor confirmou `session.status` em `WORKING` e `message.sent` com o ID e destino esperados. Detalhe do grupo retornou HTTP 200 e dois participantes | - | Confirmar `message.received` e o ciclo do anexo enviado pela segunda conta |
| 2026-12-07 | Desempenho | Detalhe do mesmo grupo medido em 30 requisições por motor. Menor p95 no WAHA GOWS, 6,217 ms, seguido pelo Zylpher local, 167,007 ms, e Evolution API, 550,774 ms | - | Confirmar `message.received` e o ciclo do anexo enviado pela segunda conta |
| 2026-12-07 | Desempenho | `message.received` assinado confirmado para documento sintético sincronizado e para JPEG enviado pela segunda conta ao grupo. Download HTTP 200 com SHA-256 íntegro, exclusão HTTP 204 e consulta posterior HTTP 404 nos dois casos. Pareamentos preservados | - | Medir tempos de entrega dos webhooks e provar recuperação após falha |
| 2026-12-07 | Desempenho | Webhooks de envio medidos em 12 amostras por motor. Zylpher p50/p95 de 329,43/514,37 ms, Evolution API 499,91/511,63 ms. Retentativa confirmada nos dois, com fila do Zylpher zerada e configuração da Evolution restaurada. Pareamentos preservados | - | Medir WAHA em uma sessão isolada preparada com webhook |
| 2026-12-08 | Desempenho | WAHA GOWS isolado medido em 12 envios. p50/p95 de 170,65/255,59 ms até observar o registro. Evento assinado aceito 2,01 s após o HTTP 503. Os cinco pareamentos continuaram ativos | - | Marcar as lacunas de cobertura que ainda dependem de prova equivalente |
| 2026-12-08 | Desempenho | Criação de um grupo por motor com as mesmas duas contas. HTTP 201 em 874,27 ms no Zylpher, 1.362,72 ms no WAHA e 1.000,66 ms na Evolution API. Os três grupos apareceram na sessão da segunda conta e os cinco pareamentos seguiram ativos | - | Preparar carga equivalente para medir contatos e conversas |
| 2026-12-08 | Desempenho | Catálogos medidos em 120 requisições por operação e motor. Carga comum de 409 identificadores de contato e três conversas lógicas. Menor p95 no Zylpher em ambos. Evolution API descartável com carga em memória e cinco pareamentos preservados | - | Validar outro tipo de mídia com o mesmo arquivo nos três motores |
| 2026-12-08 | Desempenho | Mesmo documento de 7.040 bytes enviado ao grupo pelos três motores. A segunda conta observou os três anexos e confirmou nome, bytes e SHA-256. Os cinco pareamentos continuaram ativos | - | Validar nota de voz com o mesmo arquivo OGG/Opus nos três motores |
| 2026-12-08 | Desempenho | Linha de base de 12 envios do mesmo documento por motor. API p50/p95 de 424,44/1.029,12 ms no Zylpher, 386,28/695,54 ms no WAHA e 580,00/808,86 ms na Evolution API. Rastreamento do envio de mídia disponível no checkout | - | Isolar o tempo da conexão de mídia e medir separadamente a espera do envio, a confirmação e a gravação local |
| 2026-12-08 | Desempenho | A/B no mesmo pareamento com 8 pares e webhooks. Texto privado p50 de 648,56 para 218,59 ms. Documento no grupo p50 de 431,68 para 521,06 ms. Integridade confirmada nos 16 documentos. Mantida a serialização devido à regressão do documento e adicionadas marcações de rastreamento | - | Investigar reutilização da conexão de mídia e reduzir a latência do documento, com prova de ausência de regressão no texto |
| 2026-12-08 | Desempenho | Prova no mesmo pareamento com journal padrão e duas séries WAL. Gravação da conversa p50 de 12,22 para 4,73 e 4,49 ms. API do documento p95 de 358,51 para 369,99 e 396,82 ms. 36 documentos íntegros e seis pareamentos ativos. WAL segue restrito à instância de diagnóstico | - | Rastrear o tempo entre a confirmação do WhatsApp, o download do anexo e o registro do webhook antes de alterar a persistência |
| 2026-12-08 | Desempenho | Rastreamento do documento com 12 envios aquecidos, seis com observação dos journals e um após 100 s. API até início do HTTPS p50 de 100,91 ms, fluxo HTTPS p50 de 3,93 ms e webhook p50 total de 503,40 ms. Quatro transações SQLite somaram 54,64 ms na mediana antes do download na série adicional. 19 anexos íntegros e seis pareamentos ativos | - | Comparar o SQLite do Zylpher que recebe a mensagem, medindo da chegada ao webhook com controle do texto |
| 2026-12-08 | Desempenho | WAL apenas no SQLite do Zylpher receptor. Da resposta da API ao webhook do documento, p50 passou de 88,85 para 51,15 e 45,96 ms. p95 total de 481,93, 519,01 e 446,63 ms. 60 documentos íntegros, 60 textos validados e seis pareamentos ativos | - | Confirmar o p95 de ponta a ponta com séries alternadas antes de mudar o journal padrão |
| 2026-12-08 | Desempenho | 12 rodadas DELETE/WAL alternadas no mesmo receptor e socket. Documento p95 total de 625,45 para 554,31 ms e texto p95 de 285,25 para 257,41 ms. 48 anexos íntegros, 48 textos conferidos, receptor de teste restaurado para DELETE e sete pareamentos ativos | - | Avaliar adoção controlada do WAL para o receptor com FULL, reversão e prova de durabilidade |
| 2026-12-08 | Desempenho | Lote de fechamento com 113 webhooks aceitos. Texto, imagem, vídeo e nota de voz nos três motores. Áudio comum em Zylpher e Evolution API. Nove chamadas de recibo aceitaram mensagens distintas e três downloads do Zylpher conferiram SHA-256 | - | Item 4: propor GET /sessions/{name}/groups/{jid}/participants com JID do participante e indicadores de administrador, reaproveitando os metadados do adaptador. Cloud API permanece com prova própria |
| 2026-12-08 | 4, listagem de participantes | `GET /sessions/{name}/groups/{jid}/participants` publicado em `origin/main` e validado no binário isolado. Dois JIDs e ambos os indicadores conferiram com o WAHA GOWS. Controles 400, 401 e 404 confirmados ao vivo. Os três motores principais permaneceram ativos. A instância auxiliar de rastreamento apareceu `STOPPED` e sem credencial após o novo pareamento. [Prova](docs/benchmarks/2026-12-08-group-participants-wsl2.json) | `a8de1ed` | Avaliar o menor fluxo de administração de participantes. A prova da Cloud API segue em ciclo próprio |
| 2026-12-08 | 4, promoção e rebaixamento | `PATCH /sessions/{name}/groups/{jid}/participants/{participant}` implementado localmente. Os testes confirmaram `204` e `403`. No grupo real de duas contas, o WAHA GOWS promoveu e rebaixou o membro e a listagem do Zylpher confirmou `false → true → false`. O criador e os vínculos ativos foram preservados. [Prova](docs/benchmarks/2026-12-08-group-admin-wsl2.json) | - | Validar a escrita da nova rota com duas sessões de prova que possam receber o binário. A prova da Cloud API segue em ciclo próprio |
| 2026-12-08 | 4, escrita de papéis validada | Publicado em `origin/main`. Em outro grupo real com as mesmas duas contas, o `PATCH` do Zylpher retornou `204` na promoção e no rebaixamento. As duas contas confirmaram `false → true → false`. A chamada sem Bearer retornou `401`. Os vínculos existentes permaneceram ativos. [Prova](docs/benchmarks/2026-12-08-group-admin-wsl2.json) | `0cdbf37` | Avaliar o ciclo de adicionar e remover participantes. A prova da Cloud API segue em ciclo próprio |
| 2026-12-08 | 4, adicionar e remover participantes | `POST` e `DELETE` implementados localmente, um JID por chamada. Os testes confirmaram `added`, `invite_required` sem mudança de membros e remoção `204`. O binário no WSL2 respondeu `409` nas duas rotas enquanto a sessão ainda não estava pareada | - | Validar adição e remoção com as duas contas no grupo de teste |
| 2026-12-08 | 4, entrada e saída validadas | Publicado em `origin/main`. No grupo de teste da segunda conta, o `DELETE` retornou `204` e o `POST` retornou `200 added`. As duas contas confirmaram `2 → 1 → 2` membros, com a criadora preservada. Sem Bearer retornou `401`. Os vínculos ativos permaneceram conectados. [Prova](docs/benchmarks/2026-12-08-group-membership-wsl2.json) | `13d1cf5` | Avaliar o ciclo de convites do grupo. A prova da Cloud API segue em ciclo próprio |
| 2026-12-08 | 4, consulta do convite atual | `GET /sessions/{name}/groups/{jid}/invite` implementado localmente. O roteador do Zylpher respondeu `200` duas vezes no grupo real, com leitura pelo WAHA já pareado, mesmo link e `Cache-Control: no-store`. Sem Bearer retornou `401`. Os vínculos ativos permaneceram conectados e o link ficou fora do registro. [Prova](docs/benchmarks/2026-12-08-group-invite-wsl2.json) | - | A prova nativa aguarda uma sessão com o binário novo. Os seis Zylphers pareados não têm a rota e as duas contas estão sem vaga para outro vínculo. A revogação fica para ciclo próprio |
| 2026-12-08 | 4, convite atual validado no Zylpher | Publicado em `origin/main`. Reinício autorizado apenas na instância isolada da segunda conta, com o mesmo pareamento confirmado. Duas consultas nativas no grupo de teste retornaram `200` e o mesmo convite, comparado em memória. Os demais vínculos permaneceram conectados. [Prova](docs/benchmarks/2026-12-08-group-invite-wsl2.json) | `0abb98b` | Avaliar a revogação do convite em ciclo próprio |
| 2026-12-08 | 4, revogação do convite | Publicado em `origin/main`. `POST /sessions/{name}/groups/{jid}/invite/revoke` retornou `200` na prova nativa. O WhatsApp confirmou que o convite anterior foi revogado e o novo leva ao mesmo grupo. O grupo manteve os dois participantes. O reinício autorizado da instância isolada manteve seu pareamento, e os demais motores seguiram conectados. [Prova](docs/benchmarks/2026-12-08-group-invite-revoke-wsl2.json) | `59d42d7` | Consolidar as provas do item 4 e preparar a publicação da consulta individual de grupo, já validada localmente. A Cloud API segue em ciclo próprio |
| 2026-12-08 | 4, detalhes de grupo e fechamento | `GET /sessions/{name}/groups/{jid}` publicado em `origin/main`. A consulta nativa respondeu `200` com JID e nome da listagem, dois participantes e permissão de envio igual à do WAHA GOWS. Controles `400`, `401` e `404` conferidos, com os mesmos estados de conexão antes e depois. [Provas consolidadas do item 4](docs/cobertura.md#provas-do-item-4-grupos) | `1bb044f` | Item 5, Histórico. O item 3 da Cloud API segue com prova própria pendente. |
| 2026-12-08 | 5, gravação de textos recebidos | Publicada em `origin/main` e validada em bancos temporários. Persistência, deduplicação, isolamento e configuração desligada por padrão confirmados. Suíte completa, detector de concorrência e build passaram no Windows. [Prova](docs/cobertura.md#gravação-opcional-de-textos-recebidos) | `396a8df` | Propor consulta paginada por sessão e conversa. |
| 2026-12-09 | 5, consulta paginada de textos recebidos | Publicada em `origin/main` e validada com SQLite temporário e teste HTTP com adaptador simulado. Migração do índice, páginas de 50 e três textos, desempate, cursor restrito à sessão e conversa e controles HTTP conferidos. Suíte completa, detector de concorrência e build passaram no Windows. [Prova](docs/cobertura.md#consulta-paginada-de-textos-recebidos) | `7ad2596` | Propor o filtro por período. |
| 2026-12-09 | 5, filtro por período no histórico | Publicado em `origin/main`. SQLite temporário confirmou início inclusivo, fim exclusivo e paginação dentro do intervalo. O teste HTTP confirmou compatibilidade dos cursores anteriores e controles de período. Suíte completa, detector de concorrência e build passaram no Windows. [Prova](docs/cobertura.md#filtro-por-período-no-histórico) | `8fb6d72` | Propor retenção configurável. |
| 2026-12-09 | 5, retenção configurável do histórico | Publicada em `origin/main` com prazo desligado por padrão. Prova em três bancos temporários confirmou limpeza na abertura, rodadas com horário controlado, preservação das bordas e isolamento por dispositivo. Suíte completa, detector de concorrência e build passaram no Windows. [Prova](docs/cobertura.md#retenção-configurável-do-histórico) | `3384c26` | Avaliar sincronização inicial nos canais compatíveis. |
| 2026-12-09 | 5, sincronização inicial de textos recebidos | Publicada em `origin/main` e desligada por padrão. Lotes sintéticos `INITIAL_BOOTSTRAP` e `RECENT` em SQLite temporário confirmaram persistência, retenção e deduplicação. O teste só observou o webhook da mensagem ao vivo. Suíte completa, detector de concorrência e build passaram no Windows. [Prova](docs/cobertura.md#sincronização-inicial-de-textos-recebidos) | `39f3ad4` | Confirmar a entrega de um lote real em sessão de teste isolada. |
| 2026-12-09 | 5, prova da sincronização com lote real | Prova pendente. Instância isolada no Windows preparada a partir de `39f3ad4` com diagnóstico de contagens e teste sintético aprovado. A sessão ficou em `STOPPED`, sem credencial e com zero lotes observados. Nenhuma conta de teste tinha vaga para um vínculo adicional. [Registro](docs/cobertura.md#sincronização-inicial-de-textos-recebidos) | - | Parear a instância isolada quando houver vaga em uma conta de teste. |
| 2026-12-09 | 5, sincronização confirmada com lotes reais | Registro publicado em `origin/main`. Após a liberação de uma vaga pelo operador, a instância isolada, baseada em `39f3ad4`, recebeu um lote `INITIAL_BOOTSTRAP` e 12 lotes `RECENT`. Gravou 6.855 textos de 7.023 elegíveis. A consulta por período respondeu `200` e confirmou um registro histórico do SQLite. A sessão de prova permaneceu `WORKING`. [Prova](docs/cobertura.md#prova-com-lotes-reais) | `3bc56ee` | Item 6, primeiro ciclo de formatos de mensagem, reações. |
| 2026-12-09 | 6, reações em conversas individuais | `POST /sessions/{name}/messages/reaction`, `SendReaction` e o registro da prova publicados em `origin/main`. Suíte completa, detector de concorrência e build isolado passaram. Na prova real, a rota retornou `204` e o operador confirmou o 👍 no balão do texto recebido. A instância isolada e a sessão de histórico continuaram `WORKING` após o push. [Registro](docs/cobertura.md#reação-a-uma-mensagem-recebida) | `41b59c7` | Avaliar o menor ciclo de envio de localização. |
| 2026-12-09 | 6, localização fixa, contato, figurinha e enquete | Publicados em `origin/main` com OpenAPI, cliente Go e webhook de recebimento. Os 250 testes da versão publicada passaram nas suítes completa e com detector de concorrência. O operador confirmou oito envios reais, quatro no privado e quatro no grupo. A API aceitou um voto em cada enquete e o webhook assinado confirmou os dois votos feitos no celular. As sessões de formatos, reações e histórico continuaram `WORKING` após o push. [Prova](docs/cobertura.md#localização-cartões-de-contato-figurinhas-e-enquetes) | `447457f` | Confirmar em prova real a entrada dos quatro formatos pelo webhook. |
| 2026-12-09 | 6, recebimento dos quatro formatos | O webhook assinado recebeu localização fixa e cartão de contato no privado, criação de enquete no grupo de teste e figurinha WebP nos dois destinos. O download das duas figurinhas conferiu com o original. As sessões de formatos, reações e histórico continuaram `WORKING`. [Prova](docs/cobertura.md#recebimento-real-pelo-webhook-assinado) | - | Avaliar o próximo ciclo de reações em privado e grupo. A entrega de `hello_world` pela Cloud API segue em prova própria. |
| 2026-12-14 | 6, envio de reação a mensagem recebida em grupo | A rota atual aceita o JID do grupo e o autor original. Suíte completa, detector de concorrência e build passaram no Windows. Em grupo com duas contas, o webhook assinado identificou a mensagem, a rota devolveu `204` e Victor confirmou o `👍` no balão original na conta autora. A sonda da conta autora ficou sem evento da reação na janela observada. [Prova](docs/cobertura.md#reação-a-uma-mensagem-recebida) | - | Validar troca e implementar remoção de reações no privado e em grupo. |
| 2026-12-14 | 6, troca e remoção de reações | No privado e no grupo de teste, o WhatsApp Web da conta autora mostrou o polegar, o coração e a remoção no mesmo balão após três respostas `204` por conversa. Emoji ausente ou `null` retornou `400` nos dois casos. As duas sessões estavam `WORKING` ao final da prova. Suíte completa, detector de concorrência e build passaram no Windows. [Prova](docs/cobertura.md#reação-a-uma-mensagem-recebida) | - | Expor os eventos de reações recebidas no privado e em grupo. |
| 2026-12-14 | 6, reações recebidas no webhook | Duas contas produziram seis eventos assinados `message.received`, três no privado e três no grupo de teste. O receptor conferiu o ID original, o autor da reação, a conversa e um ID distinto por evento. Nas duas remoções, `reaction.emoji` chegou vazio. [Prova](docs/cobertura.md#reação-a-uma-mensagem-recebida) | - | Avaliar edição e apagar para todos em grupos. |
| 2026-12-14 | 6, edição e exclusão para todos em grupo | As rotas atuais retornaram `204` para editar e apagar a mesma mensagem própria no grupo de duas contas. O WhatsApp Web da segunda conta mostrou o texto editado no balão original e depois **Mensagem apagada**. A sessão autora estava `WORKING` ao final da prova. [Prova](docs/cobertura.md#edição-e-exclusão-de-mensagens-próprias-em-grupo) | - | Avaliar resposta citada. |
| 2026-12-14 | 6, contexto de mensagens de texto | Os cinco fluxos apareceram no WhatsApp Web em prova com duas contas. A primeira confirmou seis webhooks assinados com os metadados esperados, incluindo citações no privado e no grupo. A segunda confirmou link e as duas menções. [Prova](docs/cobertura.md#contexto-de-mensagens-de-texto) | - | Avaliar localização ao vivo e os recursos relacionados ainda abertos na matriz. |
| 2026-12-14 | 6, localização ao vivo e quatro formatos de mídia | A sessão vinculada observou um evento de início com posição simulada. O WhatsApp Web mostrou que a localização em tempo real estava indisponível. As duas contas confirmaram 16 recebimentos assinados de cartões, figurinhas animadas, GIFs e vídeos circulares no privado e em grupo. [Prova](docs/cobertura.md#quatro-formatos-no-privado-e-em-grupo) | - | A localização ao vivo segue aberta. Avaliar criação e pacotes de figurinhas e transcrição de voz. |
| 2026-12-14 | 6, figurinhas e proteção de visualização única | Conversão de PNG e JPEG, envio e recebimento de pacotes e proteção de foto e vídeo de visualização única verificados com duas contas no privado e no grupo. O pacote da prova entrou na coleção. A transcrição apareceu no celular, enquanto o webhook trouxe o áudio. [Prova](docs/cobertura.md#criação-de-figurinhas-pacotes-e-visualização-única) | - | Transcrição local segue no item 8. Mensagens temporárias e outros formatos de mídia seguem na matriz. |
| 2026-12-14 | 6, lote completo de mensagens e Status no vínculo | Apuração opcional, temporárias, envio protegido, álbuns, JPEG e MP4 HD e ações privadas de Status. Duas contas, grupo restrito, provas assinadas, limites e restrições por fluxo. OpenAPI com 47 operações, cliente Go regenerado, regressão, detector de concorrência, vet e compilação aprovados no Windows. [Resultados](docs/cobertura.md#lote-do-item-6) | Local sobre `ed87705` | Manter separadas as provas de expiração e revogação real. Reabrir os fluxos restritos com nova evidência do canal. Próxima entrega de produto prevista no item 7. |
| 2026-12-14 | 6, recibos de Status e reinício | A conta autora mostrou uma única visualização pela destinatária de teste nas duas publicações. Depois do reinício, o GET respondeu 200 sem ambos os itens enquanto continuavam no WhatsApp. [Prova](docs/cobertura.md#status-no-vínculo) | Local sobre `ed87705` | Verificar revogação separadamente do vencimento natural. |
| 2026-12-14 | 6, revogação e duas provas de enquete | [Foto revogada](docs/cobertura.md#status-no-vínculo) nos dois vínculos e texto preservado. [Enquete no grupo](docs/cobertura.md#enquetes-comuns-e-apuração) com duas escolhas por eleitor e voto posterior ao corte confirmado por HMAC. Contagem fechada inalterada e controle aberto atualizado. Placar do Web divergente, inclusive no controle de criação nativa. Proteção do eleitor após edição indecifrável verificada com reinício. | Local sobre `ed87705` | Em 15/12, conferir os dois vencimentos naturais. Reabrir capacidades restritas somente com nova evidência do canal. |
| 2026-12-28 | 6, conferência posterior | No WhatsApp Web, as temporárias da rodada corrigida e o Status de texto já não apareciam. Os controles privados e um texto da primeira tentativa continuavam visíveis. A matriz registra os limites da observação. | Prova original em `13fd7d6` | Manter separada a comprovação do instante de expiração. |
| 2026-12-28 | ZYL-2, isolamento de sessões | Lista e operações da segunda sessão em menos de 1 s nos três cenários. Suítes comum e com detector de concorrência aprovadas no Windows e no Linux. | `86f04e5` local | Revisar a ZYL-2 antes de integrar à `main`. |
| 2026-12-28 | ZYL-2, revisão e correções | Avisos repetidos preservados, trava restaurada após panic e abertura do SQLite isolada por sessão. Testes aprovados nos dois sistemas. Nova revisão independente sem achados. | `3ab3867` local | Avaliar o efeito de um envio travado na própria sessão. |
| 2026-12-28 | ZYL-3, estado e QR durante um envio | Ambas as consultas ficaram abaixo de 100 ms com a confirmação retida por 5 s. Revisão independente sem achados. | `555afa5` local | Investigar o atraso pontual após a confirmação antes de ampliar o escopo. |
| 2026-12-28 | ZYL-4, catálogo após a confirmação | Seis respostas HTTP abaixo de 100 ms, uma mensagem por tentativa. Revisão independente final sem achados. | `12daec4` local | Avaliar se o catálogo precisa recuperar gravações que falharam. |
| 2026-12-28 | ZYL-5, recuperação do catálogo de envios | Três falhas temporárias recuperadas. Sete respostas abaixo de 100 ms, sem reenvio. Revisão independente sem achados. | `bd61869` local | Avaliar se é necessário preservar pendências após interrupção abrupta. |
| 2026-12-28 | ZYL-6, persistência do catálogo de envios | Recuperação após queda e bloqueios de 7, 30 e 60 s. Novo pareamento corrigido. Revisão final sem achados. | `6c8c383` local | Avaliar a espera da mesma sessão durante as duas tentativas iniciais. |
| 2026-12-28 | ZYL-7, operações da mesma sessão | A lista exibe as pendências e o próximo envio não espera pela gravação já enfileirada. Revisão independente final sem achados. | `42f632d` local | Avaliar a latência da sincronização da fila em disco sem perder durabilidade. |
| 2026-12-28 | ZYL-8, aviso de gravação lenta | Aviso acima de 100 ms sem identificadores. Sincronização completa preservada. Testes aprovados nos dois sistemas. | `c921bbb` local | Medir a frequência dos avisos sob carga representativa. |
| 2026-12-28 | ZYL-9, bloqueios e gravação de emergência | Em 720 operações, emergências de 5 para 0 e avisos de 13 para 8. Sincronização completa mantida. | `bda2cfd` em `origin/main` via `53554b9` | [Medir as oscilações no Windows](docs/desempenho.md#picos-de-gravação-da-fila-no-windows) na próxima sessão. A carga maior ainda não foi executada. |
| 2026-12-29 | ZYL-9, [dez rodadas no Windows](docs/desempenho.md#dez-rodadas-no-windows) | 3.600 operações, uma gravação de emergência e 26 avisos. Em 24 deles, a sincronização do WAL ocupou pelo menos 98% do tempo. Nenhum envio duplicado, filas vazias e horários finais corretos. | Prova local sobre `6ebe9af` | Medir a leitura e a remoção das pendências em segundo plano durante as rajadas para explicar a espera pela conexão. |
| 2026-12-29 | ZYL-9, [disputa pela conexão](docs/desempenho.md#disputa-pela-conexão-da-fila) | Outros 3.600 envios locais. No código atual sem atrasos artificiais, 97,8% da espera pela conexão coincidiu com remoções. As janelas de 75 e 15 ms reduziram a espera somada, com perdas na limpeza ou no pior tempo. Mantida a política atual. | Prova local sobre `6ebe9af` | Testar a remoção em lote de pendências já salvas no catálogo, preservando atualizações mais recentes e sem atraso fixo. |
| 2026-12-29 | ZYL-9, [remoção em lote](docs/desempenho.md#remoção-em-lote-das-pendências) | Até 16 pendências por remoção, sem espera adicional. Na recuperação, as gravações de limpeza caíram de 240 para 18 e a mediana passou de 826 para 557 ms. O pior retorno aumentou nas duas comparações rápidas. Suítes com e sem `-race` passaram no Windows e no Linux via WSL. Falha intermitente de logout no Windows reproduzida também na base. | Implementação local sobre `6ebe9af` | Medir a espera pela conexão e o retorno de novos envios enquanto a fila acumulada se esvazia. |
| 2026-12-29 | ZYL-9, [novos envios durante a recuperação](docs/desempenho.md#novos-envios-durante-a-recuperação-da-fila) | 960 envios e 720 de controle. Com lotes de 16, a mediana até a fila vazia caiu de 1.770 para 1.507 ms. O p95 do envio completo subiu de 12,20 para 19,47 ms. A perda antes da confirmação persistiu com lotes de quatro. Sem duplicações. | Prova local sobre `6ebe9af`, sem alteração no motor | Medir se as gravações no catálogo atrasam as consultas de mensagens temporárias e o envio pelo cliente no banco da sessão. |
| 2026-12-29 | ZYL-9, [disputa pelo banco da sessão](docs/desempenho.md#disputa-pelo-banco-da-sessão) | 1.440 envios. Com lote de 16, houve espera em 210 de 240 envios no cenário atual e em 202 com conexões próprias no mesmo arquivo. Nenhuma pausa detectada em 240 envios com catálogo separado. A separação ficou restrita ao teste. | Prova local sobre `6ebe9af`, sem alteração no motor | Testar uma gravação por lote no catálogo atual. Conferir esperas, latência e recuperação de falhas sem perder atividades recentes. |
| 2026-12-29 | ZYL-9, [gravação em lote no catálogo](docs/desempenho.md#gravação-em-lote-no-catálogo) | Até 16 conversas por comando, com recuperação individual em caso de restrição. Em 640 envios, a mediana até a fila vazia caiu de 3.060 para 709 ms e o p95 do envio caiu de 42,95 para 34,37 ms. O p99 aumentou. O p95 após a confirmação piorou também nos 960 envios de controle. Suítes com e sem `-race` aprovadas no Windows e no Linux via WSL. | Implementação local sobre a remoção em lote | Medir a disputa entre inclusão e remoção na fila após recuperar o acúmulo, com o registro de inicialização ativo. |
| 2026-12-29 | ZYL-9, [intervalo após lotes incompletos](docs/desempenho.md#espera-após-a-confirmação-do-envio) | 32 ms após salvar e concluir um lote de menos de 16. Em 640 envios em carga mista com recuperação da fila, o p95 após a confirmação caiu de 15,93 para 13,19 ms. Nos 1.920 envios iniciados com a fila já recuperada, caiu de 16,64 para 16,28 ms, com piora nos primeiros oito pares agrupados. A mediana de limpeza após o último envio subiu de 18,97 para 37,68 ms nesse controle. Suítes com e sem `-race` passaram no Windows e no Linux via WSL após repetir a suíte com `-race` no Windows. | Implementação local sobre a gravação em lote no catálogo | Medir o tempo até a última atividade chegar ao catálogo com envios mais espaçados, mantendo a sincronização completa em disco. |
| 2026-12-29 | ZYL-9, [envios espaçados](docs/desempenho.md#atraso-do-catálogo-com-envios-espaçados) | 3.840 envios simulados no Windows. A pausa de 32 ms reduziu as gravações, mas elevou a mediana até a última atividade chegar ao catálogo de 5,65 para 23,80 ms com intervalo de 5 ms e de 4,84 para 12,92 ms com 20 ms. Com 50 e 100 ms, diferença inferior a 0,5 ms. Sem duplicações ou emergências. | Prova local, motor preservado | Comparar pausas de 16 e 32 ms com intervalos de 5 e 20 ms, medindo o atraso do catálogo e o retorno do envio com e sem recuperação da fila. |
| 2026-12-29 | ZYL-9, [pausas de 16 e 32 ms](docs/desempenho.md#pausas-de-16-e-32-ms-na-fila) | 7.680 envios simulados no Windows, com e sem recuperação. Com 16 ms, a última atividade chegou antes ao catálogo em 67 de 96 pares, mas o p95 do envio piorou em 59 e houve 63,9% mais comandos de gravação no catálogo das conversas novas. Sem duplicações ou emergências. | Prova local, mantidos os 32 ms | Revisar em conjunto as alterações locais da fila e do catálogo antes da integração. |
| 2026-12-29 | ZYL-9, revisão da fila | Mantidos os 32 ms. Um horário ilegível na terceira de quatro pendências travava inclusive as duas válidas anteriores. Agora elas chegam ao catálogo. As outras duas são recuperadas após o reparo, sem novo envio. | Correção e teste locais | Verificar a retomada após interrupção entre a gravação do catálogo e a limpeza da fila. |
| 2026-12-29 | 3, texto pela Cloud API | O adaptador interno envia texto individual e valida destinatário, conteúdo e resposta. Prova com transporte simulado, sem mudar a rota pública do template. | Parcial, local | Integrar o envio ao canal configurado e confirmar a entrega em conta de teste liberada. |
| 2026-12-29 | 7, [painel de leitura](README.md#painel-local-de-sessões) | Sessões e quatro métricas de webhooks em Aurea UDS. Consulta autenticada, atualização e falha parcial testadas. Prova visual com dados fictícios em larguras de 320, 390 e 1360 px. | Parcial, local | Pareamento por QR e operações de sessão. |
| 2026-12-29 | 8, texto privado para Chatwoot | Prova com evento assinado e conversa simulada. Um 503 exige confirmar o não recebimento antes de tentar novamente. O receptor evita repetir um sucesso confirmado, inclusive após reabrir o banco. | Parcial, sem encaminhamento automático | Ligar uma conversa de teste e validar ida, volta e reconciliação. |
| 2026-12-29 | 9, separação da fila para Socket.IO | Tentativas simuladas preservaram o evento e o prazo de repetição após a falha e o reinício. HTTP manteve a chave antiga, inclusive quando os destinos têm a mesma URL. | Parcial, sem conexão Socket.IO | Definir autenticação e confirmação reais. Coordenar a exclusão de sessão antes de ativar dois entregadores no mesmo arquivo. |
| 2026-12-29 | 10, integridade de mídia | A leitura local valida tamanho e SHA-256. O teste recusa um anexo alterado sem mudança de tamanho e preserva a leitura após reduzir o limite de novos anexos. | Parcial, armazenamento em disco | Aplicar a mesma prova aos adaptadores S3 e MinIO, com envio, leitura e expiração. |
| 2026-12-29 | 4 e 6, prazo de grupo desligado | Reproduzido 502 no detalhe, no texto e na mídia com `expiration="0"`. Após a correção, as três rotas retornaram 200 no servidor simulado. Dez cenários cobriram prazo zero, ausência do elemento, 24 horas e respostas inválidas. O log distingue as causas sem copiar o identificador ou o valor recebido. | Correção isolada testada sobre `53554b9`, sem conta real | Validar em grupo de teste após a atualização do consumidor. Rever a leitura da resposta de grupo ao atualizar o whatsmeow. |
| 2026-12-29 | 4 e 6, publicação da correção de grupos | Apenas cinco arquivos Go com a correção, o log e os testes foram enviados à `main`. A CI aprovou os testes e a instalação do serviço. | [Commit 720a49e](https://github.com/victor1mor/Zylpher/commit/720a49ef4977c631179bfb6505e13e73e29c3d12), sem nova release | Confirmar a versão em uso antes de repetir a prova do consumidor. |
| 2026-12-29 | 3, rota de texto Cloud | `POST /sessions/{name}/messages/text` passou de 404 para 200 com o nome Cloud configurado e Graph simulada. Um único evento `message.sent` registra o aceite. Colisão com sessão QR, falha e tempo esgotado não causam reenvio por outro canal. OpenAPI e cliente Go atualizados. | Local, sem conta Meta | Confirmar a entrega em uma conta de teste. Ainda faltam mídia e webhooks da Meta. |
| 2026-12-29 | 7, QR no [painel](README.md#painel-local-de-sessões) | A tela oferece o QR para uma sessão em início. A consulta sob demanda tratou a indisponibilidade no motor local com sessão parada. Um leitor offline recuperou os valores fictícios em nove capturas de 320, 390 e 1360 px e em mais oito com códigos de 244 caracteres. O OpenCV não leu automaticamente a tela inteira. | Local, sem vínculo real | Confirmar o pareamento pelo celular e implementar as operações de sessão. |
| 2026-12-29 | 8, resposta do agente Chatwoot | A resposta de texto selecionada deve referenciar o recibo da ida, a conversa e o agente. A troca simultânea dos dois IDs passou de um envio indevido para zero. O teste autenticado permite corrigir uma chave recusada com 401 e bloqueia reenvio após 502 ambíguo, mesmo com reinício. | Uma página de até 20 mensagens, servidores locais e motor simulado | Antes de automatizar, garantir que a conta original continua vinculada à sessão. Validar ida, resposta e recuperação numa conversa de teste. |
| 2026-12-29 | 9, exclusão durante entregas simultâneas | HTTP e Socket.IO simulado entregam em paralelo. A exclusão espera a confirmação ou a falha e preserva a outra sessão. A fila impede dois consumidores do mesmo destino até fechar o primeiro. Reabrir e repetir o fechamento antigo preserva o novo consumidor. | Uma raiz compartilhada por arquivo no mesmo processo. HTTP ativo e inativo testados com `-race` | Integrar um transporte Socket.IO com autenticação e confirmação reais. |
| 2026-12-29 | 10, mídia por URLs pré-assinadas | Servidor HTTPS local simula envio, leitura e expiração. A prova recusou corrupção, tamanho divergente, resposta truncada e redirecionamento. A exclusão repetida após 503 preservou versões novas com o mesmo ID, inclusive com horário igual e conteúdo diferente. | Assinatura simulada. O motor continua usando disco | Integrar o provedor de URLs e a retenção de metadados. Repetir a prova em S3 e MinIO. |
| 2026-12-29 | Validação conjunta dos cinco ciclos | No Windows, passaram a suíte Go, `go vet`, a compilação e os testes do painel. A primeira execução com `-race` recebeu um aviso `WORKING` inesperado em `TestConnectedAfterStopIsNotWorking`. A suíte completa passou na repetição. O teste isolado com `-race` passou 12 vezes em `720a49e` e 12 na cópia local. | Falha intermitente sem causa confirmada. Os pacotes das cinco frentes em Go também passaram com `-race` no WSL. | Distinguir o aviso da conexão inicial dos avisos após a parada se a falha voltar a ocorrer. |
| 2026-12-29 | [Release v1.3.1](https://github.com/victor1mor/Zylpher/releases/tag/v1.3.1) | A [CI prévia](https://github.com/victor1mor/Zylpher/actions/runs/52612649069) e as 12 etapas da [publicação](https://github.com/victor1mor/Zylpher/actions/runs/52614994742) passaram. O manifesto confere com os sete arquivos. O pacote de fontes reproduz os 158 arquivos da tag. Em módulo limpo, `go get` selecionou a v1.3.1 e o cliente passou na prova HTTP local. | Entre `720a49e` e `293fc59` mudaram apenas README e CHANGELOG. As cinco frentes e a pausa de 32 ms ficaram locais. | Manter as validações locais separadas da versão publicada. |
| 2026-12-29 | 3, [imagem na Cloud](internal/cloud/sender.go) | `SendImageByID` referencia uma imagem já carregada, com legenda opcional de até 1.024 caracteres. Entradas inválidas geraram zero chamadas. Recusa e tempo esgotado geraram uma única tentativa. | Graph simulada, adaptador interno | Carregar os bytes da imagem na Meta para obter o ID antes de integrar a rota de mídia. |
| 2026-12-29 | 7, [iniciar e parar sessões](README.md#painel-local-de-sessões) | Aurea 0.118.0. No Chrome, 12 cliques em 320, 390 e 1360 px geraram 12 comandos. Atualizar não repetiu a operação. No roteador Go com WhatsApp simulado, repetir o início em outra aba retornou 409. Parar preservou a sessão de controle. | Painel local, sem conta real | Validar a criação de sessão pelo painel e o pareamento pelo celular. |
| 2026-12-29 | 8, [resposta em conversa longa](cmd/zylpher-webhook-receiver/chatwoot_reply.go) | O receptor consulta uma segunda página pelo ID do recibo apenas se faltar a origem da resposta válida. O teste reabriu o SQLite duas vezes e confirmou um envio. Origem ausente ou contraditória, tipo nulo e nota privada bloquearam o envio. | Chatwoot simulado, sem encaminhamento automático | Vincular a resposta ao dono original da sessão antes de automatizar. |
| 2026-12-29 | 9, [Socket.IO por WebSocket](internal/webhook/socketio.go) | Servidor oficial Socket.IO 4.8.4 em HTTPS local. Token recusado e confirmação com ID errado mantiveram a pendência. A confirmação correta a removeu. A origem, `/` e `/socket.io/` recuperaram a mesma fila. Os testes também recusaram campos repetidos ou com capitalização divergente. | Uma conexão por tentativa, namespace padrão. O receptor de `zylpher.event` confirma com `ack({ok:true,id:event.id})`. Sem migração das chaves dos ensaios anteriores. | Integrar a configuração do destino e exigir deduplicação por evento no receptor antes do uso contínuo. |
| 2026-12-29 | 10, [catálogo de mídia](internal/media/presigned.go) | O SQLite recuperou versões por sessão e ID sem a cópia local. Um erro após o aceite do PUT interrompeu a confirmação. Após reabrir o banco, a reconciliação recusou respostas 403 e 404 e conteúdo inválido. Com o objeto íntegro, duas reconciliações fizeram um GET e nenhum PUT. | Catálogo opcional por bucket. O chamador serializa operações da mesma versão e solicita a reconciliação. URLs e serviço de objetos simulados. | Integrar o provedor de URLs pré-assinadas e validar contra S3 e MinIO. |
| 2026-12-29 | Validação do terceiro ciclo paralelo | A primeira suíte reproduziu a remoção indevida em seis casos de confirmação ambígua do Socket.IO. Após a correção, passaram as suítes completas com e sem `-race` no Windows, `go vet`, a compilação, os testes do painel e a prova com o servidor oficial. No WSL, passaram com `-race` os pacotes de API, Cloud, receptor, webhooks e mídia. | Apenas local. A v1.3.1 e a pausa de 32 ms foram preservadas. | Manter os cinco itens parciais até cumprir os critérios do plano. |
| 2026-12-29 | [Fila e recuperação](docs/desempenho.md#recuperação-e-leitura-durante-gravações-no-windows) | A queda antes e depois da gravação no catálogo preservou o horário e recuperou uma conversa. Três conexões preparadas no primeiro uso e criação de tabelas em uma transação. Em execução separada, cinco repetições passaram nos limites originais de leitura, envio e isolamento. | Pausa de 32 ms e sincronização completa mantidas. Sob carga, uma gravação de 350,03 ms excedeu o limite do teste. | Medir separadamente a escrita quando o disco estiver sob carga. |
| 2026-12-29 | 2, 4, 5 e [matriz ampliada](docs/entrega-local.md#matriz-ampliada) | Conversas, presença, contatos, perfil, grupos, canais, comunidades, rótulos e recusa de chamada. O histórico opcional registra direção, edições, revogações e tipos de mídia. A importação não restaurou quatro mensagens revogadas. | Transporte do pedido de histórico anterior com resposta simulada. Rótulos dependem do vínculo atual. | Confirmar em dois aparelhos, com membro e administrador para operações de grupo. |
| 2026-12-29 | 3 e 8, [Cloud](docs/cloud-entrada.md) e [integrações](docs/integracoes.md) | Texto, mídia, templates e callback autenticado. Repetir um lote interrompido após duas das três entradas preservou três eventos por destino. O receptor guarda os trabalhos de Chatwoot, Typebot, Dify, OpenAI e transcrição e verifica o aparelho antes de responder. | Provedores simulados. Cada receptor atende uma conversa autorizada por serviço. | Verificar entrega na conta de teste da Meta e recuperação nos provedores configurados. |
| 2026-12-29 | 7, [painel Aurea](docs/painel.md) | Criação e ciclo de sessão, caixa de entrada, contatos, envio e anexos. No Chrome, as abas com vínculo antigo receberam 412 sem envio de texto ou mídia. Após reabrir a conversa, houve um envio de cada tipo. | Roteador Go e motor simulado. | Parear pelo celular e conferir mensagens nos dois sentidos, teclado e leitor de tela. |
| 2026-12-29 | 9 e 10, [destinos](docs/destinos.md) e [armazenamento](docs/armazenamento.md) | Fila por destino com gravação conjunta, recuperação e métricas. MinIO real isolado com dois modos de acesso passou em integridade, reinício, cancelamento e expiração. Bloqueada a troca com arquivos pendentes. | Socket.IO oficial local, demais transportes novos com testes de protocolo. Modo S3 exercitado no MinIO. | Validar RabbitMQ, Kafka, SQS e bucket AWS de teste. |
| 2026-12-30 | [Validação integrada no Windows](docs/entrega-local.md) | 100 operações no OpenAPI e cliente Go, com as 47 originais preservadas por método, caminho e identificador. Passaram os testes completos com e sem detector de concorrência, a análise estática, a compilação e os dois testes do painel. | Código local, sem publicação. O callback da Meta usa um contrato separado. | Seguir os critérios externos de cada item. |
| 2026-12-30 | [Validação integrada no Linux](docs/entrega-local.md#validação-do-conjunto) | WSL com Go 1.27.4. Análise estática, compilação e suíte com detector de concorrência aprovadas. Após um limite de tempo na conexão simulada, o teste de rótulos passou três vezes em disco. A suíte completa passou tanto com temporários em memória quanto em disco. | Sem alteração de prazos e sem conta comercial real. | Confirmar os rótulos em uma conta de teste habilitada. |
| 2026-12-30 | [v1.4.0](https://github.com/victor1mor/Zylpher/releases/tag/v1.4.0) | Entrega integrada de código, cliente Go, painel, contratos, guias e [notas de migração](docs/entrega-local.md#migração-da-v131). A verificação anterior à publicação passou com `go test ./...`. | Os 100 métodos da API principal não incluem os dois métodos do callback da Meta. | Confirmar o fluxo Cloud em conta de teste e executar as demais provas indicadas no relatório. |
| 2026-12-30 | [Lote local após a v1.4.0](docs/provas/validacao-local.md) | Conversas, privacidade, histórico, painel, Chatwoot, Typebot, Dify, Whisper, RabbitMQ e Kafka. Cliente regenerado com 103 operações. Fila mantida em 32 ms. | Base `5d8f7ea`. Sem publicação. Contas e aparelhos reais não foram usados. | Executar os roteiros dos itens 3, 7, 8, 9 e 10 em contas e aparelhos de teste autorizados. |
| 2026-12-30 | [Recuperação do Chatwoot](docs/provas/integracoes.md) e [verificador de aparelhos](docs/provas/aparelhos.md) | Um POST e duas consultas da conta após falha e reinício. A resposta do agente aguarda a confirmação. Conta, caixa, direção e privacidade divergentes foram recusadas. Provedor real exige opção explícita. O verificador passou com 299 leituras simuladas. | Base local `5d8f7ea`. As suítes normal e com `-race` passaram após uma falha intermitente em `TestConfiguredFanout`. | Acompanhar as tentativas extras de distribuição e validar as integrações na conversa de teste. |
| 2026-12-30 | [v1.5.0 e contrato](docs/cobertura.md#as-seis-operações-da-v150) | 106 operações em 91 caminhos. Consultas de perfil comercial próprio e de contato, link comercial sem envio, QR, privacidade e bloqueio. Canais protegem conteúdo restrito e informam tipo e legenda. Comunidade informa administração confirmada. | Canal vinculado em servidor sintético. | Confirmar conta comercial, privacidade, canais e comunidades em aparelhos de teste. |
| 2026-12-30 | [Painel](docs/painel.md) e [aparelhos](docs/provas/aparelhos.md) | Quatro testes, navegação por teclado em Chrome e 818 consultas simuladas. Exportação protegida antes e após ler o histórico. | Sem pareamento, leitor de tela ou aviso nativo no sistema. | Observar nos dois aparelhos e na virada de 24 horas. |
| 2026-12-30 | [Chatwoot CE](docs/provas/integracoes.md), [entregas](docs/provas/infra-destinos.md) e [fila](docs/desempenho.md#duração-das-gravações-e-sincronização-do-disco-na-v150) | Um POST ao Chatwoot depois de falhas injetadas, reabertura e confirmação. Uma resposta no motor simulado. A baixa no encerramento normal preservou a confirmação. A prova de disco registrou cinco picos acima de 100 ms em 4.800 gravações rastreadas. | Sem diagnóstico retroativo da falha de transporte e do pico de 350,03 ms. | Conferir retornos em conversas autorizadas e executar os testes AWS isolados. |
| 2026-12-30 | [Validação integrada da v1.5.0](docs/provas/validacao-local.md#validação-integrada-da-v150) | Suíte normal, análise estática, compilação e suíte com detector de concorrência concluídas no Windows. Após isolar o aviso inicial de login no teste de parada, passaram 12 repetições com detector e a suíte completa. | Ajuste exclusivo do teste. Contrato de 100 operações anteriores preservado. | Conferir pacotes publicados nas seis plataformas e seguir os roteiros externos. |
