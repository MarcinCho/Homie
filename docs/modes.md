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
| `HOMIE_FILES_DIR` | `files/` obok pliku bazy SQLite (dla Postgresa `./files`) | katalog plików aplikacji: zaszyfrowane dokumenty (`documents/`). Cały katalog trafia do `homie backup`, więc dokumenty są w kopiach zapasowych bez dodatkowej konfiguracji |
| `HOMIE_FILES_QUOTA_BYTES` | `0` | limit bajtów plików Sejfu na gospodarstwo (`0` = bez limitu, zachowanie `selfhost`; wartość `> 0`, np. `1073741824`, włącza kontrolę przed zapisem na dysk) |
| `HOMIE_MASTER_KEY` | brak | klucz szyfrujący klucze (KEK) sejfu: base64, dokładnie 32 bajty po dekodowaniu. Ustawienie obu tej zmiennej i `HOMIE_MASTER_KEY_FILE` to błąd startu |
| `HOMIE_MASTER_KEY_FILE` | brak | plik z kluczem KEK w base64; alternatywa dla zmiennej (wygodna pod Dockera: montowany plik) |
| `HOMIE_SECRET_KEY` | brak | **tylko do odczytu starych blobów `enc:v1:`** (sekrety sprzed sejfu). Nie używa się go już do nowych zapisów — one idą zawsze przez sejf (DEK gospodarstwa). Po podniesieniu danych do `enc:v2:` można go usunąć |
| `HOMIE_COOKIE_SECURE` | `true` | ciastka tylko przez HTTPS; ustaw `false` tylko do lokalnych testów po HTTP |
| `HOMIE_SESSION_IDLE` | `168h` | wygaśnięcie po bezczynności |
| `HOMIE_SESSION_MAX` | `720h` | maksymalny wiek sesji (nie krótszy niż `HOMIE_SESSION_IDLE`) |
| `HOMIE_REGISTRATION` | `closed` | tryb rejestracji: `closed` (domyślne, zaproszenia) lub `open` (samodzielna rejestracja z weryfikacją e-mail; wymaga SMTP) |
| `HOMIE_SMTP_HOST` | brak | host serwera SMTP do wysyłki e-maili (wymagany dla rejestracji `open` i resetu hasła) |
| `HOMIE_SMTP_PORT` | `587` | port SMTP (STARTTLS gdy serwer ogłasza) |
| `HOMIE_SMTP_USER` | brak | opcjonalny użytkownik SMTP (PLAIN AUTH) |
| `HOMIE_SMTP_PASS` | brak | opcjonalne hasło SMTP |
| `HOMIE_SMTP_FROM` | brak | nadawca wiadomości (np. `Homie <noreply@example.com>`; wymagany razem z `HOMIE_SMTP_HOST`) |

Zmienne mają prefix `HOMIE_`; przed rebrandingiem (do wersji „Mealplan") były to `MEALPLAN_MODE`, `MEALPLAN_ADDR` itd. — warstwy kompatybilności nie ma, stare nazwy przestały działać.

Czasy podajemy w formacie Go (`168h`, `30m`).

### Klucz sejfu (HOMIE_MASTER_KEY)

Szyfrowanie w spoczynku jest zawsze włączone. KEK przychodzi z `HOMIE_MASTER_KEY` (base64, 32 bajty: `head -c 32 /dev/urandom | base64`) albo z pliku `HOMIE_MASTER_KEY_FILE`. Gdy obu nie ma, pierwsze uruchomienie generuje plik `homie.key` (0600) obok pliku bazy SQLite — dla Postgresa w katalogu roboczym — i ostrzega w logu: wygenerowany klucz leży wtedy w tym samym wolumenie co baza, więc wzmocnij to przeniesieniem klucza poza wolumen i osobną kopią w menedżerze haseł. **Utrata klucza = nieodwracalna utrata zaszyfrowanych danych.** Rotacja: `homie keys rotate --new-key …` (zatrzymaj serwer, uruchom z nowym kluczem; stary klucz zachowaj chwilę dla starszych kopii zapasowych). Szczegóły: [Bezpieczeństwo](security.md).

Klucz OpenRouter dla asystenta produktów nie jest zmienną środowiskową: administrator ustawia go w aplikacji (menu konta → Ustawienia gospodarstwa → „Asystent produktów (OpenRouter)"), osobno dla każdego gospodarstwa; aplikacja szyfruje go DEK-iem gospodarstwa (`enc:v2:`), a `HOMIE_SECRET_KEY` służy tylko do odczytu starych zapisów. Zobacz [Bezpieczeństwo](security.md).

### Katalog plików (HOMIE_FILES_DIR)

Zaszyfrowane pliki dokumentów (Sejf, Etap 2) lądują pod katalogiem plików, w podkatalogu `documents/` (`<FilesDir>/documents/<losowy identyfikator>.bin`, uprawnienia 0600). Domyślnie to `files/` obok pliku bazy SQLite — ten sam katalog, który pakuje `homie backup`, więc dokumenty objęte są kopią zapasową automatycznie; dla Postgresa (brak pliku bazy) domyślnym katalogiem jest `./files` w katalogu roboczym. Zmienna `HOMIE_FILES_DIR` pozwala wskazać inny wolumen — wtedy ustaw ją też wszędzie tam, gdzie uruchamiasz `homie backup` (kopię tworzy z katalogu wskazanego konfiguracją, nie z domyślnego położenia). Szyfrowanie treści opisuje [Bezpieczeństwo](security.md#dokumenty-sejf); zauważ, że `HOMIE_FILES_DIR` nie wpływa na położenie klucza sejfu (`HOMIE_MASTER_KEY`/`HOMIE_MASTER_KEY_FILE` albo awaryjny `homie.key` obok bazy).

### Tryb hosted (rejestracja i e-maile)

W trybie `hosted` samodzielna rejestracja jest sterowana zmienną `HOMIE_REGISTRATION=open` oraz konfiguracją SMTP (`HOMIE_SMTP_HOST` + `HOMIE_SMTP_FROM`, opcjonalnie `HOMIE_SMTP_USER`/`HOMIE_SMTP_PASS`). Rejestracja zapisuje wiersz oczekujący (`pending_registration`, TTL 24 h) i wysyła link `/register/{token}`; konto i gospodarstwo powstają dopiero po weryfikacji tokenu (`POST /api/v1/auth/verify`). Reset hasła (`POST /api/v1/auth/forgot` → `/reset/{token}`, TTL 1 h) również wymaga skonfigurowanego SMTP; w razie braku SMTP operator ma awaryjną komendę `homie users reset-password <login>`. Nadzorowanie instancji zapewniają `homie ops` oraz `homie households disable|enable <id>`.
