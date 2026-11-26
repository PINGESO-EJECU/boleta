# Microservicio Boleta y anulación — Tareas (DAS)

Repositorio base del microservicio **Boleta y anulación** siguiendo los lineamientos técnicos del curso **DAS (Desarrollo de Microservicios)**.

## Enlaces de evidencia

- Pipeline de CI: https://github.com/kamenrader36/boleta/actions
- Proyecto SonarQube Cloud: https://sonarcloud.io/project/overview?id=kamenrader36_boleta
- Clave del proyecto Sonar: `kamenrader36_boleta`

## 1. Estado actual

| Elemento | Estado |
|---|---|
| Jobs `calidad`, `seguridad` e `imagen` | En verde en `main` |
| Entorno local con Docker Compose | Comprobado: PostgreSQL, migración, API y frontend |
| Migraciones | Goose v3.30.1, versión 1 (`00001_init_boletas.sql`) |
| Contrato OpenAPI y endpoints con mocks | En desarrollo (hito 1) |
| Protección de `main` | Pendiente: debe configurarla un administrador del repositorio |
| Integración con Stock (Grupo 8) y Registro de venta (Grupo 9) | Pendiente (hito 2) |
| Cobertura e2e de Go (`go build -cover`) | Pendiente |
| Frontend | Prototipo en Vue, sin pruebas. La pauta exige React |
| Código de ejemplo `tareas` | Legado de la plantilla; se elimina en el hito 2 |

## 2. Estructura del repositorio

```text
boleta/
├── apps/
│   ├── api/                      # Backend en Go
│   │   ├── cmd/api/              # Punto de entrada (main.go) y su prueba
│   │   ├── config/               # Conexión a PostgreSQL
│   │   ├── controllers/          # Controladores de ejemplo (tareas, legado)
│   │   ├── models/               # Modelo de ejemplo (tarea, legado)
│   │   ├── internal/api/         # Handlers de boleta con datos simulados (boleta_mock.go)
│   │   ├── db/migrations/        # Migraciones Goose
│   │   ├── Dockerfile            # Imagen de la API
│   │   └── Dockerfile.migrate    # Imagen de migraciones
│   └── web/                      # Frontend (Vue + Vite, sirve nginx)
├── tools/goose/                  # go.mod y go.sum para compilar Goose con dependencias verificadas
├── contracts/openapi.yaml        # Contrato OpenAPI
├── docs/modos-de-falla.md        # Modos de falla del servicio
├── .github/workflows/ci.yml      # Pipeline de CI
├── docker-compose.yaml           # Entorno local
├── lefthook.yml                  # Hooks de git
├── sonar-project.properties      # Configuración de SonarQube Cloud
├── .gitleaks.toml                # Configuración de Gitleaks
└── .trivyignore.yaml             # Excepciones de Trivy (si las hay)
```

## 3. Stack y versiones

| Componente | Versión |
|---|---|
| Go | `go 1.26.0` con `toolchain go1.26.11` (`apps/api/go.mod`) |
| Goose | v3.30.1 (`tools/goose/go.mod`) |
| PostgreSQL | 17.11, fijada por digest en `docker-compose.yaml` |
| Alpine (imagen `migrate`) | 3.23.7 |
| Mailpit (perfil `dev`) | v1.31.3 |
| Frontend | Vue 3 + Vite, servido con nginx |

## 4. Servicios externos

Este servicio depende de **Stock** (Grupo 8) y de **Registro de venta** (Grupo 9). Sus URLs internas (`STOCK_URL` y la de ventas) y sus contratos siguen pendientes. Las variables `STOCK_URL`, `IDENTIDAD_URL` y `AUTH_JWKS_URL` se dejan vacías en el entorno local.

## 5. Puesta en marcha local

### Requisitos
- Docker con Compose.
- Go, solo para ejecutar pruebas fuera de Docker.

### Configuración

```bash
cp .env.example .env
```

Reemplaza los valores `replace-with-*` en `.env`. Este archivo no se sube a Git.

### Arranque

```bash
docker compose config --quiet
docker compose up -d --build
docker compose ps -a
```

| Servicio | Dirección |
|----------|-----------------------|
| Frontend | http://localhost:5140 |
| API | http://localhost:5141 |
| PostgreSQL | localhost:5433 |
| Mailpit (perfil `dev`) | http://localhost:8025 |

Compose arranca PostgreSQL, ejecuta `migrate` hasta que termina con código 0, y luego inicia el backend y el frontend.

### Comprobación

```bash
curl -i http://localhost:5141/healthz
curl -i http://localhost:5141/readyz
```

## 6. Pruebas

```bash
cd apps/api
go test ./...
```

Las pruebas de integración usan `DATABASE_URL` apuntando a PostgreSQL. En CI se levanta un PostgreSQL como servicio del job.

## 7. Pipeline de CI

`.github/workflows/ci.yml` corre en cada PR y en cada push a `main`.

- **`calidad`:** `go mod verify`, validación del contrato OpenAPI con oasdiff, pruebas con cobertura, análisis de SonarQube Cloud y Quality Gate.
- **`seguridad`:** Gitleaks, govulncheck, Hadolint y Trivy sobre el sistema de archivos.
- **`imagen`:** construye las imágenes `api`, `migrate` y `web`, las analiza con Trivy y audita `api:ci` con Dockle.

El job `imagen` depende de `calidad` y `seguridad`.

## 8. SonarQube Cloud

La configuración está en `sonar-project.properties`. El análisis corre en el job `calidad` con los secrets `SONAR_TOKEN` y `SONAR_HOST_URL`, cargados en GitHub Actions. No se escriben tokens en el repositorio.

Umbrales del Quality Gate sobre código nuevo: 0 bugs y 0 vulnerabilidades, 100 % de hotspots revisados, duplicación bajo 3 % y cobertura de al menos 60 %. El reporte de cobertura de Go se importa desde `coverage.out`.

## 9. Trivy y seguridad de imágenes

Trivy falla el pipeline ante hallazgos HIGH o CRITICAL con corrección disponible. Las excepciones, si existen, van en `.trivyignore.yaml` con CVE, motivo y fecha de revisión.

La imagen `migrate` compila Goose desde `tools/goose` con `go mod verify` y `go build -mod=readonly`. El binario y las migraciones pertenecen a `root` con permisos de solo lectura; el proceso corre como `nonroot`.

## 10. Verificaciones locales

```bash
gitleaks detect --source . --redact
cd apps/api && go mod verify && go vet ./...
```