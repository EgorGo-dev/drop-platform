# DropPlatform — Высоконагруженная микросервисная платформа

[![CI](https://img.shields.io/github/actions/workflow/status/EgorGo-dev/drop-platform/ci.yml?branch=main&logo=githubactions&logoColor=white)](https://github.com/EgorGo-dev/drop-platform/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)
![gRPC](https://img.shields.io/badge/gRPC-Protobuf-244c5a)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-7-DC382D?logo=redis&logoColor=white)
![Kafka](https://img.shields.io/badge/Kafka-Events-231F20?logo=apache-kafka&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)
![Nginx](https://img.shields.io/badge/Nginx-Reverse_Proxy-009639?logo=nginx&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

> 🎓 Итоговый командный проект · Защита: 20 декабря 2026  
> 🏆 **Результат:** проект зачтён (**74.4/100**). По окончании специализации получен **сертификат с отличием** Яндекс Лицея.

**DropPlatform** — высоконагруженный микросервисный бэкенд и SPA-витрина для проведения лимитированных акций (дропов) с промокодами.

Система спроектирована для решения главной проблемы таких акций — **пиковых нагрузок**. Когда тысячи пользователей одновременно нажимают «Забрать», система гарантирует отсутствие дублей, корректно распределяет лимитированные коды и возвращает в пул просроченные брони.

## 🎤 Презентация защиты

📄 **[Открыть презентацию (PDF)](./docs/presentation.pdf)** — архитектура, ключевые решения, нагрузочный тест и итоги проекта.

## 🏆 Сертификат

<div align="center">

<table>
  <tr>
    <th>Веб-разработка на Go</th>
  </tr>
  <tr>
    <td align="center">
      <img src="./certificate/certificate 7.png" width="300" alt="Сертификат с отличием — Веб-разработка на Go">
      <br><b>Егор Геннадьевич Гордеев</b>
      <br><b>Веб-разработка на Go</b> · Яндекс Лицей
      <br>🏆 <b>с отличием</b>
    </td>
  </tr>
</table>

</div>

---

<details>
<summary><b>📸 Демонстрация работы (скриншоты UI и Load Test) 👇</b></summary>
<br>

| Витрина акций и таймер брони | Личный кабинет |
| :---: | :---: |
| ![Витрина дропов](./docs/showcase.png) | ![Мои промокоды](./docs/profile.png) |

| Админ-панель управления | Нагрузочный тест (200 юзеров / 100 кодов) |
| :---: | :---: |
| ![Админка](./docs/admin.png) | ![Нагрузочный тест](./docs/loadtest.png) |

<br>
</details>

---

<details>
<summary><b>🌟 Обзор системы, архитектура, стек и команда 👇</b></summary>
<br>

## 🌟 Обзор системы

**Что умеет проект целиком:**
*   **Единая точка входа:** Nginx обрабатывает весь входящий трафик, защищает от спама (Rate Limiting) и раздаёт SPA-витрину.
*   **Безопасность:** JWT-авторизация с разделением ролей (Пользователь / Администратор), refresh-токены и blacklist отозванных токенов в Redis.
*   **Высокая скорость:** Общение между сервисами идёт по строго типизированному gRPC (Protobuf).
*   **Отказоустойчивость:** В шлюзе настроены таймауты, экспоненциальный Retry с джиттером и Circuit Breaker.
*   **Бесшовная выдача:** Пользователь может мгновенно забрать код или забронировать его на 2 минуты.

## 🏗 Архитектура системы

Проект построен на классической микросервисной архитектуре с изоляцией внутренней сети Docker.

```text
[ Клиент (Браузер) ]
         │
         ▼ (localhost:8080)
[ Nginx :80 ] ─── Rate Limiting по IP, раздача SPA
         │
         ▼ (proxy → api-gateway:8080)
[ API Gateway :8080 ] ─── Маршрутизация HTTP -> gRPC, Retry, Circuit Breaker
       /       \
(gRPC) /         \ (gRPC)
      ▼           ▼
[ User Service ] [ Drop Service ]
   (:50051)         (:50052)
      │               │
      ▼               ▼
[ PostgreSQL ]    [ Redis ]
      │
      ▼
[ Kafka (Events) ]
```

### 💡 Почему выбран именно этот стек?
*   **gRPC/Protobuf:** Вместо REST/JSON для внутренних сервисов. Даёт строгий контракт, бинарную сериализацию и кодогенерацию.
*   **PostgreSQL:** Идеален для сложных транзакций и блокировок (гарантия отсутствия Race Conditions).
*   **Redis:** Сверхбыстрый кэш для витрины акций и blacklist токенов.
*   **Kafka:** Асинхронная шина событий. Позволяет сервису выдачи кодов не ждать, пока отработают сервисы уведомлений.
*   **Nginx:** Единая точка входа, защита от DDoS на уровне L7.

## 👥 Команда и распределение ролей

Это командный проект (3 человека), разработанный в рамках **специализации «Веб-разработка на Go»** *(участники указаны с их согласия)*.

*   **Егор Гордеев ([@EgorGo-dev](https://github.com/EgorGo-dev))** — *(Team Lead / Go Backend Developer)*
    *   Проектирование общей архитектуры и gRPC-контрактов.
    *   Схема БД, SQL-миграции, разработка `drop-service`.
    *   Нагрузочное тестирование (`loadtest`), конфигурация Docker Compose и интеграция.
*   **[@CraftStick](https://github.com/CraftStick)** — *(Go Backend Developer)*
    *   Разработка `user-service`: регистрация, вход, refresh/logout, роли.
    *   Безопасность: хэширование паролей (`bcrypt`), выпуск и проверка JWT (HS256).
*   **Абдуллаева Айка ([@heenimm](https://github.com/heenimm))** — *(Go Backend Developer)*
    *   Разработка `api-gateway`: маршрутизация HTTP → gRPC, Retry, Circuit Breaker.
    *   Настройка Nginx: reverse proxy, rate limiting, раздача SPA.

</details>

<details>
<summary><b>🛡 Мой вклад и ключевые инженерные решения (Drop Service) 👇</b></summary>
<br>

Моя основная зона ответственности — ядро системы (`drop-service`), база данных и нагрузочное тестирование.

**1. База данных и миграции:**
*   Спроектирована схема из 6 миграций (пользователи и роли, акции, выдачи, пулы кастомных кодов, брони, расписание, демо-данные).
*   Для поиска по массивам тегов (`TEXT[]`) создан **GIN-индекс**.

**2. Защита от Race Conditions (Гонок данных):**
*   Используется **атомарный декремент**: `UPDATE drops SET remaining_count = remaining_count - 1 WHERE id = $1 AND remaining_count > 0`. Если остаток 0, база вернёт 0 строк, и мы отдадим ошибку.
*   Для выдачи кастомных кодов используется `FOR UPDATE SKIP LOCKED`.

**3. Механизм временного бронирования (Reserve/Confirm):**
*   Пользователь бронирует код на 2 минуты.
*   Фоновая горутина (**Cleaner**) возвращает просроченные коды обратно в пул.

**4. Кэширование (Redis) без блокировок:**
*   Вместо команды `KEYS` используется **безопасная итерация `SCAN`** с батчами по 100 ключей.

**5. События (Kafka) с отказоустойчивостью:**
*   Реализован паттерн **NoopPublisher**: если `KAFKA_BROKERS` пуст, система работает без брокера (для локального запуска).

**6. Веб-витрина (Frontend):**
*   Написан интерфейс для визуализации API. *Примечание: фронтенд сгенерирован AI для наглядности, так как мой фокус — Backend.*

</details>

<details>
<summary><b>📊 Результаты нагрузочного теста (Load Testing) 👇</b></summary>
<br>

Для доказательства отказоустойчивости был написан собственный тест на Go (`loadtest/`).
*   **Метрики:** Lock-free сбор латентности (каждый воркер пишет в свой слот), расчёт RPS и p95.
*   **Сценарий:** 200 конкурентных пользователей одновременно пытаются забрать 100 промокодов через полный контур (Nginx → api-gateway → drop-service → PostgreSQL/Redis).

**Результаты локального запуска (Docker Compose, интегрированный контур):**

| 📊 Метрика | 📈 Значение |
| :--- | :---: |
| **RPS (Запросов в секунду)** | ~288 запросов/сек |
| **p95 Latency (Задержка)** | 683 мс |
| **Success (2xx)** | 100 |
| **Rate Limited (Отказы по лимиту)** | 100 |
| **Network Errors (Сетевые ошибки)** | 0 |
| **Unique Codes (Выдано кодов)** | 100 |
| **Duplicates (Дубли)** | 0 |

*Вывод:* Система успешно выдержала пиковую нагрузку. Ровно 100 пользователей получили заветные коды, остальные 100 получили корректный отказ (лимит исчерпан). **Ни одного дубля или сетевой ошибки зафиксировано не было.**

**Качество кода и тестов:**
*   Покрытие тестами: **>80%** (unit и интеграционные тесты на моках)
*   `go test ./...` — зелёный
*   Нагрузочный тест: 200 конкурентных пользователей на 100 кодов, `Duplicates: 0`

</details>

<details>
<summary><b>📂 Структура проекта 👇</b></summary>
<br>

*   📁 **[.github/](./.github/)** — *конфигурация CI/CD*
    *   📁 [workflows/](./.github/workflows/)
        *   📄 [ci.yml](./.github/workflows/ci.yml) — *GitHub Actions: сборка, `go vet`, `go test`*
*   📁 **[deploy/](./deploy/)**
    *   📁 [nginx/](./deploy/nginx/) — *конфигурация reverse proxy и rate limiting*
        *   📄 [nginx.conf](./deploy/nginx/nginx.conf) — *глобальные настройки и зоны лимитов*
        *   📁 [conf.d/](./deploy/nginx/conf.d/)
            *   📄 [drop-platform.conf](./deploy/nginx/conf.d/drop-platform.conf) — *маршрутизация API и раздача SPA*
*   📁 **[docs/](./docs/)** — *скриншоты интерфейса, нагрузочного теста, презентация и сертификат*
    *   📄 [presentation.pdf](./docs/presentation.pdf) — *презентация защиты проекта*
    *   📄 [certificate 7.jpg](./docs/certificate%207.jpg) — *сертификат с отличием по специализации*
    *   📄 [showcase.png](./docs/showcase.png) — *витрина акций и таймер брони*
    *   📄 [profile.png](./docs/profile.png) — *личный кабинет и статистика*
    *   📄 [admin.png](./docs/admin.png) — *админ-панель управления*
    *   📄 [loadtest.png](./docs/loadtest.png) — *результат нагрузочного теста*
*   📁 **[loadtest/](./loadtest/)**
    *   📄 [main.go](./loadtest/main.go) — *нагрузочный тест: 200 пользователей, 100 кодов, Unique/Duplicates*
*   📁 **[migrations/](./migrations/)**
    *   📄 [001_init.sql](./migrations/001_init.sql) — *users, drops, claims*
    *   📄 [002_tags_and_custom_codes.sql](./migrations/002_tags_and_custom_codes.sql) — *теги и кастомные коды*
    *   📄 [003_drop_schedule.sql](./migrations/003_drop_schedule.sql) — *расписание акций*
    *   📄 [004_drop_reservations.sql](./migrations/004_drop_reservations.sql) — *временные брони*
    *   📄 [005_user_roles.sql](./migrations/005_user_roles.sql) — *ролевая модель*
    *   📄 [006_seed_demo_drops.sql](./migrations/006_seed_demo_drops.sql) — *демонстрационные акции при запуске*
*   📁 **[pkg/pb/](./pkg/pb/)** — *сгенерированный Protobuf/gRPC код*
    *   📁 [drop/](./pkg/pb/drop/)
    *   📁 [user/](./pkg/pb/user/)
*   📁 **[proto/](./proto/)**
    *   📄 [drop.proto](./proto/drop.proto) — *контракт сервиса акций*
    *   📄 [user.proto](./proto/user.proto) — *контракт сервиса авторизации*
*   📁 **[services/](./services/)**
    *   📁 [api-gateway/](./services/api-gateway/) — *HTTP → gRPC шлюз, JWT, RBAC, Retry, Circuit Breaker*
        *   📁 [cmd/](./services/api-gateway/cmd/) — *точка входа и HTTP-хендлеры*
        *   📄 [Dockerfile](./services/api-gateway/Dockerfile) — *сборка шлюза*
    *   📁 [drop-service/](./services/drop-service/) — *ядро выдачи и бронирования промокодов*
        *   📁 [cmd/](./services/drop-service/cmd/)
            *   📄 [main.go](./services/drop-service/cmd/main.go) — *запуск gRPC, healthcheck и фонового Cleaner*
        *   📁 [internal/](./services/drop-service/internal/)
            *   📁 [broker/](./services/drop-service/internal/broker/) — *событийная шина Kafka*
                *   📄 [kafka.go](./services/drop-service/internal/broker/kafka.go) — *публикация событий и NoopPublisher*
            *   📁 [repository/](./services/drop-service/internal/repository/) — *хранилища данных*
                *   📄 [postgres.go](./services/drop-service/internal/repository/postgres.go) — *транзакции PostgreSQL и FOR UPDATE SKIP LOCKED*
                *   📄 [redis.go](./services/drop-service/internal/repository/redis.go) — *кэш витрины и инвалидация через SCAN*
            *   📁 [service/](./services/drop-service/internal/service/)
                *   📄 [drop_service.go](./services/drop-service/internal/service/drop_service.go) — *бизнес-логика дропов, броней и аналитики*
                *   📄 [drop_service_test.go](./services/drop-service/internal/service/drop_service_test.go) — *юнит-тесты сервиса*
            *   📁 [transport/grpc/](./services/drop-service/internal/transport/grpc/) — *gRPC-обработчики*
        *   📄 [Dockerfile](./services/drop-service/Dockerfile) — *сборка drop-service*
    *   📁 [user-service/](./services/user-service/) — *сервис пользователей и сессий*
        *   📁 [cmd/](./services/user-service/cmd/) — *запуск gRPC и healthcheck*
        *   📁 [internal/](./services/user-service/internal/)
            *   📁 [repository/](./services/user-service/internal/repository/) — *PostgreSQL и blacklist токенов в Redis*
            *   📁 [service/](./services/user-service/internal/service/) — *регистрация, bcrypt, JWT, refresh/logout*
        *   📄 [Dockerfile](./services/user-service/Dockerfile) — *сборка user-service*
*   📁 **[web/](./web/)** — *SPA-витрина*
    *   📄 [index.html](./web/index.html) — *разметка интерфейса*
    *   📄 [app.js](./web/app.js) — *логика API и таймер брони*
    *   📄 [style.css](./web/style.css) — *стили оформления*
*   📄 [.gitlab-ci.yml](./.gitlab-ci.yml) — *пайплайн CI/CD в GitLab: сборка, тесты и проверка порога покрытия*
*   📄 [docker-compose.yml](./docker-compose.yml) — *оркестрация контейнеров и healthcheck*
*   📄 [env.example](./env.example) — *шаблон переменных окружения*
*   📄 [Makefile](./Makefile) — *команды сборки, тестов и loadtest*
*   📄 [go.mod](./go.mod) — *зависимости Go*
*   📄 [go.sum](./go.sum) — *контрольные суммы зависимостей*

</details>

<details>
<summary><b>🤖 Использование ИИ в разработке (AI-Assisted Engineering) 👇</b></summary>
<br>

В работе над проектом я активно использовал нейросеть (`deepseek-v32/latest`). ИИ применялся для:
*   Генерации шаблонного кода (boilerplate) и написания юнит-тестов с моками.
*   Создания веб-витрины (HTML/CSS/JS), так как мой фокус — Backend.
*   Ревью архитектурных решений и отладки сложных кейсов.

Архитектура, структура БД и ключевые инженерные решения были спроектированы мной. Код генерировался ИИ под моим контролем: я выступал в роли ревьюера, проверял логику, исправлял ошибки и интегрировал компоненты.

</details>

---

## 🛣 Перспективы развития (Next Steps)

*   **Мониторинг:** Prometheus + Grafana (метрики, алертинг, дашборды по RPS и latency).
*   **Уведомления:** Telegram-бот, читающий Kafka-события о выдаче кодов.
*   **Оркестрация:** Kubernetes (автомасштабирование, zero-downtime деплой).

---

## 🚀 Запуск проекта

**1. Клонирование и запуск инфраструктуры:**
```bash
git clone https://github.com/EgorGo-dev/drop-platform.git
cd drop-platform
docker compose up -d --build
```

**2. Запуск юнит-тестов:**
```bash
go test ./...
```

**3. Запуск нагрузочного теста:**
```bash
go run ./loadtest -url http://localhost:8080 -admin-token dev-admin-token -users 200 -codes 100
```

---

## 📝 Лицензия

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](./LICENSE)