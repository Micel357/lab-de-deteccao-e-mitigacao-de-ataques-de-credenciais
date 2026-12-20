# Relatório da missão SOC V2

## Resultado do replay

O exercício processou 25 eventos estáticos em seis unidades de origem pseudônima, serviço de referência `portal` e janela fixa de cinco minutos UTC. Duas unidades correspondem ao mesmo incidente fictício e quatro são benignas. Ambas as políticas receberam a mesma linha do tempo. A referência A usa os eventos de autenticação; a adaptativa também usa as evidências web e SMB.

| Medida | Referência A | Adaptativa |
|---|---:|---:|
| Verdadeiros positivos (VP), de 2 unidades positivas | 1 | 2 |
| Falsos negativos (FN), de 2 unidades positivas | 1 | 0 |
| Falsos positivos (FP), de 4 unidades benignas | 1 | 0 |
| Verdadeiros negativos (VN), de 4 unidades benignas | 3 | 4 |
| Eventos legítimos abrangidos, de 11 eventos legítimos de autenticação | 4 | 1 |

A unidade `origem-x` abriu às 10:00:00 UTC de 7 de abril de 2025. O primeiro evento nela ocorreu às 10:00:05. A referência sinalizou a quarta rejeição às 10:00:35, após **30 s**. A adaptativa sinalizou a rota `/admin-backup` em `w01` às 10:00:11, após **6 s**. O acesso à isca foi tratado como prioridade de triagem. Ao fechar a janela, já havia rejeições em três contas, duas rotas-isca e correlação web/SMB no alias `backup_admin`, com os IDs `w01`, `s01` e `s02` sustentando a investigação. O cartão final de `origem-x` marcou 100 pontos e severidade crítica.

Na unidade `origem-y`, `s02` entrou às 10:00:39. A evidência anterior em `origem-x` permitiu sinalizar a segunda unidade no instante de chegada, **0 s** a partir de seu primeiro evento. Essa unidade alcançou 45 pontos e subiu de alto para crítico pela distribuição do mesmo alias em duas origens. A referência não sinalizou essa unidade. Na filial compartilhada, as quatro rejeições de duas contas produziram um falso positivo da referência. A adaptativa ficou em baixo, com 10 pontos e sem ação.

### Tempos de contenção simulada

O denominador temporal é o primeiro evento de cada unidade, em ambas as políticas. A referência V1 modela uma ação hipotética imediata após o alerta. Com `-simulate`, a adaptativa representa revisão humana no fechamento da janela, às 10:05:00 UTC. Em `origem-x`, isso corresponde a **30 s** na referência e **295 s** na adaptativa. Em `origem-y`, a adaptativa iniciou a contenção simulada após **261 s**, sem ação na referência. Os dois cartões críticos receberam TTL de 30 min, com expiração às 10:35:00 UTC. Apenas `i09`, um sucesso rotulado legítimo posterior à janela original, entrou no escopo da adaptativa. O erro técnico `i10` ficou fora do cálculo de impacto. A tabela conta eventos, sem inferir quantos usuários teriam sido afetados.

O fixture foi preparado para investigar padrões específicos. As métricas são contagens deste replay e os tempos correspondem a unidades individuais. A severidade e os pesos são hipóteses de laboratório. A decisão do analista precisa considerar telemetria independente e a possibilidade de usuários legítimos compartilharem uma origem. O uso de contas-isca sintéticas ajuda a isolar o escopo da ação simulada, sem estabelecer identidade ou intenção.

## Reprodução

```sh
go run ./cmd/loginguard mission -truth data/fixtures/gabarito-soc.json -simulate
go run ./cmd/loginguard mission -truth data/fixtures/gabarito-soc.json -simulate -format json
go run ./cmd/loginguard mission -truth data/fixtures/gabarito-soc.json -simulate -format html > painel-soc.html
```

A demonstração HTTP pode ser verificada separadamente com as instruções do README. A telemetria ao vivo é volátil e a missão usa exclusivamente os fixtures empacotados. A visualização de TTL em `/status` calcula os estados inicial e expirado com um relógio virtual, sem deixar a requisição pendente por um minuto.

## Verificação no ambiente de trabalho

Debian GNU/Linux 13, amd64, Go 1.24.13. Rodei `gofmt`, `go test -count=1 ./...`, `go test -race -count=1 ./...` e `go vet ./...`. Os testes verificaram, entre outros pontos, a regressão da V1, a decisão para a filial, a independência do escopo de avaliação, o TTL, a duplicação concorrente, o cancelamento do atraso e a retenção das observações. Confirmei os totais da V1 pelo executável, a igualdade byte a byte de duas saídas JSON da missão e a geração do painel HTML com as duas políticas e a linha do tempo.

Na demo executada em `127.0.0.1`, as três rotas devolveram 404 inerte. `/status` mostrou três observações com 25 ms de atraso virtual cada, classe de origem `loopback-v4`, agente reduzido à categoria `curl` e as duas projeções de TTL. Os valores marcadores inseridos na consulta, cookie e restante do agente ficaram fora dos registros. O pedido com Host divergente recebeu 403. Verifiquei o HTML emitido pela CLI; a inspeção visual em navegador e a execução em Kali ficaram pendentes.
