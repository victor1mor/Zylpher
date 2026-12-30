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

A busca filtra a página aberta, sem enviar a pesquisa ao servidor. Nomes e mensagens podem ser filtrados sem distinguir acentos ou maiúsculas. Os avisos de atividade são opcionais. Com a opção marcada, a aba compara a data mais recente das conversas a cada 30 segundos e avisa na página e no título quando ela avançar. Use **Atualizar** para ler a lista nova. A busca e os avisos exigem JavaScript.

Os avisos não são contagem de mensagens não lidas. Eles dependem da atualização das datas pela API e podem atrasar quando o navegador suspende uma aba em segundo plano. Fechar a aba encerra a consulta.

## Conversas e arquivos

Confira o destinatário antes de enviar. Cada conversa tem um formulário para texto de até 4.096 caracteres e outro para um arquivo de até 16 MiB, sujeito ao limite do motor. Escolha imagem, vídeo, áudio, documento ou figurinha. A legenda opcional de até 1.024 caracteres vale para imagens, vídeos e documentos. O motor valida o formato do arquivo.

Ao abrir a conversa, o painel guarda nos dois formulários a versão da sessão conectada. Se a sessão mudar enquanto a aba estiver aberta, o motor recusa o envio. Escolha **Reabrir conversa**, confira a sessão e o destinatário e preencha a mensagem de novo. Se a conexão não puder ser confirmada, os formulários ficam indisponíveis.

O painel envia apenas pelas rotas `/messages/text/conditional` e `/messages/media/conditional`, com o valor original de `updated_at` entre aspas no cabeçalho `If-Match`. Em motores antigos sem essas rotas, o envio fica bloqueado. Não há nova tentativa pela rota sem verificação.

A confirmação de envio indica que o motor aceitou a operação. Ela não comprova leitura pelo contato. Se a resposta for inconclusiva, confira o WhatsApp antes de tentar de novo. Recarregar a página após o redirecionamento não envia outra vez. Cliques separados podem gerar novos envios.

O histórico precisa estar habilitado no motor. A versão ampliada identifica mensagens próprias com **Você**, indica edições e mostra o tipo de conteúdo de itens sem texto, como imagens e enquetes. Os arquivos não ficam incorporados nessa lista. Se houver outra página, use **Próxima página**.

Para baixar um arquivo recebido, abra **Detalhes** e informe o identificador `media.id` do evento do webhook. O armazenamento precisa estar habilitado e o arquivo ainda precisa existir. Por segurança, o painel força o download como arquivo `.bin` e não executa o conteúdo no navegador.

## Limites e validação

O painel usa componentes Aurea UDS e mantém o acesso restrito ao computador local. A API valida a chave em cada consulta. Os comandos exigem a mesma origem e usam redirecionamento após o envio. Não publique o serviço por proxy ou túnel. A chave da API permite administrar todas as sessões.

Para executar os testes com uma API simulada em portas temporárias, rode `npm --prefix panel test`. Os testes não exigem conta do WhatsApp. O pareamento com aparelho físico e o comportamento da rede real exigem validação separada.
