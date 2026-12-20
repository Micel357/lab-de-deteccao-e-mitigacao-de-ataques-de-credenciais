# language: pt
Funcionalidade: Triagem e contenção simulada de eventos de laboratório

  Cenário: Quatro rejeições na mesma conta
    Dado quatro rejeições sintéticas na mesma conta, origem e janela de cinco minutos
    Quando a missão compara as políticas
    Então a adaptativa registra 10 pontos, severidade baixa e nenhum alerta
    E a referência sinaliza a quarta rejeição

  Cenário: Quatro rejeições espalhadas em três contas
    Dado quatro rejeições sintéticas em três contas comuns na mesma unidade
    Quando a missão calcula volume e multiplicidade
    Então a adaptativa recomenda limitação com 25 pontos e severidade média
    E a adaptativa fica sem alerta

  Cenário: Visita à rota-isca sem indício adicional
    Dado uma observação isolada em uma rota-isca do laboratório
    Quando a adaptativa processa essa observação
    Então a rota recebe triagem prioritária com 20 pontos e severidade média
    E o cartão registra o sinal para investigação

  Cenário: Rejeição associada a uma conta-isca
    Dado uma rejeição sintética que menciona o alias backup_admin
    Quando a adaptativa calcula os sinais da unidade isolada
    Então o sinal de conta-isca contribui 20 pontos
    E a decisão é recomendar limitação com severidade média e sem alerta

  Cenário: Correlação web e SMB no mesmo alias
    Dado uma observação web e um evento SMB fictício com o mesmo alias de conta-isca na mesma janela
    Quando a adaptativa associa as duas observações
    Então a correlação acrescenta 25 pontos e preserva os dois IDs na evidência
    E o cartão chega a 65 pontos e severidade alta neste cenário isolado

  Cenário: Filial compartilhada rotulada benigna
    Dado que o gabarito marca como benigna a unidade da filial com uma origem compartilhada
    Quando a missão processa quatro rejeições distribuídas em duas contas da filial
    Então a adaptativa registra 10 pontos, severidade baixa e nenhuma ação de contenção simulada
    E a avaliação registra o alerta da referência como falso positivo

  Cenário: Expiração no limite exato do TTL
    Dado uma ação de contenção simulada ativa com TTL de cinco minutos
    Quando chega o instante exato da expiração
    Então o evento de autenticação naquele instante fica fora do escopo simulado
    E o executor representa a ação expirada ao atingir seu TTL

  Cenário: Reincidência encaminhada para revisão
    Dado uma contenção simulada expirada e o mesmo escopo reincidente dentro do período de revisão
    Quando o executor recebe outra proposta para o escopo
    Então a nova proposta é encaminhada à revisão humana
    E o reenvio do ID anterior mantém a expiração original
