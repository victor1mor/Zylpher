# Contatos, perfil e privacidade

Use o token da API e uma sessão WhatsApp Web em estado `WORKING`.
Todos os caminhos abaixo começam com `/sessions/{name}`.
Os dados pertencem à sessão indicada.

## Contatos

| Método e caminho | Uso |
| --- | --- |
| `GET /contacts` | Lista os contatos conhecidos pela sessão. |
| `POST /contacts/search` | Envie `{"query":"Equipe","limit":20}`. Busca uma parte do nome exibido ou do JID na mesma listagem. |
| `GET /contacts/{jid}` | Consulta os nomes disponíveis na agenda sincronizada e os identificadores correspondentes. |
| `GET /contacts/{jid}/profile` | Consulta o recado, o identificador da foto e o nome verificado visíveis à sessão. |
| `GET /contacts/{jid}/avatar` | Retorna o identificador da foto e uma URL HTTPS temporária, quando permitida. |
| `POST /contacts/qr/resolve` | Envie o campo JSON `link` com um link de QR de contato. Retorna o JID e o nome de perfil disponível. |

A busca aceita de 1 a 128 caracteres e ignora diferenças entre letras maiúsculas e minúsculas.
O limite padrão e máximo é 100. A busca preserva a ordem da listagem e percorre a agenda local.

Informe um JID individual com sufixo `@lid` ou `@s.whatsapp.net`.
O detalhe pode incluir `first_name`, `full_name`, `push_name` e `business_name`.
`phone_jid` e `lid` aparecem juntos quando o WhatsApp já forneceu a correspondência à sessão.
O motor não tenta descobrir números ocultos.

Os formatos aceitos para o QR de contato são `https://wa.me/qr/<código>` e `https://api.whatsapp.com/qr/<código>`.
Guarde o link e as URLs temporárias de foto em local privado.
As rotas novas devolvem `Cache-Control: no-store` em respostas de sucesso.

## Perfil da sessão

| Método e caminho | Uso |
| --- | --- |
| `GET /profile` | Consulta o próprio perfil com o nome sincronizado localmente e os dados recebidos do canal. |
| `GET /profile/avatar` | Consulta a URL temporária e o identificador da foto própria. |
| `GET /profile/qr` | Obtém o link de contato atual. O QR de pareamento continua em `GET /qr`. |
| `PATCH /profile/name` | Envie `{"name":"Equipe"}`. O nome aceita de 1 a 25 caracteres após aparar espaços. |
| `PATCH /profile/about` | Envie `{"text":"Em atendimento","duration_seconds":86400}`. O recado aceita de 1 a 139 caracteres. A duração aceita de 1 a 604800 segundos. |
| `GET /privacy` | Consulta as regras de privacidade em vigor. Campos ausentes indicam que o canal não retornou o valor. |

As alterações de perfil se aplicam apenas à própria sessão.
O nome usa a sincronização de configurações do aparelho.
Para o recado, a API confirma o texto por releitura antes de responder `204`.
O canal não permite verificar a duração efetiva do recado nessa consulta.
Se receber `502`, consulte o estado antes de repetir a alteração.

A consulta de privacidade inclui os valores disponíveis para grupos, visto por último, recado, foto, confirmações de leitura, chamadas, presença, mensagens, proteção e figurinhas.
Alterações de privacidade e segurança ficam fora dessas rotas.

A versão usada do adaptador permite receber alterações da agenda.
Ela não oferece uma operação pronta para criar, editar ou remover um contato com confirmação sincronizada, nem para alterar a foto própria.
Essas operações permanecem indisponíveis.

## Verificação local

Os testes usam agenda temporária, sessões simuladas e respostas controladas.
Eles verificam separação entre sessões, correspondência LID e telefone, URLs de foto, validação de sessão e falhas do canal.

```sh
go test ./internal/api ./internal/engine -run '^TestContact(Search|Tools|ToolsHTTP|Avatar)$' -count=1
```
