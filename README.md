# Lab de Detecção e Mitigação de Ataques de Credenciais

CLI em Go para comparar duas políticas defensivas sobre registros de autenticação já coletados. A ferramenta lê arquivos locais, processa os eventos em memória e escreve o relatório na saída padrão. O replay é offline e as decisões de mitigação são hipotéticas. O projeto usa somente a biblioteca padrão.

## Reproduzir

Com Go 1.22 ou superior, entre na pasta que contém o `go.mod` e rode:

```sh
go run ./cmd/loginguard compare -events data/fixtures/eventos.jsonl -truth data/fixtures/gabarito.json
go run ./cmd/loginguard compare -events data/fixtures/eventos.jsonl -truth data/fixtures/gabarito.json -format json
go test ./...
go vet ./...
```

Para comparar um arquivo anonimizado sem métricas rotuladas, use `go run ./cmd/loginguard compare -events caminho/eventos.jsonl`. O campo `avaliacao` será `null` no JSON. Use `compare -h` para consultar as opções.

## Estrutura

| Caminho | Conteúdo |
|---|---|
| `cmd/loginguard/` | Ponto de entrada da CLI |
| `src/` | Contrato de eventos, replay, avaliação e formatação |
| `tests/` | Testes automatizados, incluindo o executável real |
| `docs/` | Relatório do incidente e descrição para a DIO |
| `data/fixtures/` | Eventos estáticos e gabarito separado |
| `.gitignore` e `go.mod` | Regras de versionamento e módulo Go |

Os limiares da V1 são definidos em `src/replay/`. A CLI usa a saída de terminal e dispensa arquivos visuais e configuração externa.

## Entrada e avaliação

Cada linha não vazia é um objeto JSON com seis campos obrigatórios:

```json
{"id":"evt001","timestamp":"2025-04-07T07:00:20-03:00","origem":"origem-a","conta":"conta-b","servico":"portal","resultado":"rejeicao"}
```

- `id` é único no arquivo. `origem`, `conta` e `servico` são chaves estáveis. Use pseudônimos consistentes para origens e contas e omita credenciais, dados pessoais e logs brutos.
- As quatro chaves aceitam ASCII alfanumérico, sublinhado e hífen, de 1 a 64 caracteres, começando por letra ou número. Maiúsculas e minúsculas são distintas.
- `timestamp` segue RFC 3339, com segundos, fuso explícito e até nove casas decimais. A CLI converte para UTC e ordena por instante e, em empate, ID lexicográfico.
- `resultado` aceita `sucesso`, `rejeicao` e `erro_tecnico`. Use este último quando a falha for do serviço. A política conta somente rejeições. Um sucesso indica autenticação bem-sucedida e as permissões da conta pertencem à camada de autorização.
- O leitor ignora linhas em branco e rejeita o arquivo inteiro no primeiro erro, com o número da linha e código de saída 1. Isso inclui campos extras ou duplicados, resultados desconhecidos, IDs repetidos e linhas que excedam o limite do leitor de 64 KiB. Um arquivo vazio também falha.

A unidade de avaliação é **origem × serviço × janela fixa UTC de cinco minutos**, considerando apenas unidades com eventos observados. Cada janela inclui o início e exclui o fim. Um incidente que cruza uma janela pode corresponder a várias unidades positivas. A contagem de incidentes detectados neste relatório é a contagem de unidades positivas alertadas.

O gabarito opcional é um array JSON com um objeto por unidade observada. Cada objeto traz `inicio_utc`, `origem`, `servico`, `incidente` (booleano) e `eventos_legitimos_no_incidente` (array de IDs). Para unidade benigna, deixe o array vazio e a avaliação considera legítimos todos os seus sucessos e rejeições. Para unidade de incidente, liste os IDs legítimos de sucesso ou rejeição que ocorreram na mesma unidade. O avaliador verifica a cobertura completa e a pertinência dos IDs. O motor recebe apenas os eventos e toma suas decisões antes que a CLI abra o gabarito. Os dados incluídos são sintéticos e escritos como fixtures estáticas.

## Políticas

| Política | Alerta de suspeita | Ação hipotética |
|---|---|---|
| A | A quarta rejeição na unidade | Verificação adicional para eventos seguintes da mesma origem e serviço até o fim da janela |
| B | Primeiro instante em que a unidade acumula pelo menos quatro rejeições em três contas distintas | Verificação adicional nas contas com duas ou mais rejeições **no disparo**, dentro da mesma unidade. Se a condição de alerta ocorrer sem conta repetida, registra somente o alerta |

Cada política pode emitir um alerta por unidade. A simulação considera apenas sucessos e rejeições posteriores ao evento que disparou a ação, seguindo a ordenação por timestamp e ID. O escopo fica fixo até o fim da janela. O relatório registra o motivo, horário e atraso do primeiro alerta a partir do primeiro evento da unidade. No JSON versão 1, horários estão em UTC, decisões sem alerta têm `primeiro_alerta_utc` nulo, decisões sem ação têm `acao_hipotetica` nula e ações registram os IDs abrangidos em ordem de replay. Com gabarito, a avaliação inclui VP, FP, FN, VN e a quantidade de eventos legítimos entre os abrangidos por cada política.

Veja os resultados medidos e as limitações em [docs/relatorio-incidente.md](docs/relatorio-incidente.md). A [descrição para a DIO](docs/descricao-dio.md) pode ser usada no campo de descrição da entrega.

# V2 · Missão SOC

A V2 preserva o comando `compare`, os fixtures e as métricas da V1 acima. A nova missão combina eventos sintéticos de autenticação, rotas-isca e arquivos-isca. O replay é offline. A demo HTTP é um comando separado, vinculado ao loopback IPv4 do próprio ambiente.

## Executar a missão

```sh
go run ./cmd/loginguard mission -truth data/fixtures/gabarito-soc.json -simulate
go run ./cmd/loginguard mission -truth data/fixtures/gabarito-soc.json -simulate -format json
go run ./cmd/loginguard mission -truth data/fixtures/gabarito-soc.json -simulate -format html > painel-soc.html
```

Abra `painel-soc.html` como arquivo local. A página reúne a comparação, os cartões e a linha do tempo. A missão carrega `eventos-soc.jsonl` e `iscas.jsonl` de `data/fixtures/` por padrão. O gabarito, quando fornecido, é usado para avaliação. Sem `-simulate`, a política adaptativa emite propostas e a avaliação não contabiliza execução simulada. O gabarito precisa cobrir as unidades observadas nas três fontes.

| Sinal | Peso | Critério por janela |
|---|---:|---|
| Volume | 10 | Quatro rejeições de autenticação |
| Conta-isca | 20 | Pelo menos um evento com alias sintético aceito, excluídos os erros técnicos |
| Rota-isca | 20 | Pelo menos uma rota canônica observada |
| Multiplicidade de contas | 15 | Pelo menos três contas distintas com rejeição |
| Diversidade de rotas | 10 | Pelo menos duas rotas-isca distintas |
| Correlação entre serviços | 25 | Web e SMB associados ao mesmo alias sintético na janela |

Os pesos são aplicados uma vez por sinal. Uma ligação do mesmo alias entre origens distintas na janela promove em um nível uma unidade que já alcançou pelo menos médio. Isso não acrescenta pontos ao escore. Escores abaixo de 20 registram a ocorrência; a partir de 20 recomendam limitação; a partir de 40 alertam e propõem contenção temporária; a partir de 75 abrem um cartão crítico com recomendação de revisão humana. Uma rota-isca também cria uma triagem prioritária quando o escore ainda estiver abaixo de 40. A avaliação contabiliza essa triagem como alerta. O estado de severidade do cartão resume a janela completa.

Os aliases `backup_admin`, `financeiro_old` e `svc_monitoramento` são sintéticos. Os arquivos em `data/iscas/` são inertes, com IDs próprios e conteúdo fictício. Os eventos SMB da missão são observações estáticas. A abertura desses arquivos não tem instrumentação. A demo HTTP ao vivo não recebe usernames e a entrada dos eventos de isca do replay só aceita os três aliases definidos.

O executor em memória da adaptativa só registra contenção simulada para alto/crítico com um escopo de contas-isca após o fechamento da janela e com `-simulate`. A referência mantém o escopo e o momento hipotético definidos na V1. Os TTLs médio/alto/crítico são 1, 5 e 30 min por padrão e podem ser alterados por `-ttl-medium`, `-ttl-high` e `-ttl-critical`. As durações devem estar entre 1 e 30 min, ordenadas e em segundos inteiros. Médio recomenda limitação sem aplicá-la no replay. O executor não prorroga ações repetidas e encaminha reincidência de escopo à revisão durante a vigência ou nos 30 minutos após a expiração.

## Demo HTTP e operação Linux/Kali

Em um terminal, mantenha a demo ligada. Em outro, abra as rotas de teste no endereço local exibido:

```sh
go run ./cmd/loginguard demo -port 8080 -show-simulation
```

```sh
curl -i http://127.0.0.1:8080/admin-backup
curl -i http://127.0.0.1:8080/old-login
curl -i http://127.0.0.1:8080/portal-interno
curl -fsS http://127.0.0.1:8080/status
ss -ltn 'sport = :8080'
sed -n '1,5p' data/fixtures/iscas.jsonl
```

As três iscas respondem com 404 e um corpo inerte. `/status` mostra as observações retidas, contagens em janelas UTC de cinco minutos e, com `-show-simulation`, o estado ativo e o expirado de uma contenção simulada. O endereço de origem aparece como classe de loopback e o agente como categoria fixa. O servidor recusa métodos diferentes de GET/HEAD e requisições que declaram corpo. A retenção lógica é de 15 minutos, até 128 observações, sem persistência. Use Ctrl+C para encerrar. O atraso é simulado com orçamento e cancelamento, sem espera artificial no HTTP.

`ss` confirma o endereço local do listener. Os fixtures e `/status` são fontes para revisar eventos do próprio laboratório sem privilégios administrativos. Nftables ou Fail2ban seriam uma futura extensão para uma VM descartável dedicada, mediante aprovação e com preservação do acesso administrativo, expiração e rollback verificado. A V2 usa somente o executor em memória.

Consulte o [modelo de ameaças](docs/modelo-ameacas.md) e o [relatório da missão V2](docs/relatorio-soc-v2.md).

## Qualidade e aceitação

O [relatório de QA da V2](docs/qa-v2.md) descreve a cobertura, o workflow e os comandos locais. Os [cenários de aceitação](docs/aceitacao-soc.feature) são documentação Gherkin e têm mapeamento para a suíte Go.
