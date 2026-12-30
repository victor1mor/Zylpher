# Painel local do Zylpher

O painel permite administrar as sessões e usar a API pelo navegador. Cada comando afeta a sessão indicada. Enviar texto ou mídia em uma conta vinculada faz um envio real.

## Como abrir

Use Node.js 24 ou superior. Com o motor configurado e em execução no mesmo computador, rode na raiz do repositório o seguinte.

```sh
npm --prefix panel ci
npm --prefix panel start
```

Abra [o painel local](http://127.0.0.1:7362/). O usuário é `zylpher`. No campo de senha, use a chave da API do motor.

A porta da API é 7360 por padrão. Para mudar, defina `ZYLPHER_ADDR` no processo do painel como `127.0.0.1:PORTA`. O endereço do painel continua em `127.0.0.1:7362`.

O navegador pode memorizar a autenticação HTTP e registrar endereços de sessões, conversas e downloads no histórico. Em máquina compartilhada, use uma janela privada e feche todas as janelas privadas ao terminar. Não compartilhe a tela de pareamento. A opção **Desvincular aparelho** trata do WhatsApp e não limpa a autenticação do navegador.

## Sessões

1. Escolha **Nova sessão**. Use de 1 a 64 letras sem acentos, números, hífen ou sublinhado.
2. Escolha **Iniciar**. Durante o início, use **Ver QR**. No celular, entre em aparelhos conectados do WhatsApp e leia o código. Se ele expirar, escolha **Atualizar QR**.
3. Volte à lista e use **Atualizar** para consultar o estado. **Parar** interrompe a conexão e preserva o vínculo.
4. **Detalhes** mostra o estado e as datas da sessão. Nessa página, **Desvincular aparelho** encerra o vínculo. Um novo acesso exige outro pareamento.
5. **Excluir sessão** só aparece quando a sessão está parada. O motor tenta encerrar o vínculo antes de remover a sessão, as credenciais locais, as mídias armazenadas e os eventos pendentes associados.

Para desvincular ou excluir, confira a sessão e digite a frase mostrada, respeitando maiúsculas e minúsculas. Se o estado mudar ou o painel detectar outro registro, a confirmação será recusada. A verificação precede a chamada à API. Ela não bloqueia uma alteração concorrente entre as duas chamadas.

A página inicial mostra os totais da fila de webhooks e, quando a API oferece as séries correspondentes, os mesmos quatro indicadores por destino. Falhas e tentativas contam desde o início do processo. A fila pode ficar indisponível enquanto a lista de sessões continua funcionando.

## Caixa de entrada e agenda

Em uma sessão conectada, escolha **Conversas**. A caixa de entrada mostra a última atividade das conversas conhecidas pelo motor. A **Agenda** consulta os contatos da sessão. As duas listas permitem abrir uma conversa pelo identificador ou digitar um número com DDI e DDD.

A busca por nome ou identificador filtra a página sem transmitir a pesquisa. Ela ignora acentos e maiúsculas. Combine **Favoritas**, **Não lidas**, **Grupos**, **Arquivadas**, **Silenciadas**, **Fixadas** e **Com alerta local** com uma lista local. A contagem inclui apenas os resultados que atendem a todos os filtros marcados.

**Limpar filtros da página** remove o texto e as seleções locais, mostra os registros da página e devolve o foco à busca. Também aparece na agenda e no histórico. Na caixa de entrada, **Fixadas** se refere às conversas fixadas. No histórico, **Só mensagens fixadas** se refere às mensagens marcadas na Zylpher.

Em uma conversa conhecida pelo motor, **Preferências locais** permite favoritar, ativar um alerta, adicionar ou remover listas e marcar como lida ou não lida. Use até 48 caracteres por nome de lista. Com histórico ativo, o painel mostra a contagem local. Se ela estiver indisponível, só aparece a indicação de leitura da sincronização, quando conhecida. As preferências ficam na Zylpher. Marcar como lida aqui não envia recibos.

Marque **Avisar nesta aba** para acompanhar a atividade. Use **Apenas conversas com alerta local** para limitar a consulta. O painel compara a data mais recente a cada 30 segundos e avisa na página e no título quando ela avança. Use **Atualizar** para ler a lista nova.

Ao marcar **Mostrar também uma notificação do sistema**, o painel ativa os avisos da aba mesmo se o navegador recusar a permissão. A notificação do sistema é opcional e só informa que há atividade. Para interromper os dois tipos de aviso, desmarque **Avisar nesta aba**.

A atividade inclui mensagens próprias e pode atrasar quando o navegador suspende a aba. A consulta termina ao sair da caixa de entrada. Os filtros da página e os avisos exigem JavaScript.

## Conversas e arquivos

Confira o destinatário antes de enviar. Cada conversa tem um formulário para texto de até 4.096 caracteres e outro para um arquivo de até 16 MiB, sujeito ao limite do motor. Escolha imagem, vídeo, áudio, documento ou figurinha. A legenda opcional de até 1.024 caracteres vale para imagens, vídeos e documentos. Com JavaScript, o painel desativa a legenda para áudio e figurinha e informa o tamanho ou o erro de seleção do arquivo. O motor valida o formato.

Ao abrir a conversa, o painel guarda nos dois formulários a versão da sessão conectada. Se a sessão mudar enquanto a aba estiver aberta, o motor recusa o envio. Escolha **Reabrir conversa**, confira a sessão e o destinatário e preencha a mensagem de novo. Se a conexão não puder ser confirmada, os formulários ficam indisponíveis.

O painel envia apenas pelas rotas `/messages/text/conditional` e `/messages/media/conditional`, com o valor original de `updated_at` entre aspas no cabeçalho `If-Match`. Em motores antigos sem essas rotas, o envio fica bloqueado. Não há nova tentativa pela rota sem verificação.

A confirmação de envio indica que o motor aceitou a operação. Ela não comprova leitura pelo contato. Se a resposta for inconclusiva, confira o WhatsApp antes de tentar de novo. Recarregar a página após o redirecionamento não envia outra vez. Cliques separados podem gerar novos envios.

## Histórico e navegação

Use Tab e Shift+Tab para navegar. Com Enter, os atalhos **Histórico**, **Texto**, **Mídia** e **Preferências locais** levam o foco ao título da seção escolhida. Use espaço para marcar uma opção e as setas para trocar de lista ou tipo de mídia. As contagens, os avisos e o estado do arquivo têm regiões de anúncio para leitores de tela. Quando uma operação retorna com um aviso na conversa ou na página inicial, o foco vai para esse aviso.

Habilite o [histórico](historico.md) no motor. A versão ampliada identifica mensagens próprias com **Você**, indica edições e mostra o tipo de conteúdo de itens sem texto, como imagens e enquetes.

- **Filtrar esta página** procura no conteúdo já aberto sem enviar a pesquisa. Ignora acentos e maiúsculas. Limpar esse filtro mantém o termo, a seleção de mensagens fixadas e a página da busca no motor.
- **Buscar em todo o histórico local** consulta o motor por um trecho literal de até 128 caracteres. A busca distingue acentos e maiúsculas. O termo entra no endereço e pode ficar no histórico do navegador.
- **Fixar** destaca uma mensagem na Zylpher. Combine a busca com **Só mensagens fixadas**. **Próxima página** e **Primeira página** conservam os filtros enviados ao motor. **Baixar página em JSON** consulta de novo a página escolhida e inclui até 50 registros. Proteja o arquivo exportado.
- **Pedir ao celular** solicita até 50 mensagens anteriores ao início do histórico local. Exige sincronização habilitada. A aceitação do pedido ainda depende de resposta do celular. Atualize a conversa para conferir.

O link de exportação leva as datas de criação e atualização da sessão que abriu a página. O painel exige ambas, com a precisão original, e confere o vínculo conectado antes e depois de ler o histórico. Uma troca de conta ou recriação da sessão com o mesmo nome bloqueia a exportação. A página da conversa também descarta o resultado se a sessão mudar durante a leitura. Reabra a conversa pela lista de sessões para obter um link atual. Links antigos sem versão são recusados.

As alterações locais e o pedido ao celular também enviam a versão da sessão em `If-Match`. Mantenha motor e painel na mesma versão.

Quando o histórico ampliado informa a mídia recebida e seu SHA-256, **Baixar arquivo** verifica o conteúdo antes de liberar até 16 MiB. Uma divergência, uma troca de sessão ou a expiração do arquivo bloqueia o download. Também é possível abrir **Detalhes** e informar o identificador `media.id` do evento do webhook. Nesse caminho manual, confira por conta própria a correspondência com o evento original. O armazenamento precisa estar habilitado. Os dois caminhos forçam o download como arquivo `.bin` e não executam o conteúdo no navegador.

## Limites e validação

O painel usa componentes Aurea UDS e mantém o acesso restrito ao computador local. A API valida a chave em cada consulta. Os comandos exigem a mesma origem e usam redirecionamento após o envio. Não publique o serviço por proxy ou túnel. A chave da API permite administrar todas as sessões.

Para executar os testes com uma API simulada em portas temporárias, rode `npm --prefix panel test`. Os testes não exigem conta do WhatsApp. Incluem recusa de formulários de outra origem, versão desatualizada, ações fora da lista local e mídia com bytes divergentes.

### Conferência de 30/12/2026

Os quatro testes do painel passaram com Node.js 24.22.1. Na API simulada, a exportação manteve os filtros e recusou links sem versão, sessões recriadas e trocas antes ou durante a leitura. Uma diferença de um nanossegundo já bloqueou a entrega.

Antes da correção, pedir apenas a notificação do sistema e receber uma recusa deixava a aba sem consultar atividade. O foco das preferências chegava a um contêiner sem nome e voltava ao corpo da página após salvar.

No Chrome 159, com perfil descartável e dados artificiais, conferimos os seguintes comportamentos.

- Sob permissão concedida e recusada pelo navegador, a aba consultou a atividade. A recusa desmarcou a notificação do sistema. Uma atividade simulada no filtro de alertas atualizou a aba. Desmarcar os avisos restaurou o título.
- O teclado combinou busca sem acento, favoritas, não lidas, fixadas, alerta e lista. Limpar restaurou a contagem e o foco. Na conversa, os quatro atalhos focaram títulos. Salvar uma preferência focou a confirmação. O filtro da página foi limpo sem perder a busca no motor. A página seguinte manteve a busca e as mensagens fixadas.
- Selecionar áudio desabilitou a legenda. Um arquivo vazio gerou um aviso e bloqueou o envio. Uma nova seleção com conteúdo removeu esse erro.
- Sessões, criação, detalhes, desvinculação, QR, agenda, caixa de entrada e conversa couberam em 320, 390, 640 e 1.280 pixels CSS de largura. Nas 32 combinações, a página não teve rolagem horizontal, havia um título de nível 1 e os campos tinham rótulos. As larguras de 320 e 640 simulam o espaço disponível em uma tela de 1.280 pixels com ampliação de 400% e 200%. A prova usou emulação de tela.

O [roteiro com aparelhos](provas/aparelhos.md) ainda exige pareamento, conversa real, exibição de uma notificação no sistema operacional e leitura por tecnologia assistiva. A inspeção da árvore de acessibilidade cobre apenas o que o navegador expõe.
