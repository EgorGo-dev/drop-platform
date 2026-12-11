# DropPlatform — Высоконагруженная микросервисная платформа

![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=for-the-badge&logo=go&logoColor=white)
![gRPC](https://img.shields.io/badge/gRPC-Protobuf-244c5a?style=for-the-badge)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-4169E1?style=for-the-badge&logo=postgresql&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-7-DC382D?style=for-the-badge&logo=redis&logoColor=white)
![Kafka](https://img.shields.io/badge/Kafka-Events-231F20?style=for-the-badge&logo=apache-kafka&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?style=for-the-badge&logo=docker&logoColor=white)
![Nginx](https://img.shields.io/badge/Nginx-Reverse_Proxy-009639?style=for-the-badge&logo=nginx&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg?style=for-the-badge)](https://opensource.org/licenses/MIT)

**DropPlatform** — это высоконагруженный микросервисный бэкенд для проведения лимитированных акций (дропов) с промокодами. 

Система спроектирована для решения главной проблемы таких акций — **пиковых нагрузок**. Когда тысячи пользователей одновременно нажимают «Забрать», система гарантирует отсутствие дублей и корректно распределяет лимитированные коды.

> 📸 **Демонстрация:** Скриншоты интерфейса и GIF-анимация работы будут добавлены после финальной сборки контура.

---

<details>
<summary><b>⚠️ Текущий статус, Архитектура и Команда (нажмите, чтобы развернуть) 👇</b></summary>
<br>

## ⚠️ Текущий статус проекта
**Это командный проект, который находится в активной разработке.** 
На данный момент **модуль `drop-service` (ядро системы) полностью реализован**. Модули `user-service` (авторизация) и `api-gateway` находятся в процессе разработки моими тиммейтами. Слияние всех сервисов в единый Docker Compose контур запланировано на финальном этапе.

## 🌟 Обзор всей системы (Overall Project)
**Что умеет проект целиком (после слияния всех веток):**
*   **Единая точка входа:** Nginx обрабатывает весь входящий трафик, защищает от спама (Rate Limiting) и распределяет запросы на API Gateway.
*   **Безопасность:** Полноценная JWT-авторизация с разделением ролей (Пользователь / Администратор).
*   **Высокая скорость:** Общение между сервисами идет по строго типизированному gRPC (Protobuf).
*   **Отказоустойчивость:** В шлюзе настроены паттерны Retry и Circuit Breaker.
*   **Бесшовная выдача:** Пользователь может мгновенно забрать код или забронировать его на 2 минуты.

## 🏗 Архитектура системы
Проект построен на классической микросервисной архитектуре с изоляцией внутренней сети Docker.

```text
[ Клиент (Браузер) ]
         │
         ▼ (HTTP :80)
[ Nginx ] ─── Rate Limiting, раздача статики
         │
         ▼ (HTTP :8080)
[ API Gateway ] ─── Маршрутизация HTTP -> gRPC, Retry, Circuit Breaker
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
*   **gRPC/Protobuf:** Вместо REST/JSON для внутренних сервисов. Дает строгий контракт, бинарную сериализацию и кодогенерацию.
*   **PostgreSQL:** Идеален для сложных транзакций и блокировок (гарантия отсутствия Race Conditions).
*   **Redis:** Сверхбыстрый кэш для витрины акций.
*   **Kafka:** Асинхронная шина событий. Позволяет сервису выдачи кодов не ждать, пока отработают сервисы уведомлений.
*   **Nginx:** Единая точка входа, защита от DDoS на уровне L7.

## 👥 Команда и распределение ролей
Это командный проект (3 человека), разработанный в рамках **специализации «Веб-разработка на Go»**.

*   **Егор Гордеев** ([@EgorGo-dev](https://github.com/EgorGo-dev)) — *(Team Lead / Go Backend Developer)*
    *   Проектирование общей архитектуры и gRPC-контрактов.
    *   Схема БД, SQL-миграции, разработка `drop-service`.
    *   Нагрузочное тестирование (`loadtest`), конфигурация Docker Compose и интеграция.
*   **[@CraftStick](https://github.com/CraftStick)** — *(Go Backend Developer)*
    *   Разработка `user-service`: регистрация, вход.
    *   Безопасность: хэширование паролей (`bcrypt`), выпуск и проверка JWT (HS256).
*   **Go Backend Developer** — *(Go Backend Developer)*
    *   Разработка `api-gateway` и настройка `Nginx`.
    *   Обеспечение отказоустойчивости: Rate Limiting, тайм-ауты, ретраи.

</details>

<details>
<summary><b>🛡 Мой вклад и ключевые инженерные решения (Drop Service) 👇</b></summary>
<br>

Моя основная зона ответственности — ядро системы (`drop-service`), база данных и нагрузочное тестирование.

**1. База данных и миграции:**
*   Спроектирована схема из 4 миграций (акции, выдачи, пулы, брони, расписание).
*   Для поиска по массивам тегов (`TEXT[]`) создан **GIN-индекс**.

**2. Защита от Race Conditions (Гонок данных):**
*   Используется **атомарный декремент**: `UPDATE drops SET remaining_count = remaining_count - 1 WHERE id = $1 AND remaining_count > 0`. Если остаток 0, база вернет 0 строк, и мы отдадим ошибку.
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
*   **Метрики:** Lock-free сбор латентности (каждый воркер пишет в свой слот), расчет RPS и p95.
*   **Сценарий:** 200 конкурентных пользователей одновременно пытаются забрать 100 промокодов.

**Результаты локального запуска (Docker Compose):**

| 📊 Метрика | 📈 Значение |
| :--- | :---: |
| **RPS (Запросов в секунду)** | 760.67 запросов/сек |
| **p95 Latency (Задержка)** | 259 мс |
| **Success (2xx)** | 100 |
| **Rate Limited (Отказы по лимиту)** | 100 |
| **Network Errors (Сетевые ошибки)** | 0 |
| **Unique Codes (Выдано кодов)** | 100 |
| **Duplicates (Дубли)** | 0 |

*Вывод:* Система успешно выдержала пиковую нагрузку. Ровно 100 пользователей получили заветные коды, остальные 100 получили корректный отказ (так как лимит был исчерпан). **Ни одного дубля или сетевой ошибки зафиксировано не было.**

</details>

<details>
<summary><b>📂 Структура проекта (Git Flow) 👇</b></summary>
<br>

> ⚠️ **Внимание:** Структура ниже разбита по веткам разработки **исключительно для удобства наглядной демонстрации вклада каждого участника команды**. Весь исходный код находится в директории `src/`. В итоговом релизе все модули будут слиты в единую ветку `main`.

<details>
<summary><b>🌿 Ветка <code>feature/drop-service</code></b></summary>
<br>

Основной сервис акций, база данных и нагрузочное тестирование.

*   📁 **[src/deploy/](./src/deploy/)**
    *   📁 [nginx/](./src/deploy/nginx/)
        *   📄 [.gitkeep](./src/deploy/nginx/.gitkeep)
*   📁 **[src/loadtest/](./src/loadtest/)**
    *   📄 [main.go](./src/loadtest/main.go) — *Lock-free тест с барьером и RPS*
*   📁 **[src/migrations/](./src/migrations/)**
    *   📄 [001_init.sql](./src/migrations/001_init.sql) — *Базовая схема*
    *   📄 [002_tags_and_custom_codes.sql](./src/migrations/002_tags_and_custom_codes.sql) — *Теги и кастомные коды*
    *   📄 [003_drop_schedule.sql](./src/migrations/003_drop_schedule.sql) — *Расписание акций*
    *   📄 [004_drop_reservations.sql](./src/migrations/004_drop_reservations.sql) — *Временные брони*
*   📁 **[src/pkg/pb/drop/](./src/pkg/pb/drop/)** — *Сгенерированный gRPC код (Protobuf)*
*   📁 **[src/proto/](./src/proto/)**
    *   📄 [drop.proto](./src/proto/drop.proto) — *Контракт сервиса акций*
    *   📄 [user.proto](./src/proto/user.proto) — *Контракт сервиса авторизации*
*   📁 **[src/services/drop-service/](./src/services/drop-service/)**
    *   📁 **[cmd/](./src/services/drop-service/cmd/)**
        *   📄 [main.go](./src/services/drop-service/cmd/main.go) — *Точка входа (Graceful Shutdown)*
    *   📁 **[internal/](./src/services/drop-service/internal/)**
        *   📁 [broker/](./src/services/drop-service/internal/broker/) — *Интеграция с Kafka*
            *   📄 [kafka.go](./src/services/drop-service/internal/broker/kafka.go)
        *   📁 [repository/](./src/services/drop-service/internal/repository/) — *Слой работы с БД и кэшем*
            *   📄 [postgres.go](./src/services/drop-service/internal/repository/postgres.go) — *SQL и транзакции*
            *   📄 [redis.go](./src/services/drop-service/internal/repository/redis.go) — *Кэширование*
        *   📁 [service/](./src/services/drop-service/internal/service/) — *Бизнес-логика*
            *   📄 [drop_service.go](./src/services/drop-service/internal/service/drop_service.go)
            *   📄 [drop_service_test.go](./src/services/drop-service/internal/service/drop_service_test.go) — *Юнит-тесты*
        *   📁 [transport/grpc/](./src/services/drop-service/internal/transport/grpc/) — *gRPC транспорт*
            *   📄 [server.go](./src/services/drop-service/internal/transport/grpc/server.go)
            *   📄 [server_test.go](./src/services/drop-service/internal/transport/grpc/server_test.go)
    *   📄 [Dockerfile](./src/services/drop-service/Dockerfile) — *Сборка сервиса*
*   📁 **[src/web/](./src/web/)** — *SPA-витрина (HTML/CSS/JS)*
    *   📄 [index.html](./src/web/index.html)
    *   📄 [app.js](./src/web/app.js)
    *   📄 [style.css](./src/web/style.css)
*   📄 [src/.dockerignore](./src/.dockerignore)
*   📄 [src/docker-compose.yml](./src/docker-compose.yml) — *Базовая оркестрация*
*   📄 [src/Makefile](./src/Makefile) — *Команды сборки*

</details>

<details>
<summary><b>🌿 Ветка <code>feature/user-service</code></b></summary>
<br>

Сервис авторизации пользователей.

*   📁 `src/services/user-service/` — *(код будет добавлен)*
*   📄 `src/proto/user.proto` — *Контракт сервиса (уже готов)*

</details>

<details>
<summary><b>🌿 Ветка <code>feature/api-gateway</code></b></summary>
<br>

HTTP -> gRPC шлюз, отказоустойчивость и Nginx.

*   📁 `src/services/api-gateway/` — *(код будет добавлен)*
*   📁 `src/deploy/nginx/` — *(конфиги будут добавлены)*

</details>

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

## 🚀 Запуск проекта

**1. Клонирование и запуск инфраструктуры:**
```bash
git clone https://github.com/EgorGo-dev/drop-platform.git
cd drop-platform/src
docker compose up -d --build
```

**2. Запуск юнит-тестов (сервиса drop-service):**
```bash
cd src
go test ./services/...
```

**3. Запуск нагрузочного теста:**
```bash
cd src
go run ./loadtest -users 200 -codes 100
```

---

## 📝 Лицензия

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](./LICENSE)