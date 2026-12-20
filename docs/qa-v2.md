# Revisão de qualidade da V2

Base pública conferida em modo somente leitura: `30a75f569e0accc0e15fe0dbc69bb5e709509f8b`. As mudanças desta revisão ficam no ramo local `qa-v2`.

## Matriz de auditoria inicial

| Área | Já coberto | Lacuna | Teste novo |
|---|---|---|---|
| HTTP | `TestDemoPrivacyAndRetention` exercita o handler, privacidade básica, limite de 128 e expiração da retenção | Contrato estruturado por caso e HEAD pelo cliente real | `TestDemoHTTPContract` e `TestDemoLoopback`; retenção e orçamento continuam no teste original |
| Dados V1 | `TestRead` valida formato, fusos, entrada malformada e IDs repetidos. `TestWindowAndAlertWithoutAction` cobre fronteira e erro técnico | Contrato combinado dos registros de isca, IDs entre fluxos e determinismo da V2 | `TestSOCEvidenceContract`, `TestSOCReplayOrder` |
| Dados sintéticos | `TestSOCDecoysRejectUnknownAliases` cobre conta-isca desconhecida | Guardar o esquema e os valores sintéticos dos três conjuntos de eventos publicados | `TestPublishedFixturePrivacy` |
| Política | `TestSOCMission` cobre correlação, métricas, origem compartilhada, dry-run e aplicação de referência | Isolar contribuição de cada sinal e saber quais eventos ficam fora do escopo ou fora do TTL | `TestAdaptiveSignals` e `TestSOCSimulationScope` |
| Executor | `TestContainmentConcurrentExpiryAndRecurrence` cobre concorrência, prazo, revisão e idempotência. `TestDelayConcurrencyCancellationAndBudget` cobre atraso | Nenhuma duplicação necessária | Suíte original executada também com detector de corrida |
| Entrega | `TestCLI` cobre integração da CLI V1 | Verificações padronizadas em push/PR e smoke do executável da V2 | Workflow local, smoke V1/V2, cobertura e govulncheck |

## Aceitação com Cucumber

[Oito cenários Gherkin em português](aceitacao-soc.feature) descrevem o comportamento observado de forma independente da implementação. Sem alerta significa somente que o critério de alerta não foi atingido. O rótulo de benignidade da filial pertence ao gabarito.

| Cenário | Verificação Go |
|---|---|
| Quatro rejeições na mesma conta | `TestAdaptiveSignals/mesma-conta` |
| Quatro rejeições espalhadas em três contas | `TestAdaptiveSignals/tres-contas` |
| Visita à rota-isca sem indício adicional | `TestAdaptiveSignals/rota`, `TestDemoLoopback` |
| Rejeição associada a uma conta-isca | `TestAdaptiveSignals/conta-isca` |
| Correlação web e SMB no mesmo alias | `TestAdaptiveSignals/correlacao`, `TestSOCMission` |
| Filial compartilhada rotulada benigna | `TestSOCMission` |
| Expiração no limite exato do TTL | `TestSOCSimulationScope`, `TestContainmentConcurrentExpiryAndRecurrence` |
| Reincidência encaminhada para revisão | `TestContainmentConcurrentExpiryAndRecurrence` |

O Gherkin dá a quem revisa a política um vocabulário comum para discutir evidências, decisões e gabaritos. Executar os mesmos cenários também em Godog exigiria steps, fixtures e manutenção paralelos. Nesta rodada, os testes Go são a verificação executável. Se houver demanda por execução via Cucumber, mantenha esse perfil em módulo Go separado sob `tests/bdd/`, com steps reutilizando fixtures e contratos existentes, sem dependência no build padrão. A feature é documentação de aceitação nesta entrega. [Referência oficial do Gherkin](https://cucumber.io/docs/gherkin/reference/)

## Revisão estática defensiva

- As verificações HTTP seguem o vínculo de loopback do servidor, a validação de Host e endereço do par e a projeção limitada das observações. As requisições de teste usam marcadores fictícios e são restritas ao handler ou a um listener efêmero local. `HEAD` gera o mesmo sinal de uma visita à isca, com resposta sem corpo na rede. Rotas normais e `/status` não geram sinais.
- A suíte manteve os testes de retenção, orçamento e expiração. Os novos cenários exercitam a organização em UTC, a rejeição de ID entre fontes, a validação de esquema e o intervalo de aplicação simulada. A lista de pseudônimos da fixture e o conteúdo exato dos arquivos-isca são salvaguardas sobre os dados publicados, com escopo limitado ao conjunto revisado.
- O workflow usa apenas `push` e `pull_request`, permissão `contents: read`, runner hospedado Ubuntu 24.04, credenciais de checkout não persistidas e cache compartilhado desativado. As duas ações oficiais estão pinadas pelo SHA completo. O arquivo não referencia secrets, deploy ou execução privilegiada. [Guia oficial de uso seguro do Actions](https://docs.github.com/en/actions/reference/security/secure-use), [checkout v6.0.2](https://github.com/actions/checkout/commit/de0fac2e4500dabe0009e67214ff5f5447ce83dd), [setup-go v6.2.0](https://github.com/actions/setup-go/commit/7a3fe6cf4cb3a834922a1244abfce67bcef6a0c5).
- Mantive `go 1.22` no módulo por compatibilidade e fixei Go 1.26.12 no CI, versão da linha suportada verificada no catálogo oficial. O único job tem etapas próprias de smoke e govulncheck. Qualquer erro de formatação, compilação, teste, corrida, vet, smoke, instalação ou execução do scanner falha o job. Um erro operacional, como base inacessível, é falha de verificação e deve ser interpretado separadamente de um achado. [Histórico de versões Go](https://go.dev/doc/devel/release), [govulncheck](https://go.dev/security/vuln/).

## Comandos de validação

Execute da raiz com Go 1.26.12. O perfil de cobertura registra instruções Go exercitadas no processo instrumentado. O executável testado via subprocesso é verificado funcionalmente e fica fora desse perfil.

```sh
gofmt -l cmd src tests
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
work=$(mktemp -d)
go test -count=1 -coverpkg=./... -coverprofile="$work/coverage.out" ./...
go tool cover -func="$work/coverage.out"
go build -buildvcs=false -o "$work/loginguard" ./cmd/loginguard
bash tests/smoke.sh "$work/loginguard"
GOBIN="$work" go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
"$work/govulncheck" -db https://vuln.go.dev ./...
```

## Resultados observados

| Verificação | Resultado local |
|---|---|
| Ambiente | Debian GNU/Linux 13, amd64, Go 1.26.12 |
| Formatação, testes regulares, detector de corrida, vet e build | Passaram |
| Cobertura agregada de instruções | 67,0%, sem meta de bloqueio |
| Smoke pelo executável | V1 com 18 eventos/4 unidades e V2 com 25 eventos/6 unidades; as métricas de referência foram preservadas |
| Workflow | YAML lido com PyYAML 6.0.3, eventos/permissões/pinagens conferidos e `actionlint` 1.7.7 sem diagnósticos |
| Govulncheck | v1.11.0, consulta à base oficial concluída; nenhuma vulnerabilidade indicada para o código analisado nessa execução. Resultado limitado à base e aos caminhos analisados. |
| Checagens externas | O workflow ainda não foi executado no GitHub. A execução no Kali e a automação executável em Cucumber não foram verificadas. |

Os testes e o build usam `-buildvcs=false` quando criam o binário explícito para checagem. Isso permite o mesmo smoke em worktree, checkout e ZIP, sem depender de metadados Git inseridos no binário. O código da CLI, os contratos de saída, os fixtures e as políticas permanecem nos bytes publicados no commit-base.
