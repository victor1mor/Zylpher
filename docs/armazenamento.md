# Armazenamento de anexos recebidos

O padrão permanece em disco, em `<ZYLPHER_DATA_DIR>/media/<sessão>/`.
O envio de anexos pelo cliente HTTP e as rotas de leitura e exclusão da API
mantêm o mesmo contrato. Para receber anexos, mantenha o webhook configurado.

## Escolher o destino

Use um bucket dedicado e privado, já criado. Conceda à identidade do serviço
permissão para gravar, ler e apagar objetos nesse bucket. Configure as
variáveis no ambiente do processo. Mantenha os segredos fora do Git.

| Variável | Valor |
| --- | --- |
| `ZYLPHER_MEDIA_BACKEND` | Vazio ou `disk` usa disco. `s3` e `minio` ativam o armazenamento remoto. |
| `ZYLPHER_S3_BUCKET` | Nome do bucket. Obrigatório para os dois destinos remotos. |
| `ZYLPHER_S3_REGION` | Região do bucket. Em MinIO, use a região configurada no servidor. |
| `ZYLPHER_S3_ENDPOINT` | Origem HTTPS sem caminho, usuário, senha ou parâmetros. Obrigatória para MinIO. Em S3, deixe vazia para usar o endereço regional da AWS. Uma origem explícita usa o nome do bucket no caminho. |
| `ZYLPHER_S3_ACCESS_KEY_ID` | Identificador da credencial de acesso. |
| `ZYLPHER_S3_SECRET_ACCESS_KEY` | Segredo correspondente. |
| `ZYLPHER_S3_SESSION_TOKEN` | Token opcional para credenciais temporárias. |

O motor usa as credenciais acima no SDK da AWS para Go v2. Não lê perfis
da máquina. Para trocar as credenciais, reinicie o processo com os novos
valores. O endpoint deve apresentar certificado aceito pelo sistema.

## Recuperação e expiração

O catálogo SQLite `<ZYLPHER_DATA_DIR>/media/objects.sqlite` mantém os
metadados por sessão, ID, data de armazenamento e SHA-256. As URLs assinadas
valem dois minutos e são geradas a cada operação. Elas e o conteúdo dos
anexos ficam fora do catálogo. Proteja o diretório e guarde o catálogo nos
backups. Perder o banco impede localizar os objetos pelo ID.

- A gravação reserva os metadados antes de enviar o arquivo. Só um envio
  confirmado disponibiliza a versão para leitura. Com várias versões,
  a API consulta a mais recente confirmada.
- Após uma interrupção, a limpeza de início e a de cada hora verificam as
  pendências por leitura. Se nenhuma versão estiver confirmada, a consulta
  do anexo também tenta recuperá-lo. Uma leitura só confirma a versão se o
  tamanho e o SHA-256 coincidirem. Ausência ou corrupção mantêm a pendência
  até a próxima verificação ou expiração. A recuperação não reenvia bytes.
- `ZYLPHER_MEDIA_TTL` controla a idade de cada versão. A exclusão do anexo
  percorre as versões daquele ID. A da sessão percorre apenas seus anexos.
  Um HTTP 204 do destino confirma cada remoção. Em falha, os registros
  restantes permitem repetir a operação. A API pode ter removido parte dos
  objetos antes da falha. Em buckets com versionamento próprio, configure
  também a retenção das versões antigas no provedor.
- `ZYLPHER_MEDIA_MAX_BYTES` continua limitando novos anexos. O motor
  recusa downloads divergentes ou truncados e não segue redirecionamentos.

Use uma instância por catálogo. As operações de uma sessão são serializadas
no processo, sem bloquear a transferência das demais. Ao desligar o motor, a
limpeza interrompe o pedido remoto ativo e para antes da próxima versão.
O catálogo permanece aberto até o fim das operações em andamento. A próxima
inicialização pode retomar o que ficou pendente.

## Trocar o armazenamento

O catálogo remoto é vinculado ao backend, endpoint, região e bucket.
A troca de destino não migra nem apaga arquivos.

- Para ativar S3 ou MinIO, os diretórios locais das sessões precisam estar
  vazios. Arquivos incompletos também impedem a troca.
- Para voltar ao disco, o motor consulta `objects.sqlite` em modo somente
  leitura. Qualquer versão confirmada ou pendente impede a mudança.
  Um catálogo ilegível também bloqueia a inicialização.

Se a troca for recusada, restaure a configuração anterior. Aguarde a expiração
ou conclua a transferência dos anexos antes de tentar de novo. Preserve o
catálogo para que o motor possa localizar os objetos.
Se uma instalação já contém anexos nos dois destinos, faça backup dos dois
acervos antes de planejar a separação. Nesse caso, a inicialização fica
bloqueada para evitar que a exclusão de uma sessão deixe anexos para trás.

## Verificação local

`go test -race ./internal/media` cobre os dois modos com um serviço HTTPS
local e URLs geradas pelo SDK. A prova opcional abaixo inicia outro processo
MinIO com diretório vazio, TLS, bucket temporário e credenciais aleatórias.
Ela não recebe o endereço de um servidor existente.

Em Linux com suporte a namespaces de usuário e rede, use um binário confiável
do MinIO já disponível, indique seu caminho absoluto e prepare o cache Go
antes de isolar a rede.

```sh
export ZYLPHER_TEST_MINIO_BIN=/caminho/absoluto/minio
unshare -Urn sh -ec 'ip link set lo up; GOPROXY=off go test -race -count=1 -run "^TestPrivateMinIO$" ./internal/media'
```

A prova local no WSL usou o servidor MinIO compilado a partir do
[commit 7aac2a2](https://github.com/minio/minio/commit/7aac2a2c5b7c882e68c1ce017d8256be2feea27f).
Ela verificou upload, reabertura do catálogo, download, integridade,
expiração e bucket vazio. A prova não acessou uma conta AWS.

## Bucket de teste na AWS

Para ensaiar o envio, a reabertura do catálogo, a verificação de SHA-256
e a expiração sem sair da máquina, use os dois servidores HTTPS simulados.

```sh
go test -mod=readonly -count=1 -v -run '^TestConfiguredObjectStore$' ./internal/media
```

O próximo comando usa a AWS e pode gerar cobrança. Reserve um bucket
privado e vazio, sem versionamento atual ou anterior, com nome iniciado
por `zylpher-test-`. Informe esse nome em `ZYLPHER_TEST_S3_BUCKET`.
O teste ignora `ZYLPHER_S3_BUCKET`. Deixe `ZYLPHER_S3_ENDPOINT` vazio
e use `ZYLPHER_S3_REGION` e as credenciais S3 da tabela acima. Prefira
credenciais temporárias com token. Restrinja `s3:GetBucketVersioning`
e `s3:ListBucket` ao bucket de teste e `s3:PutObject`, `s3:GetObject`
e `s3:DeleteObject` aos objetos `probe-*/*` dele.

```sh
go test -mod=readonly -count=1 -v -run '^TestLiveAWSS3$' ./internal/media -args -zylpher-live-s3
```

O ensaio verifica versionamento e ausência de objetos antes de gravar.
Usa um prefixo aleatório e um catálogo temporário. Só passa se o download
após a reabertura preservar os bytes e o SHA-256, a expiração remover uma
versão e a listagem confirmar que o bucket ficou vazio. O bucket permanece.
Após interrupção, confira se restou o prefixo sintético desta execução.
Registre apenas data, região e resultado. `SKIP` mantém a validação em aberto.
