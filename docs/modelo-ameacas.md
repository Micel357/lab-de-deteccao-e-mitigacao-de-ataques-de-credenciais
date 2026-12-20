# Modelo de ameaças da V2

A CLI processa arquivos locais de exercício. A demo HTTP recebe requisições exclusivamente em IPv4 loopback. O painel é um arquivo HTML gerado pelo usuário. O serviço SMB é representado somente por fixtures. O estado de contenção existe em memória durante cada execução.

| Fronteira | Risco | Controle verificado no código |
|---|---|---|
| HTTP local | Retenção de dados sensíveis ou atribuição incorreta | A demo exige loopback e Host igual ao endereço do listener. Ignora cabeçalhos de encaminhamento, retém uma classe de agente de vocabulário fixo após ler no máximo 96 bytes, guarda a classe loopback e usa apenas rotas canônicas. Cookies e valores de consulta ficam fora da telemetria. Recusa requisições que declaram corpo e não lê o corpo na aplicação. |
| Dados da missão | Entrada inválida ou carga excessiva | Esquema dos eventos, aliases de conta-isca aceitos explicitamente, IDs únicos, limite de 10.000 eventos e limite por arquivo. A aplicação exige arquivos locais regulares e verifica sua identidade após a abertura. Operar em diretório controlado: outro processo com escrita concorrente no caminho pode interferir na abertura. |
| HTML | Injeção de marcação e navegação a destinos externos | `html/template` escapa os dados apresentados. A página dispensa scripts, ativos remotos e links dinâmicos e contém uma política de conteúdo que restringe recursos. |
| Recursos e retenção | Exaustão de conexões, memória ou tempo | Limite de 16 conexões, timeouts, HTTP sem keep-alive, buffers limitados, 128 observações e 15 min de retenção lógica. A demo faz limpeza a cada minuto e ao acessar as observações. O atraso é virtual, com quatro simulações concorrentes e orçamento de 2 s por processo, debitado em parcelas de 25 ms. |
| Contenção | Isolamento indevido, duplicação ou TTL excedido | Escopo adaptativo limitado às contas-isca da unidade, com execução explícita em memória. Idempotência, limite de 2.048 decisões registradas, sincronização, expiração inclusiva no instante final e revisão se o mesmo alias de origem reaparecer durante a ação ou até 30 min após o fim. Uma origem compartilhada é sinal contextual. |

A porta local pode ser acessada por outros processos com acesso à mesma interface. Use um ambiente próprio para a demo e dados sintéticos. O laboratório não implementa identidade de usuários, coleta real de auditoria de arquivos, autenticação do painel, persistência ou execução de decisões fora do simulador. A seleção de sinais é heurística e a correlação por alias não identifica uma pessoa.

## Revisão estática manual

O catálogo desta sessão anunciou as skills do Codex Security. A skill de descoberta abriu, mas os recursos requeridos de orientação e armazenamento não ficaram acessíveis. Usei revisão estática manual do código e da configuração local, acompanhando a entrada até o registro, a saída HTML e a decisão de TTL. Conferi o vínculo de loopback e o Host, a projeção de dados da requisição, os limites de leitura e memória, a política do HTML e a inexistência de executor de firewall ou de comandos privilegiados. A validação funcional está registrada no relatório da V2.

A revisão se limita à aplicação, aos fixtures e ao comportamento observado no próprio laboratório. A segurança do navegador, a auditoria do compilador e da biblioteca padrão, o comportamento em redes compartilhadas e a validação no Kali permanecem fora dos resultados verificados.
