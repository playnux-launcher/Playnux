# Playnux Core

O Core contém as regras e os serviços do Playnux. A UI System e os temas usam
APIs distintas; plugins são executáveis Go carregados pelo host. Cada domínio
fica responsável pelo próprio processamento e persistência, enquanto `app`
conecta os serviços nos casos de uso.

## Estrutura

| Pacote | Responsabilidade |
| --- | --- |
| `api/system` | Contrato e DTOs consumidos pela UI System via Wails. `app.App` implementa `system.API`; `ui/host` adapta as chamadas do frontend. |
| `api/theme` | Descoberta, validação e entrega dos assets de temas instalados. O protocolo do iframe continua definido e executado pelo runtime TypeScript em `ui/frontend/src/theme/runtime/bridge.ts`. |
| `app` | Composição dos serviços e coordenação dos casos de uso. A UI não deve depender dos detalhes internos dos domínios. |
| `game` | Modelo compartilhado do jogo. |
| `library` | Consulta, edição, importação, favoritos, ocultos, pastas e sessões de jogo. |
| `sources` | Sincronização/importação das fontes e integração com seus provedores. `sources/contracts` contém os contratos usados pelos provedores. `sources/builtin/{linux,emulation}` são os plugins embutidos de Local e Emulação. |
| `auth` | Login, contas e sessões autenticadas. |
| `metadata` | Ordem de prioridade e preenchimento dos campos ausentes. |
| `artwork` | Download, armazenamento, otimização, busca e cache de imagens. |
| `emulation` | Serviço de emulação e pastas de ROM usados pelo plugin embutido; `emulation/types` guarda seus tipos sem dependência do serviço. |
| `plugins` | Estado, configurações, dados, expiração, falhas e propriedades dos plugins. `plugins/api` define o contrato público e `plugins/host` carrega os binários. |
| `catalog` | Validação e download de pacotes oficiais. |
| `settings` | Preferências persistidas. |
| `runner` | Preparação e execução de jogos, compatibilidade e observação de processos. |
| `database` | SQLite, migrações, repositórios e persistência. |

## Fluxos entre APIs

A UI System conversa com `system.API`, implementada pelo `app.App` e registrada
pelo host Wails. Temas recebem seu estado e enviam ações pelo protocolo
`playnux:theme` v3; o runtime do frontend valida e encaminha essas mensagens ao
host. Playnux Dark é um tema embutido em
`ui/frontend/src/theme/builtin/playnux-dark/` que usa a mesma Theme API e o mesmo
runtime dos temas instaláveis. Plugins implementam os contratos em
`plugins/api`; `plugins/host` os carrega, e os serviços de domínio chamam as
capacidades declaradas por eles.

A API de fontes em `sources/contracts` descreve capacidades de provedores. O
Core coordena sincronização e persistência; cada provedor implementa sua própria
integração com a loja ou fonte local.

## Mudanças de contrato

`plugins/api` e `sources/contracts` são dependências públicas dos plugins
separados. Ao alterá-las, atualize o SDK e os plugins oficiais e reconstrua os
binários para a mesma versão da API. As bindings do Wails são geradas a partir
do contrato `api/system`.

## Adição manual de jogo

A UI mantém o formulário e envia os valores preenchidos. A biblioteca valida
os campos e salva o jogo, aplicando somente as regras de domínio necessárias,
como normalizar caminhos e manter IDs e origem consistentes.
