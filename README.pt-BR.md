# Overload

[English](./README.md) | Português (BR)

API REST e aplicação web para organizar exercícios e montar rotinas semanais de treino com controle de acesso por usuário.

[![.NET 10.0](https://img.shields.io/badge/.NET-10.0-512BD4?style=flat-square)](https://dotnet.microsoft.com/)
[![Angular 22.3](https://img.shields.io/badge/Angular-22.3-DD0031?style=flat-square)](https://angular.dev/)
[![PostgreSQL 18](https://img.shields.io/badge/PostgreSQL-18-4169E1?style=flat-square)](https://www.postgresql.org/)
[![Redis](https://img.shields.io/badge/Redis-Latest-DC382D?style=flat-square)](https://redis.io/)
[![CI](https://img.shields.io/github/actions/workflow/status/m2theuss/overload-csharp/ci.yml?style=flat-square&label=CI)](https://github.com/m2theuss/overload-csharp/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-green?style=flat-square)](./overload/LICENSE)

[Visão Geral](#visão-geral) | [Arquitetura e Stack Tecnológica](#arquitetura-e-stack-tecnológica) | [Estrutura do Repositório](#estrutura-do-repositório) | [Pré-requisitos e Execução Local](#pré-requisitos-e-execução-local) | [Testes e Integração Contínua (CI/CD)](#testes-e-integração-contínua-cicd) | [Funcionalidades Implementadas](#funcionalidades-implementadas) | [Licença](#licença)

## Visão Geral

O Overload permite que usuários criem uma conta, mantenham seu catálogo pessoal de exercícios e agrupem esses exercícios em rotinas semanais com ordem de execução, séries e repetições.

Escopo atual do repositório:

- **Backend API (`overload/`)**: API REST em ASP.NET Core 10 com persistência em PostgreSQL, armazenamento de refresh tokens em Redis, autenticação JWT, verificação de propriedade por usuário, health checks e tratamento global de erros.
- **Frontend Web (`frontend/`)**: Aplicação Angular 22 com tela de login, proteção de rotas, interceptor HTTP de autenticação, página inicial e listagem/criação de exercícios.
- **Testes Automatizados (`overload.Tests/`)**: Testes de integração dos serviços usando xUnit, Moq e SQLite em memória.
- **Teste de Carga (`loadtest/`)**: Gerador de carga próprio em Go que simula cadastro de usuários e tráfego ativo na API.
- **Coleção Manual de API (`bruno/`)**: Coleção do Bruno para chamadas locais nos endpoints.

## Arquitetura e Stack Tecnológica

### Fluxo do Sistema

```mermaid
flowchart LR
    Client["Frontend Angular 22 (Navegador)"]
    API["API ASP.NET Core 10"]
    Controllers["Controllers"]
    Services["Services e Result Pattern"]
    EF["EF Core 10 (MyContext)"]
    DB[("PostgreSQL 18")]
    Redis[("Redis (Refresh Tokens)")]

    Client -->|"HTTP / JSON + Bearer JWT + Cookie HttpOnly"| API
    API --> Controllers
    Controllers --> Services
    Services --> EF
    EF --> DB
    Services -->|"Salva e valida refresh tokens"| Redis
```

### Stack Tecnológica

| Camada | Tecnologias e Bibliotecas |
| --- | --- |
| Runtime Backend | .NET 10.0 (`net10.0`), C#, ASP.NET Core 10 |
| Banco de Dados e ORM | PostgreSQL (`postgres:18-alpine`), Entity Framework Core 10, Npgsql (`10.0.3`) |
| Armazenamento de Tokens | Redis (`redis:latest`), `StackExchange.Redis` (`3.5.0`) |
| Autenticação e Segurança | `Microsoft.AspNetCore.Authentication.JwtBearer` (`10.0.13`), `System.IdentityModel.Tokens.Jwt` (`8.23.0`), `BCrypt.Net-Next` (`4.2.0`) |
| Configuração e Docs | `DotNetEnv` (`3.2.0`), `Microsoft.AspNetCore.OpenApi` (`10.0.*`), `Swashbuckle.AspNetCore` (`10.3.0`) |
| Frontend | Angular (`22.3.0`), TypeScript (`~6.0.2`), RxJS (`~7.8.0`), SCSS |
| Testes Backend | xUnit (`2.9.3`), Moq (`4.21.0`), `Microsoft.EntityFrameworkCore.Sqlite` (`10.0.14`), Coverlet (`6.0.4`) |
| Testes e Formatação Frontend | Vitest (`5.0.0`), jsdom (`31.0.0`), Prettier (`3.8.1`) |
| Teste de Carga | Go (`1.22`) com cliente HTTP da biblioteca padrão |
| Containers e CI | Docker (multi-stage `aspnet:10.0-noble-chiseled`), Docker Compose, GitHub Actions |

### Padrões e Principais Decisões Técnicas

- **Estrutura em Camadas no Backend**: Separa rotas HTTP (`Controllers/`), regras de negócio (`Services/`), contratos de entrada e saída (`DTOs/`), modelos e enums (`Entities/`) e persistência (`Data/`).
- **Result Pattern com ProblemDetails**: Os serviços retornam `Result<T>` com um enum `ErrorCode` (`Common/Shared/Result.cs`). O método `ResultExtension.ToActionResult` converte falhas em respostas RFC 7807 `ProblemDetails` com o status HTTP correspondente, e o `GlobalExceptionHandler` captura exceções não tratadas.
- **Access Token JWT de Curta Duração e Refresh Token no Redis**: `POST /api/Auth/login` gera um access token curto (atualmente configurado com TTL de 1 minuto em `AuthService.cs`) e um refresh token de 15 dias salvo no Redis com expiração automática por TTL e enviado ao cliente em um cookie `HttpOnly` e `Secure` (`jwtrefresh`). O endpoint `POST /api/Auth/refresh` valida o cookie no Redis antes de emitir um novo access token.
- **Autorização por Proprietário**: Os endpoints protegidos leem a claim `id` do JWT (`ClaimsPrincipalExtension`) para garantir que cada usuário só acesse, altere ou remova seus próprios exercícios e rotinas.
- **Integridade do Banco e Migrations na Inicialização**: O mapeamento das tabelas fica em `Data/Configurations/` com Fluent API, incluindo índices únicos em `User.Email` e `User.Username`. O `Program.cs` executa `dbContext.Database.Migrate()` automaticamente ao iniciar a aplicação.
- **Serialização JSON Legível**: `JsonStringEnumConverter` serializa enums como texto (`Chest`, `FreeWeight`, `Monday`), e `SafeDateOnlyConverter` trata campos `DateOnly`.
- **Health Checks**: `GET /health` executa a verificação `self-api` e `DatabaseHelthCheck` (`Database.CanConnectAsync()`), usados pelo CI e pelo gerador de carga em Go para validar se a API está pronta.
- **Frontend Angular Moderno**: Usa Standalone Components com rotas em carregamento sob demanda (`loadComponent`), Signals (`signal` e `httpResource`), controle de fluxo nativo (`@if`, `@for`), Reactive Forms, guard funcional (`CanActivateFn`) e interceptor HTTP funcional (`HttpInterceptorFn`).

### Endpoints da API

| Método | Rota | Acesso | Descrição |
| --- | --- | --- | --- |
| `GET` | `/health` | Público | Verifica disponibilidade da API e do PostgreSQL |
| `GET` | `/api/User` | Público | Retorna mensagem com a versão da API |
| `POST` | `/api/User` | Público | Cadastra um novo usuário |
| `GET` | `/api/User/info` | JWT | Retorna username e ID do usuário autenticado |
| `POST` | `/api/Auth/login` | Público | Autentica por username ou e-mail, retorna Bearer token e define o cookie `jwtrefresh` |
| `POST` | `/api/Auth/refresh` | Cookie (`jwtrefresh`) | Valida o refresh token no Redis e retorna um novo Bearer token |
| `POST` | `/api/exercises` | JWT | Cria um exercício para o usuário autenticado |
| `GET` | `/api/exercises` | JWT | Lista os exercícios do usuário autenticado |
| `PATCH` | `/api/exercises/{exerciseId}` | JWT | Atualiza parcialmente um exercício do usuário |
| `DELETE` | `/api/exercises/{id}` | JWT | Remove um exercício do usuário |
| `POST` | `/api/routines` | JWT | Cria uma rotina de treino |
| `GET` | `/api/routines` | JWT | Lista as rotinas do usuário autenticado |
| `POST` | `/api/routines/{routineId}/exercises` | JWT | Adiciona um exercício a uma rotina com ordem, séries e repetições |
| `GET` | `/api/routines/{routineId}/exercises` | JWT | Lista os exercícios da rotina na ordem de execução |

## Estrutura do Repositório

```text
overload-csharp/
├── .github/
│   └── workflows/
│       └── ci.yml                 # Pipeline GitHub Actions (restore, testes, compose, health check)
├── bruno/
│   └── overload_csharp/           # Coleção HTTP do Bruno para chamadas manuais
├── frontend/
│   ├── src/app/
│   │   ├── core/                  # AuthService (login, armazenamento de token, logout)
│   │   ├── errors/not-found/      # Página 404
│   │   ├── guard/                 # authGuard funcional
│   │   ├── interceptors/          # authInterceptor funcional (header Bearer + logout em 401)
│   │   ├── pages/
│   │   │   ├── exercises/         # Listagem e cadastro de exercícios
│   │   │   ├── home/              # Página inicial consumindo GET /api/user
│   │   │   └── user/              # Componente de formulário de login
│   │   └── services/              # ExercisesService
│   ├── angular.json
│   └── package.json
├── loadtest/
│   ├── go.mod                     # Módulo Go 1.22 do gerador de carga
│   └── main.go                    # Teste de carga com escalonamento por estágios ou RPS fixo
├── overload/
│   ├── Common/                    # Result<T> e SafeDateOnlyConverter
│   ├── Controllers/               # Endpoints de Auth, User, Exercise e Routine
│   ├── Data/                      # MyContext e configurações EF Core
│   ├── DTOs/                      # Objetos de transferência de entrada e saída
│   ├── Entities/                  # Entidades e enums do domínio
│   ├── Exceptions/                # GlobalExceptionHandler e ApiBaseException
│   ├── Extensions/                # Configuração JWT, DI, helpers de Claims e Result
│   ├── HealthChecks/              # Health check do banco de dados
│   ├── Migrations/                # Histórico de migrations do EF Core
│   ├── Properties/                # launchSettings.json (portas 5071 e 7056)
│   ├── Services/                  # Regras de negócio de Auth, User, Exercise e Routine
│   ├── Utils/                     # Geração e validação de JWT
│   ├── LICENSE                    # Licença MIT
│   ├── Program.cs                 # Bootstrap da API, middlewares e migration na subida
│   └── overload-csharp.csproj
├── overload.Tests/
│   ├── Common/                    # IntegrationTestBase e helpers de seed
│   ├── Data/                      # ContextHandler SQLite em memória e contexto de falha
│   ├── Fixtures/                  # Fixture de DI e collection do xUnit
│   ├── Services/                  # Testes de integração dos serviços
│   └── overload.Tests.csproj
├── .env.exemple                   # Exemplo de variáveis de ambiente
├── docker-compose.yaml            # Serviços da API, PostgreSQL 18 e Redis
├── Dockerfile                     # Imagem multi-stage .NET 10
├── overload-csharp.sln            # Arquivo da solution
├── README.md                      # Documentação principal (Inglês)
└── README.pt-BR.md                # Documentação em Português (BR)
```

## Pré-requisitos e Execução Local

### Pré-requisitos

- [.NET 10 SDK](https://dotnet.microsoft.com/download) (`net10.0`)
- [Node.js](https://nodejs.org/) e `npm` (`packageManager` definido como `npm@11.16.0` em `frontend/package.json`)
- [Docker e Docker Compose](https://www.docker.com/) (ou instâncias locais de PostgreSQL 18 e Redis)
- Opcional: ferramenta CLI `dotnet-ef` (`dotnet tool install --global dotnet-ef`) para criar ou aplicar migrations manualmente
- Opcional: [Go 1.22+](https://go.dev/dl/) para compilar ou rodar o teste de carga em `loadtest/`

### Variáveis de Ambiente

O backend carrega variáveis de um arquivo `.env` (via `DotNetEnv`) e de variáveis de ambiente do sistema. Veja o modelo em `.env.exemple` na raiz do repositório.

Para execução local (`dotnet run`):

```env
ConnectionStrings__PostgresConnection=Host=localhost;Port=5432;Database=overload_db;Username=postgres;Password=sua-senha
AuthConfiguration__Key=substitua-por-uma-chave-aleatoria-com-pelo-menos-32-caracteres
```

Para Docker Compose (`docker-compose.yaml`), defina também as variáveis do PostgreSQL:

```env
POSTGRES_DB=overload_db
POSTGRES_USER=postgres
POSTGRES_PASSWORD=sua-senha
AuthConfiguration__Key=substitua-por-uma-chave-aleatoria-com-pelo-menos-32-caracteres
```

Observação sobre o Redis: o `Program.cs` conecta hoje no Redis com `ConnectionMultiplexer.Connect("localhost")` na porta `6379`, sem ler host ou senha da configuração. Mantenha uma instância Redis acessível em `localhost:6379` ao rodar o backend localmente.

### Opção 1: Rodar os Serviços com Docker Compose

Na raiz do repositório, crie o arquivo `.env` com as variáveis acima e execute:

```bash
docker compose up -d --build
```

Portas expostas no `docker-compose.yaml`:

- Container da API: `http://localhost:5000` (mapeado para a porta `8080` do container, health check em `http://localhost:5000/health`)
- PostgreSQL 18: `127.0.0.1:5432`
- Redis: `localhost:6379`

### Opção 2: Rodar o Backend Localmente

Garanta que PostgreSQL e Redis estejam ativos localmente, configure o arquivo `.env` e execute a partir da raiz do repositório:

```bash
dotnet restore overload-csharp.sln
dotnet ef database update --project overload/overload-csharp.csproj
dotnet run --project overload/overload-csharp.csproj --launch-profile http
```

Perfis disponíveis em `overload/Properties/launchSettings.json`:

- `http`: `http://localhost:5071`
- `https`: `https://localhost:7056` e `http://localhost:5071`

Observação: o `Program.cs` também chama `dbContext.Database.Migrate()` na subida, aplicando migrations pendentes automaticamente quando a API inicia.

### Rodar o Frontend Angular Localmente

Os serviços do Angular apontam hoje para `http://localhost:5071`, então inicie o backend com o perfil `http` antes. Depois, dentro da pasta `frontend/`:

```bash
cd frontend
npm install
npm start
```

O servidor de desenvolvimento executa `ng serve` em `http://localhost:4200`. Rotas disponíveis:

- `/login`: Tela de login (aceita username ou e-mail)
- `/home`: Página inicial autenticada (protegida pelo `authGuard`)
- `/exercises`: Listagem e cadastro de exercícios (protegida pelo `authGuard`)

## Testes e Integração Contínua (CI/CD)

### Testes do Backend

Execute a suíte xUnit a partir da raiz do repositório:

```bash
dotnet test overload.Tests/overload.Tests.csproj
```

O projeto de testes usa SQLite em memória (`Microsoft.EntityFrameworkCore.Sqlite`), dispensando PostgreSQL para rodar os testes.

### Testes do Frontend

Dentro da pasta `frontend/`:

```bash
npm test
```

O comando executa o builder `@angular/build:unit-test` com Vitest e jsdom.

### Teste de Carga

Dentro da pasta `loadtest/`, execute o gerador de carga em Go apontando para uma instância ativa da API:

```bash
cd loadtest
go run . -p 5071 -q
```

Use `-v` para saída detalhada por estágio ou `--upc <rps>` para taxa fixa de requisições por segundo. A ferramenta valida `GET /health`, cria e autentica um pool de usuários e executa operações de leitura, escrita e remoção exibindo percentis de latência (`P50`, `P95`, `P99`).

### Integração Contínua (CI)

O workflow do GitHub Actions está em [`.github/workflows/ci.yml`](./.github/workflows/ci.yml) e roda a cada `push` em `ubuntu-latest`:

1. Faz checkout do repositório (`actions/checkout@v7`).
2. Instala o `.NET 10.0.x` (`actions/setup-dotnet@v6`).
3. Executa `dotnet restore` e `dotnet test`.
4. Gera o arquivo `.env` a partir do secret `ENV_FILE`.
5. Sobe os containers com `docker compose up -d`.
6. Consulta `http://localhost:5000/health` com `curl` e valida se a resposta contém `Healthy`.

## Funcionalidades Implementadas

### Backend (.NET 10)

- Cadastro de usuários com índices únicos de e-mail e username e hash de senha com BCrypt.
- Autenticação JWT usando username ou e-mail.
- Armazenamento de refresh token no Redis com expiração automática por TTL e endpoint de renovação via cookie `HttpOnly` (`POST /api/Auth/refresh`).
- Criação, listagem, atualização parcial e remoção de exercícios (`POST`, `GET`, `PATCH`, `DELETE`) com autorização por proprietário.
- Criação e listagem de rotinas de treino e vínculo ordenado de exercícios (`sets`, `reps`, `order`).
- Result Pattern, RFC 7807 `ProblemDetails` e tratamento global de exceções.
- Endpoint de health check (`GET /health`) validando disponibilidade da API e do PostgreSQL.
- Dockerfile multi-stage e Docker Compose com serviços de API, PostgreSQL 18 e Redis.

### Frontend (Angular 22)

- Aplicação Angular 22 com Standalone Components, Signals e rotas lazy-loaded.
- Tela de login com Reactive Forms aceitando username ou e-mail.
- `authGuard` funcional para proteção de rotas e `authInterceptor` funcional para envio do Bearer token e tratamento de respostas `401`.
- Página Home (`httpResource`) e página de Exercícios com listagem e cadastro.

### Testes, Ferramentas e CI

- Suíte de testes de integração dos serviços com xUnit, Moq e SQLite em memória.
- Configuração de testes unitários no frontend com Vitest e jsdom.
- Gerador de carga HTTP próprio em Go (`loadtest/`) com suporte a escalonamento por estágios e RPS fixo.
- Coleção HTTP do Bruno (`bruno/overload_csharp/`) para chamadas manuais nos endpoints.
- Pipeline de CI no GitHub Actions executando restore, testes do backend, subida via Docker Compose e verificação de `/health`.

## Licença

Este projeto está sob a licença MIT. Consulte [`overload/LICENSE`](./overload/LICENSE) para mais detalhes.
