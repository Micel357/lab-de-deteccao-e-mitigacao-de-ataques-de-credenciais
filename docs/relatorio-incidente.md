# Relatório do incidente sintético

## Evidência observada

O replay processou 18 eventos em quatro unidades de origem, serviço e janela fixa de cinco minutos UTC. O gabarito marcou uma unidade como incidente e três como benignas. A unidade positiva representa um cenário fictício com rejeições em várias contas no serviço `portal`.

| Métrica | Política A | Política B |
|---|---:|---:|
| Unidades de incidente detectadas | 1 de 1 | 1 de 1 |
| Falsos positivos | 1 | 0 |
| Falsos negativos | 0 | 0 |
| Verdadeiros negativos | 2 | 3 |
| Eventos legítimos abrangidos pela ação hipotética | 4 | 1 |
| Primeiro alerta na unidade de incidente | 10:00:35 UTC (+30 s) | 10:00:35 UTC (+30 s) |

Data dos eventos e alertas: 7 de abril de 2025. O atraso é medido a partir do primeiro evento registrado na respectiva unidade.

- **Filial compartilhada.** Quatro rejeições concentradas em duas contas acionaram A às 10:00:40 UTC, 30 segundos após o primeiro evento da unidade. Os dois sucessos posteriores, `f05` e `f06`, teriam recebido verificação adicional. B ficou sem alerta porque a unidade teve rejeições em duas contas.
- **Incidente fictício.** A quarta rejeição ocorreu às 10:00:35 UTC e completou três contas distintas com rejeição. A abrangeu `i05`, `i06` e `i07`. B restringiu a ação à conta `i-a`, a única com duas rejeições no disparo, e abrangeu `i05` e `i07`. O gabarito identifica `i06` e `i07` como legítimos. A diferença é de um evento legítimo no incidente e de dois na filial.
- **Ruído.** A rejeição isolada às 10:04:59 UTC ficou na primeira janela. O erro técnico às 10:05:00 UTC abriu a unidade seguinte, que terminou com zero rejeições. Nenhuma das políticas emitiu alerta nessas unidades. Os três erros técnicos dos fixtures contribuíram apenas para o contador de erros.

## Interpretação

O alerta marca um padrão suspeito. A confirmação depende de evidências adicionais, como registros do provedor de identidade, contexto de acesso e telemetria de disponibilidade. Origens compartilhadas, volume legítimo em várias contas, ataques focados em uma conta e atividade distribuída no tempo ou em várias origens podem alterar a relação entre falsos positivos e falsos negativos. Janelas fixas dividem sinais próximos de seus limites. Uma única unidade positiva em dados sintéticos permite comparar estas decisões no laboratório. A eficácia em produção permanece em aberto.

Para defesa em camadas, combine MFA resistente a phishing quando disponível, avaliação de risco no provedor de identidade e trilhas de auditoria com acesso restrito. Valide separadamente a autorização por função e menor privilégio. Monitore rejeições e erros técnicos em séries distintas e correlacione alertas com dados de disponibilidade. Antes de considerar ações reais, calibre os limiares com dados representativos rotulados e meça o impacto sobre usuários legítimos.

## Reprodução e validação

```sh
gofmt -l cmd src tests
go test ./...
go vet ./...
go run ./cmd/loginguard compare -events data/fixtures/eventos.jsonl -truth data/fixtures/gabarito.json
go run ./cmd/loginguard compare -events data/fixtures/eventos.jsonl -truth data/fixtures/gabarito.json -format json
```

Validação local executada no Debian GNU/Linux 13, amd64, com Go 1.24.13. `gofmt -l` retornou sem arquivos, os testes e o `go vet` passaram e os dois formatos apresentaram as mesmas métricas. A execução no Kali Linux ficou pendente.
