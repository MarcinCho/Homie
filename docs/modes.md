# Tryby wdrożenia i konfiguracja

Jedna baza kodu, dwa tryby wybierane zmienną `HOMIE_MODE`. Dziś działa `selfhost`. Wartość `hosted` jest przyjmowana przez konfigurację, ale niczego jeszcze nie zmienia: samodzielna rejestracja i obsługa zaufanego reverse proxy są planowane.

Silnik bazy wybiera się niezależnie od trybu: SQLite (domyślnie, jeden plik) albo Postgres (`HOMIE_DB_DRIVER=postgres`). Oba silniki przechodzą te same testy.

| Obszar | `selfhost` | `hosted` (planowany) |
|---|---|---|
| Baza | SQLite albo Postgres | Postgres |
| Rejestracja | zamknięta, zaproszenia | samodzielna |
| Sieć | Tailscale | reverse proxy i własna domena |

```mermaid
flowchart TD
    S[Start aplikacji] --> C{HOMIE_DB_DRIVER}
    C -- sqlite --> L[Plik bazy, migracje]
    C -- postgres --> P[Połączenie pgx, migracje]
    L --> R[Serwer HTTP]
    P --> R
```

## Zmienne środowiskowe

| Zmienna | Domyślnie | Opis |
|---|---|---|
| `HOMIE_MODE` | `selfhost` | `selfhost` lub `hosted` |
| `HOMIE_ADDR` | `:8080` | adres nasłuchu |
| `HOMIE_DB_DRIVER` | `sqlite` | `sqlite` lub `postgres` |
| `HOMIE_DB_DSN` | `file:mealplan.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)` | połączenie z bazą (w obrazie Docker: plik `/data/mealplan.db`). Nazwa pliku bazy zachowuje starą nazwę projektu, żeby istniejące instalacje nie straciły danych |
| `HOMIE_COOKIE_SECURE` | `true` | ciastka tylko przez HTTPS; ustaw `false` tylko do lokalnych testów po HTTP |
| `HOMIE_SESSION_IDLE` | `168h` | wygaśnięcie po bezczynności |
| `HOMIE_SESSION_MAX` | `720h` | maksymalny wiek sesji (nie krótszy niż `HOMIE_SESSION_IDLE`) |

Zmienne mają prefix `HOMIE_`; przed rebrandingiem (do wersji „Mealplan") były to `MEALPLAN_MODE`, `MEALPLAN_ADDR` itd. — warstwy kompatybilności nie ma, stare nazwy przestały działać.

Czasy podajemy w formacie Go (`168h`, `30m`).

Klucz OpenRouter dla asystenta produktów nie jest zmienną środowiskową: administrator ustawia go w aplikacji (menu konta → Ustawienia gospodarstwa → „Asystent produktów (OpenRouter)”), osobno dla każdego gospodarstwa. Zobacz [Bezpieczeństwo](security.md).
