# Task Service API

## 📌 Общая логика работы

### Связь задачи и рекуррентности

- **Обычная задача** → не имеет связанной записи в таблице `task_recurrences`
- **Периодичная задача** → имеет связь **1 к 1** с таблицей `task_recurrences`

Периодичность не является частью задачи, а хранится отдельно. Это позволяет:
- Не засорять модель задачи лишними полями
- Гибко управлять правилами повторения
- Легко расширять типы рекуррентности в будущем

### Transaction Management (Unit of Work)

**При создании/обновлении периодичной задачи используется паттерн Unit of Work:**

```
┌─────────────────────────────────────────────────────────┐
│                    Transaction (UOW)                     │
├─────────────────────────────────────────────────────────┤
│  1. INSERT/UPDATE into tasks                            │
│  2. INSERT/UPDATE into task_recurrences (UPSERT)        │
│  3. COMMIT (или ROLLBACK при ошибке)                    │
└─────────────────────────────────────────────────────────┘
```

**Обычные задачи** создаются и обновляются без транзакции — простой `INSERT/UPDATE`.

**Почему так?**
- Для обычных задач транзакция избыточна — одна операция, одна таблица
- Для периодичных задач важна атомарность: либо создаются оба объекта, либо ничего

---

## 📊 Типы рекуррентности

| Тип | Поле | Пример | Следующая дата |
|-----|------|--------|----------------|
| **daily** | `interval_days` | `2` | `due_date + interval_days` |
| **monthly** | `day_of_month` | `15` | следующий месяц, 15 число |
| **dates** | `dates[]` | `["2024-12-25", "2024-12-31"]` | следующая дата из массива |
| **even** | - | - | `due_date + 2` (остается четным) |
| **odd** | - | - | `due_date + 2` (остается нечетным) |

### Строгая валидация

При создании/обновлении проверяется, что для каждого типа переданы **только разрешенные поля**:

```json
// ✅ Правильно
{
  "type": "daily",
  "interval_days": 2
}

// ❌ Ошибка: лишнее поле
{
  "type": "daily",
  "interval_days": 2,
  "day_of_month": 15  // not allowed for daily
}
// Response: {"error": "day_of_month is not allowed for daily recurrence"}
```

---

## 🔄 API Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST   | `/api/v1/tasks` | Create task (supports recurrence) |
| GET    | `/api/v1/tasks` | List all tasks |
| GET    | `/api/v1/tasks/{id}` | Get task by ID |
| PUT    | `/api/v1/tasks/{id}` | Update task (partial update supported) |
| DELETE | `/api/v1/tasks/{id}` | Delete task |
| PUT    | `/api/v1/tasks/{id}/complete` | Complete task (updates due_date for recurring) |

### Complete endpoint logic

- **Обычная задача** → меняет статус на `done`
- **Периодичная задача** → вычисляет следующую дату и обновляет `due_date`

```
Complete (daily, interval_days=2):
  due_date: 2024-01-01 → 2024-01-03 → 2024-01-05 ...
```

---

### Почему рекуррентность в `Task`?

```go
type Task struct {
    // ...
    Recurrence *Recurrence `json:"recurrence,omitempty"`
}
```

Это сделано для удобства API — клиент получает задачу вместе с её правилом повторения.  
В БД данные хранятся в разных таблицах, но на уровне домена они объединены.

---

## ⚠️ Известные недочеты (Technical Debt)

Есть некорые нарушения ЧА, например вызов .ToDomain() в хэндлере, также нет отдельного
interface для транзакций. Возможные нарушения, DRY(2 валидатора, методы репозитория).
Также не реализована логика complete для типов задач с массивом dates[], советую не тестировать.

## 🚀 Возможные улучшения

1. **Вынести маппинг DTO ↔ Domain в отдельный пакет `mapper`**
2. **Создать единую функцию валидации для recurrence**
3. **Реализовать паттерн UnitOfWork для управления транзакциями**
4. **Добавить интерфейс `Transaction` для абстракции от `pgx`**
5 **Написать integration tests для проверки транзакций**

---

## 🧪 Примеры запросов

### Создание daily задачи

```bash
curl -X POST http://localhost:8080/api/v1/tasks \
  -H "Content-Type: application/json" \
  -d '{
    "title": "Water plants",
    "description": "Every 2 days",
    "status": "new",
    "due_date": "2024-01-01",
    "recurrence": {
      "type": "daily",
      "interval_days": 2
    }
  }'
```

### Complete задачи

```bash
curl -X PUT http://localhost:8080/api/v1/tasks/1/complete
```

### Обновление задачи

```bash
curl -X PUT http://localhost:8080/api/v1/tasks/1 \
  -H "Content-Type: application/json" \
  -d '{
    "title": "New title",
    "due_date": "2024-02-01"
  }'
```

---

## 📝 Заключение

Сервис реализует базовый CRUD с поддержкой рекуррентных задач.  
Архитектурные решения имеют как плюсы (простота, читаемость), так и минусы (нарушение некоторых принципов Clean Architecture, дублирование кода).

**Главное достижение:**  
Unit of Work для периодичных задач гарантирует целостность данных — либо создаются оба объекта, либо ничего.