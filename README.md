# Overload

English | [Português (BR)](./README.pt-BR.md)

REST API and web application for organizing exercises and building weekly workout routines with per-user access control.

[![.NET 10.0](https://img.shields.io/badge/.NET-10.0-512BD4?style=flat-square)](https://dotnet.microsoft.com/)
[![Angular 22.3](https://img.shields.io/badge/Angular-22.3-DD0031?style=flat-square)](https://angular.dev/)
[![PostgreSQL 18](https://img.shields.io/badge/PostgreSQL-18-4169E1?style=flat-square)](https://www.postgresql.org/)
[![Redis](https://img.shields.io/badge/Redis-Latest-DC382D?style=flat-square)](https://redis.io/)
[![CI](https://img.shields.io/github/actions/workflow/status/m2theuss/overload-csharp/ci.yml?style=flat-square&label=CI)](https://github.com/m2theuss/overload-csharp/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-green?style=flat-square)](./overload/LICENSE)

[Overview](#overview) | [Architecture and Tech Stack](#architecture-and-tech-stack) | [Repository Structure](#repository-structure) | [Prerequisites and Local Setup](#prerequisites-and-local-setup) | [Testing and CI/CD](#testing-and-cicd) | [Implemented Features](#implemented-features) | [License](#license)

## Overview

Overload helps users register an account, maintain a personal catalog of exercises, and group those exercises into weekly routines with execution order, sets, and reps.

Current scope of the repository:

- **Backend API (`overload/`)**: Working REST API in ASP.NET Core 10 with PostgreSQL persistence, Redis-backed refresh token storage, JWT authentication, ownership checks, health checks, and global error handling.
- **Web Frontend (`frontend/`)**: Angular 22 application with login, route protection, HTTP auth interception, home status check, and exercise listing and creation.
- **Automated Tests (`overload.Tests/`)**: Service-level integration tests using xUnit, Moq, and in-memory SQLite.
- **Load Testing (`loadtest/`)**: Custom Go load generator that simulates user onboarding and active API traffic.
- **Manual API Collection (`bruno/`)**: Bruno request collection for local endpoint testing.

## Architecture and Tech Stack

### System Flow

```mermaid
flowchart LR
    Client["Angular 22 Frontend (Browser)"]
    API["ASP.NET Core 10 API"]
    Controllers["Controllers"]
    Services["Services and Result Pattern"]
    EF["EF Core 10 (MyContext)"]
    DB[("PostgreSQL 18")]
    Redis[("Redis (Refresh Tokens)")]

    Client -->|"HTTP / JSON + Bearer JWT + HttpOnly Cookie"| API
    API --> Controllers
    Controllers --> Services
    Services --> EF
    EF --> DB
    Services -->|"Store and validate refresh tokens"| Redis
```

### Tech Stack

| Layer | Technologies and Libraries |
| --- | --- |
| Backend Runtime | .NET 10.0 (`net10.0`), C#, ASP.NET Core 10 |
| Database and ORM | PostgreSQL (`postgres:18-alpine`), Entity Framework Core 10, Npgsql (`10.0.3`) |
| Token Store | Redis (`redis:latest`), `StackExchange.Redis` (`3.5.0`) |
| Authentication and Security | `Microsoft.AspNetCore.Authentication.JwtBearer` (`10.0.13`), `System.IdentityModel.Tokens.Jwt` (`8.23.0`), `BCrypt.Net-Next` (`4.2.0`) |
| Configuration and Docs | `DotNetEnv` (`3.2.0`), `Microsoft.AspNetCore.OpenApi` (`10.0.*`), `Swashbuckle.AspNetCore` (`10.3.0`) |
| Frontend | Angular (`22.3.0`), TypeScript (`~6.0.2`), RxJS (`~7.8.0`), SCSS |
| Backend Testing | xUnit (`2.9.3`), Moq (`4.21.0`), `Microsoft.EntityFrameworkCore.Sqlite` (`10.0.14`), Coverlet (`6.0.4`) |
| Frontend Testing and Formatting | Vitest (`5.0.0`), jsdom (`31.0.0`), Prettier (`3.8.1`) |
| Load Testing | Go (`1.22`) standard library HTTP client |
| Containers and CI | Docker (multi-stage `aspnet:10.0-noble-chiseled`), Docker Compose, GitHub Actions |

### Patterns and Key Technical Decisions

- **Layered Backend Structure**: Separates HTTP routing (`Controllers/`), domain rules (`Services/`), request/response contracts (`DTOs/`), models and enums (`Entities/`), and persistence (`Data/`).
- **Result Pattern with ProblemDetails**: Services return `Result<T>` with an `ErrorCode` enum (`Common/Shared/Result.cs`). `ResultExtension.ToActionResult` translates failures into RFC 7807 `ProblemDetails` responses with matching HTTP status codes, and `GlobalExceptionHandler` catches unhandled exceptions.
- **Short-Lived JWT Access Token and Redis Refresh Token**: `POST /api/Auth/login` issues a short-lived access token (currently configured with a 1-minute TTL in `AuthService.cs`) and a 15-day refresh token stored in Redis with automatic TTL expiration and sent to the client in an `HttpOnly`, `Secure` cookie (`jwtrefresh`). `POST /api/Auth/refresh` checks the cookie against Redis before issuing a new access token.
- **Owner-Based Authorization**: Protected endpoints read the `id` claim from the JWT token (`ClaimsPrincipalExtension`) so users can only view, edit, or delete their own exercises and routines.
- **Database Integrity and Startup Migrations**: Entity mappings live in `Data/Configurations/` using Fluent API, with unique indexes on `User.Email` and `User.Username`. `Program.cs` runs `dbContext.Database.Migrate()` automatically on startup.
- **Readable JSON Serialization**: `JsonStringEnumConverter` serializes domain enums as strings (`Chest`, `FreeWeight`, `Monday`), and `SafeDateOnlyConverter` handles `DateOnly` fields safely.
- **Health Checks**: `GET /health` runs a `self-api` check and `DatabaseHelthCheck` (`Database.CanConnectAsync()`), used by CI and the Go load tester to verify readiness.
- **Modern Angular Frontend**: Uses Standalone Components with lazy-loaded routes (`loadComponent`), Signals (`signal` and `httpResource`), built-in control flow (`@if`, `@for`), Reactive Forms, functional route guard (`CanActivateFn`), and functional HTTP interceptor (`HttpInterceptorFn`).

### API Endpoints

| Method | Route | Access | Description |
| --- | --- | --- | --- |
| `GET` | `/health` | Public | Checks API and PostgreSQL availability |
| `GET` | `/api/User` | Public | Returns the API version message |
| `POST` | `/api/User` | Public | Registers a new user |
| `GET` | `/api/User/info` | JWT | Returns the authenticated user's username and ID |
| `POST` | `/api/Auth/login` | Public | Authenticates by username or email, returns Bearer token, and sets `jwtrefresh` cookie |
| `POST` | `/api/Auth/refresh` | Cookie (`jwtrefresh`) | Validates refresh token in Redis and returns a new Bearer token |
| `POST` | `/api/exercises` | JWT | Creates an exercise for the authenticated user |
| `GET` | `/api/exercises` | JWT | Lists the authenticated user's exercises |
| `PATCH` | `/api/exercises/{exerciseId}` | JWT | Partially updates an exercise owned by the user |
| `DELETE` | `/api/exercises/{id}` | JWT | Deletes an exercise owned by the user |
| `POST` | `/api/routines` | JWT | Creates a workout routine |
| `GET` | `/api/routines` | JWT | Lists the authenticated user's routines |
| `POST` | `/api/routines/{routineId}/exercises` | JWT | Adds an exercise to a routine with order, sets, and reps |
| `GET` | `/api/routines/{routineId}/exercises` | JWT | Lists exercises in a routine ordered by execution position |

## Repository Structure

```text
overload-csharp/
├── .github/
│   └── workflows/
│       └── ci.yml                 # GitHub Actions pipeline (restore, test, compose, health check)
├── bruno/
│   └── overload_csharp/           # Bruno HTTP collection for manual API calls
├── frontend/
│   ├── src/app/
│   │   ├── core/                  # AuthService (login, token storage, logout)
│   │   ├── errors/not-found/      # 404 fallback page
│   │   ├── guard/                 # Functional authGuard
│   │   ├── interceptors/          # Functional authInterceptor (Bearer header + 401 logout)
│   │   ├── pages/
│   │   │   ├── exercises/         # Exercise list and creation form
│   │   │   ├── home/              # Home page consuming GET /api/user
│   │   │   └── user/              # Login form component
│   │   └── services/              # ExercisesService
│   ├── angular.json
│   └── package.json
├── loadtest/
│   ├── go.mod                     # Go 1.22 load test module
│   └── main.go                    # Step-scaling and fixed-RPS HTTP load generator
├── overload/
│   ├── Common/                    # Result<T> pattern and SafeDateOnlyConverter
│   ├── Controllers/               # Auth, User, Exercise, and Routine endpoints
│   ├── Data/                      # MyContext and EF Core entity configurations
│   ├── DTOs/                      # Input and output data transfer objects
│   ├── Entities/                  # Domain models and enums
│   ├── Exceptions/                # GlobalExceptionHandler and ApiBaseException
│   ├── Extensions/                # Auth setup, DI registration, Claims and Result helpers
│   ├── HealthChecks/              # Database health check
│   ├── Migrations/                # EF Core migration history
│   ├── Properties/                # launchSettings.json (ports 5071 and 7056)
│   ├── Services/                  # Business rules for Auth, User, Exercise, and Routine
│   ├── Utils/                     # JWT generation and validation
│   ├── LICENSE                    # MIT license
│   ├── Program.cs                 # App bootstrap, middleware, and startup migration
│   └── overload-csharp.csproj
├── overload.Tests/
│   ├── Common/                    # IntegrationTestBase and seed helpers
│   ├── Data/                      # In-memory SQLite ContextHandler and failure test context
│   ├── Fixtures/                  # xUnit collection and DI fixture
│   ├── Services/                  # Service integration tests
│   └── overload.Tests.csproj
├── .env.exemple                   # Example environment variables
├── docker-compose.yaml            # API, PostgreSQL 18, and Redis services
├── Dockerfile                     # Multi-stage .NET 10 container image
├── overload-csharp.sln            # Solution file
├── README.md                      # Main documentation (English)
└── README.pt-BR.md                # Documentation in Portuguese (BR)
```

## Prerequisites and Local Setup

### Prerequisites

- [.NET 10 SDK](https://dotnet.microsoft.com/download) (`net10.0`)
- [Node.js](https://nodejs.org/) and `npm` (`packageManager` set to `npm@11.16.0` in `frontend/package.json`)
- [Docker and Docker Compose](https://www.docker.com/) (or local PostgreSQL 18 and Redis instances)
- Optional: `dotnet-ef` CLI tool (`dotnet tool install --global dotnet-ef`) for creating or running migrations manually
- Optional: [Go 1.22+](https://go.dev/dl/) to build or run the load test tool in `loadtest/`

### Environment Variables

The backend loads variables from `.env` (via `DotNetEnv`) and standard environment variables. Check `.env.exemple` at the repository root.

For local execution (`dotnet run`):

```env
ConnectionStrings__PostgresConnection=Host=localhost;Port=5432;Database=overload_db;Username=postgres;Password=your-password
AuthConfiguration__Key=replace-with-a-random-secret-key-with-at-least-32-chars
```

For Docker Compose (`docker-compose.yaml`), also define the PostgreSQL variables:

```env
POSTGRES_DB=overload_db
POSTGRES_USER=postgres
POSTGRES_PASSWORD=your-password
AuthConfiguration__Key=replace-with-a-random-secret-key-with-at-least-32-chars
```

Note on Redis: `Program.cs` currently connects to Redis using `ConnectionMultiplexer.Connect("localhost")` on port `6379` without reading a password or host from configuration. Keep a Redis instance reachable on `localhost:6379` when running the backend locally.

### Option 1: Run Services with Docker Compose

From the repository root, create `.env` with the variables above and run:

```bash
docker compose up -d --build
```

Exposed ports in `docker-compose.yaml`:

- API container: `http://localhost:5000` (mapped to container port `8080`, health check at `http://localhost:5000/health`)
- PostgreSQL 18: `127.0.0.1:5432`
- Redis: `localhost:6379`

### Option 2: Run the Backend Locally

Ensure PostgreSQL and Redis are running locally (you can start only the infrastructure containers if preferred), configure `.env`, and run from the repository root:

```bash
dotnet restore overload-csharp.sln
dotnet ef database update --project overload/overload-csharp.csproj
dotnet run --project overload/overload-csharp.csproj --launch-profile http
```

Available launch profiles in `overload/Properties/launchSettings.json`:

- `http`: `http://localhost:5071`
- `https`: `https://localhost:7056` and `http://localhost:5071`

Note: `Program.cs` also executes `dbContext.Database.Migrate()` on startup, so pending migrations are applied automatically when the API starts.

### Run the Angular Frontend Locally

The Angular services currently target `http://localhost:5071`, so run the backend with the `http` profile first. Then, from the `frontend/` directory:

```bash
cd frontend
npm install
npm start
```

The Angular dev server runs `ng serve` at `http://localhost:4200`. Available routes:

- `/login`: Login screen (accepts username or email)
- `/home`: Authenticated home page (protected by `authGuard`)
- `/exercises`: Authenticated exercise list and creation form (protected by `authGuard`)

## Testing and CI/CD

### Backend Tests

Run the xUnit suite from the repository root:

```bash
dotnet test overload.Tests/overload.Tests.csproj
```

The test project uses in-memory SQLite (`Microsoft.EntityFrameworkCore.Sqlite`), so it does not require a running PostgreSQL instance.

### Frontend Tests

From the `frontend/` directory:

```bash
npm test
```

This runs Angular's `@angular/build:unit-test` builder backed by Vitest and jsdom.

### Load Testing

From the `loadtest/` directory, run the Go load generator against a running API instance:

```bash
cd loadtest
go run . -p 5071 -q
```

Use `-v` for verbose per-stage output or `--upc <rps>` for a fixed requests-per-second target. The tool verifies `GET /health`, registers and authenticates a pool of users, and executes weighted read, write, and delete journeys while reporting latency percentiles (`P50`, `P95`, `P99`).

### Continuous Integration (CI)

GitHub Actions is configured in [`.github/workflows/ci.yml`](./.github/workflows/ci.yml) and runs on every `push` on `ubuntu-latest`:

1. Checks out the repository (`actions/checkout@v7`).
2. Installs `.NET 10.0.x` (`actions/setup-dotnet@v6`).
3. Runs `dotnet restore` and `dotnet test`.
4. Writes `.env` from the `ENV_FILE` repository secret.
5. Starts the stack with `docker compose up -d`.
6. Polls `http://localhost:5000/health` with `curl` and verifies that the response contains `Healthy`.

## Implemented Features

### Backend (.NET 10)

- User registration with unique email and username indexes and BCrypt password hashing.
- JWT authentication using either username or email.
- Refresh token storage in Redis with automatic TTL expiration and `HttpOnly` cookie refresh endpoint (`POST /api/Auth/refresh`).
- Exercise creation, listing, partial update, and deletion (`POST`, `GET`, `PATCH`, `DELETE`) with owner-based authorization.
- Workout routine creation, listing, and ordered exercise assignment (`sets`, `reps`, `order`).
- Result Pattern, RFC 7807 `ProblemDetails`, and global exception handling.
- Health check endpoint (`GET /health`) checking API and PostgreSQL connectivity.
- Multi-stage Dockerfile and Docker Compose configuration with API, PostgreSQL 18, and Redis.

### Frontend (Angular 22)

- Angular 22 application using Standalone Components, Signals, and lazy-loaded routes.
- Login page built with Reactive Forms supporting username or email.
- Functional `authGuard` for route protection and `authInterceptor` for Bearer token injection and `401` handling.
- Home page (`httpResource`) and Exercises page for listing and creating exercises.

### Testing, Tooling, and CI

- Service-level integration test suite with xUnit, Moq, and in-memory SQLite.
- Frontend unit test setup with Vitest and jsdom.
- Custom Go HTTP load generator (`loadtest/`) supporting step-scaling and fixed-RPS runs.
- Bruno HTTP collection (`bruno/overload_csharp/`) for manual endpoint testing.
- GitHub Actions CI pipeline for restore, backend tests, Docker Compose startup, and `/health` verification.

## License

This project is licensed under the MIT License. See [`overload/LICENSE`](./overload/LICENSE) for details.
