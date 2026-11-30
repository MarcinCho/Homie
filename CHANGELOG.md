# Changelog

## Unreleased

### Skalowanie porcji per domownik

- **Opt-in, domyślnie wyłączone**: każdy domownik może w Konto → Wartości odżywcze włączyć „Skaluj posiłki do siebie" i ustawić własny współczynnik porcji (`0.25`–`5.0`, krok 0.25; np. `2.0` = podwójna porcja każdego posiłku). Wyłączenie (albo `null`) wraca do standardowej porcji — bez zmian w liczeniu dla nikogo, kto opcji nie włączy.
- **Migracja `0023_nutrition_portion_factor.sql`**: kolumna `nutrition_settings.portion_factor` (`REAL`, `NULL` = wyłączone).
- **Backend (`internal/nutrition`, `internal/store`, `internal/httpapi`)**: `GET/PUT /me/nutrition` rozszerzone o `portionFactor` (poza zakresem → `422 invalid_input`); `BuildDay` skaluje wszystkie pozycje posiłków (przepisy i „na mieście") współczynnikiem, dziennik przekąsek pozostaje bez skalowania (osobiste gramatury są już dokładne); `Missing` i źródła danych bez zmian; `/me/nutrition/days` zwraca `portionFactor` w każdym dniu.
- **Frontend (`web/`)**: przełącznik i pole liczbowe na koncie (pole widoczne tylko po włączeniu), chip „posiłki ×2" w podsumowaniu dnia na stronie Dziś (tylko gdy współczynnik jest ustawiony i różny od 1); wartości kcal przy posiłkach pochodzą z backendu i są już przeskalowane.

### Tryb hosted — frontend (6.0-c)

- Rejestracja i hasła w interfejsie: strona `/register` (walidacja 12+, „Sprawdź e-mail"), `/register/{token}` weryfikuje konto i loguje automatycznie, `/forgot` i `/reset/{token}` obsługują reset hasła — zawsze neutralny komunikat, bez zdradzania, czy konto istnieje. Link „Załóż nowy dom" na stronie logowania pokazuje się tylko, gdy serwer raportuje otwartą rejestrację (`GET /auth/status` zwraca teraz pole `registration`).
- Konto: samodzielna zmiana hasła oraz **usuwanie konta** z potwierdzeniem dwuetapowym i hasłem; blokada ostatniego administratora ma własny komunikat.
- Dokumenty: pasek użycia Sejfu (X / Y przez `formatSize`); ukryty przy braku limitu, ostrzeżenie od 80%, czerwony przy 100%.
- Strony `/regulamin` i `/prywatnosc` — uczciwa polityka prywatności (m.in. wprost: pliki Dokumentów szyfrowane AES-256-GCM, ale **klucz przechowuje operator** — model „operator może odczytać", nie zero-knowledge), regulamin z punktem o nadużyciach (operator może wyłączyć gospodarstwo). Linki w stopce strony logowania.

### Tryb hosted — quota i konto (6.0-b)

- **Quota plików Sejfu per gospodarstwo (`HOMIE_FILES_QUOTA_BYTES`)**: nowa zmienna środowiskowa (domyślnie `0` = bez limitu), zapytanie `HouseholdFilesBytes` w `internal/store`, kontrola w `documents.Service.Upload` przed zapisem pliku na dysk (`413 quota_exceeded` z polami `usedBytes` i `quotaBytes`, zdarzenie audytu `quota_exceeded`) oraz nowa trasa `GET /api/v1/household/usage` (`{"filesBytes": N, "quotaBytes": N | null}`).
- **Samodzielne usuwanie konta (`DELETE /api/v1/auth/account`)**: weryfikacja hasła (`403 invalid_credentials`), ta sama ścieżka czyszczenia i blokady ostatniego administratora co `RemoveMember` (`409 last_admin`), trwałe usunięcie wiersza `app_user` (kaskada sesji/członkostw/zaproszeń, `NULL` na `document.created_by`), wygaszenie ciasteczek sesji (`204`) i zdarzenie audytu `account_deleted` z loginem w `details`.
- **Dokumentacja i OpenAPI**: zaktualizowano `api/openapi.yaml`, `docs/modes.md`, `docs/security.md` i `docs/threat-model.md`.

### Tryb hosted — fundamenty (6.0-a)

- **Migracje `0021_pending_registration.sql` i `0022_household_disabled.sql`**: tabele `pending_registration` (TTL 24 h) i `password_reset` (TTL 1 h) z okresowym czyszczeniem w `PurgeExpired` oraz kolumna `household.disabled` (0/1).
- **Rejestracja, hasła i konto (`internal/auth`, `internal/httpapi`, `api/openapi.yaml`)**: `POST /api/v1/auth/register` (`HOMIE_REGISTRATION=closed|open`, anty-enumeracja `202`, alert dla istniejących kont), `POST /api/v1/auth/verify` (atomowe tworzenie gospodarstwa, admina i sesji), `POST /api/v1/auth/password`, `POST /api/v1/auth/forgot`, `POST /api/v1/auth/reset` (kasowanie wszystkich sesji), `GET /api/v1/me/account`, blokada wyłączonych gospodarstw (`403 household_disabled`) oraz dedykowane limity (`register` 10/min, `forgot` 5/min).
- **SMTP (`internal/mail`, `internal/config`)**: lekki klient `net/smtp` z obsługą `STARTTLS` i polskimi szablonami e-mail bez zewnętrznych zależności; konfiguracja `HOMIE_SMTP_*` i `HOMIE_REGISTRATION`.
- **CLI operatora (`cmd/homie`)**: `homie users reset-password <login>`, `homie households disable|enable <id>` oraz `homie ops`.
- **Audyt XFF i zdarzenia audytu**: rozszerzone testy i obsługa wielokrotnych nagłówków `X-Forwarded-For` od prawej w `clientIP`; nowe stałe audytu w `internal/domain/audit.go`.

### Sprzęty (inwentarz) — backend

- **Migracja `0020_assets.sql`**: tabela `asset` z izolacją gospodarstw (`household_id`), kategorią enum, ceną w groszach (`price_cents`), gwarancją (`warranty_months`, `warranty_until`) i opcjonalnym linkiem `receipt_document_id` do tabeli `document` (`ON DELETE SET NULL`).
- **Domena `internal/assets` i API `/api/v1/assets`**: pełny CRUD (`GET`, `POST`, `GET/{id}`, `PATCH/{id}`, `DELETE/{id}`), filtry `q`/`category`/`warranty_expiring_within`, wyliczanie `warrantyUntil` z przycinaniem końca miesiąca oraz serwerowy status `warrantyStatus` (`none`/`expired`/`expiring`/`active`), kontrola uprawnień przy linkowaniu paragonu `sensitive` (`403` dla członka).
- **Integracje**: zdarzenia wygasania gwarancji w kanale iCal (`homie-asset-<id>@homie`) oraz sekcja `Gwarancje (7 dni)` w porannym przeglądzie PWA; zaktualizowano `api/openapi.yaml`, `docs/api.md` i `docs/threat-model.md`.

### Przypomnienia PWA — backend

- **Migracje `0017_reminder_settings.sql`, `0018_push_subscription.sql`, `0019_push_keys.sql`**: ustawienia przypomnień per użytkownik (wiersz tworzony leniwie, domyślnie wyłączone i godzina 8), subskrypcje Web Push (`endpoint`, `p256dh`, `auth`) oraz singleton pary kluczy VAPID P-256 serwera.
- **Domena `internal/reminders`**: budowniczy przeglądu dnia (posiłki z kucharzem, zadania dziś + liczba zaległych, płatności `pending` dziś + suma zaległych PLN, niewrażliwe dokumenty wygasające w ciągu 7 dni; pusty dzień nie generuje powiadomienia), leniwe tworzenie kluczy VAPID, wysyłka Web Push RFC 8030/8291/8292 (`aes128gcm` + VAPID JWT ES256) przez `github.com/SherClockHolmes/webpush-go` z automatycznym czyszczeniem martwych subskrypcji (`404`/`410`).
- **API `/api/v1/me/reminders` i `/api/v1/me/push-subscription`**: prywatne trasy per użytkownik (sesja + CSRF) oraz pętla schedulera w `cmd/homie/main.go` (tick co minutę w lokalnej strefie serwera); zaktualizowano `api/openapi.yaml`, `docs/api.md`, `docs/quickstart.md` i `docs/threat-model.md`.

### Kanał iCal — backend (Etap 5b)

- **Migracja `0016_calendar_token.sql`**: tabela `calendar_token` (jeden hash SHA-256 tokenu per gospodarstwo, rotacja przez nadpisanie wiersza).
- **Generator RFC 5545 (`internal/calendar`)**: eksport całodniowych zdarzeń (`DTSTART;VALUE=DATE`) w oknie od dziś − 14 dni do dziś + 120 dni — posiłki z planu (ze slotem i kucharzem), otwarte zadania z terminem, płatności `pending` z terminem oraz wyłącznie niewrażliwe dokumenty (`sensitive = 0`) z `valid_until`; poprawne escapowanie `SUMMARY`, końce linii CRLF i zawijanie linii >75 oktetów bez rozcinania znaków UTF-8.
- **API admina i kanał publiczny**: `GET/POST/DELETE /api/v1/household/calendar-token` (tylko administrator, audyt `calendar_token_rotated` / `calendar_token_revoked`) oraz publiczna trasa `GET /api/v1/calendar/{token}.ics` (`text/calendar; charset=utf-8`, `Cache-Control: no-store`, `404` dla błędnego/cofniętego tokenu); zaktualizowano `api/openapi.yaml`, `docs/api.md` i `docs/threat-model.md`.

### Dokumenty (Sejf) — backend (Etap 2)

- **Moduł Dokumenty (backend)**: dokument = plik (PDF/JPEG/PNG do 25 MB) plus metadane (tytuł, kategoria, wystawca, numer, daty wystawienia i okres ważności, notatka, do 10 tagów). Nowe trasy pod `/api/v1/documents` (lista z filtrami `q`/`category`/`expiring_within`, upload `multipart/form-data`, szczegóły, pobieranie pliku, zmiana metadanych `PATCH`, usuwanie); specyfikacja w `api/openapi.yaml`. Frontend modułu to następny etap.
- **Szyfrowanie plików**: treść jest szyfrowana DEK-iem gospodarstwa (AES-256-GCM) i ląduje pod katalogiem plików (`files/documents/`, uprawnienia 0600) — w bazie tylko metadane, a oryginalna nazwa pliku nigdy nie trafia na dysk (tylko do wyświetlenia i nagłówka pobierania). Nowa zmienna `HOMIE_FILES_DIR` (domyślnie `files/` obok bazy, dla Postgresa `./files`); `homie backup` pakuje cały katalog plików, więc dokumenty objęte są kopiami zapasowymi automatycznie.
- **Bezpieczeństwo wgrania**: typ pliku rozpoznawany wyłącznie po treści (MIME sniff pierwszych 512 bajtów, deklaracja klienta ignorowana; `415 unsupported_type` dla innych niż PDF/JPEG/PNG), obrazy dekodowane i zapisywane od nowa (usuwa EXIF/GPS, w tym lokalizację z aparatu), z limitem pikseli przeciw bombie dekompresji; PDF przechodzi bez zmian — metadane PDF zostają (świadome ograniczenie, opisane w threat-model). Pobieranie zawsze jako załącznik (`Content-Disposition: attachment` z bezpiecznie zakodowaną nazwą), bez cache.
- **Uprawnienia i audyt**: dokument `sensitive` widzi i usuwa wyłącznie administrator (dla członka `404`, jak obcy zasób); flagę `sensitive` zmienia tylko administrator (`403` dla członka). Szczegóły i pobranie pliku zapisują zdarzenia `document_opened`/`document_downloaded` (gospodarstwo, użytkownik, dokument); lista nie zapisuje zdarzeń. Izolacja gospodarstw testowana end-to-end (obcy dokument: `404` na szczegółach, pobieraniu, zmianie i usunięciu).
- Migracja `0013_documents.sql` (przenośna SQLite/Postgres); nowe kody błędów: `too_large` (413, plik >25 MB) i `unsupported_type` (415). Opis: [API](docs/api.md#dokumenty-sejf), [Bezpieczeństwo](docs/security.md#dokumenty-sejf), [Tryby i konfiguracja](docs/modes.md#katalog-plików-homie_files_dir).

### Zadania i obowiązki — backend

- **Migracja `0014_tasks.sql`**: tabela `task` z izolacją gospodarstw (`household_id`), wykonawcą (`assignee_id` z `ON DELETE SET NULL`), terminem, priorytetem, kategorią, spójną cyklicznością (`recurrence_interval`, `recurrence_unit`) i statusem (`open`, `done`, `cancelled`).
- **Domena `internal/tasks` i persystencja w `internal/store`**: walidacja pól i przynależności wykonawcy do gospodarstwa; atomowe ukończenie zadania cyklicznego tworzące w tej samej transakcji następną otwartą instancję (`max(dueDate, dziś) + interwał`); ponowne otwarcie czyszczące `doneAt`/`doneBy`.
- **API `/api/v1/tasks` i `/api/v1/tasks/{id}`**: `GET` z filtrami (`status`, `assignee_id`, `category`, `due_before`, `overdue`) i sortowaniem (`due_date` NULLS LAST rosnąco, potem `created_at` DESC), `POST`, `GET`, `PATCH` oraz `DELETE`; zaktualizowano `api/openapi.yaml` i `docs/api.md`.
=======
### Płatności — backend

- **Migracja `0015_payments.sql` i warstwa store**: tabela `payment` (izolacja gospodarstw, kwoty w groszach `amount_cents`, kierunek `out`/`in`, kategorie, termin `due_date`, opcjonalna cykliczność `month`/`year`, statusy `pending`/`paid`/`skipped`, `paid_on`/`paid_by`), CRUD, filtrowanie, sortowanie (`due_date` NULLS LAST, `created_at` DESC), atomowe `CompletePayment` oraz `PaymentSummary`.
- **Domena `internal/finance`**: walidacja wejścia, przejścia statusów (`paid` tworzy następną instancję cykliczną z przycinaniem końca miesiąca; `pending` czyści `paid_on`/`paid_by`; `skipped` zamyka bez nowej instancji).
- **API `/api/v1/payments`**: `GET/POST /payments`, `GET/PATCH/DELETE /payments/{id}`, `GET /payments/summary?month=YYYY-MM`, kontrakt w `api/openapi.yaml` i opis w `docs/api.md`.
- **Spójność JSON**: pola API Płatności używają camelCase jak Zadania i Dokumenty (`amountCents`, `dueDate`, `recurInterval`, `recurUnit`, `paidOn`, `paidBy`, `createdAt`, `updatedAt`, `createdBy`) — ujednolicenie zrobione przed powstaniem frontendu modułu; nazwy kolumn bazy pozostają snake_case, jak w całym schemacie.

### Pulpit „Dziś" (Etap 5a)

- Strona główna agreguje całe gospodarstwo: pod posiłkami dnia (bez zmian) karty **Zadania** (otwarte z terminem do 7 dni, zaległe wyróżnione, chip „Dziś"), **Do zapłacenia** (pending z terminem do 7 dni, suma wydatków, zaległe wyróżnione), **Ważności dokumentów** (okno 30 dni, badge „wrażliwy" dla admina) i **Bilans miesiąca** (wpływy, wydatki, bilans z kolorem znaku). Cztery pobrania lecą równolegle; każdy blok ma własne ładowanie, błąd z przyciskiem ponowienia i stan pusty — awaria jednego nie psuje reszty. Wiersze prowadzą do list modułów.

### Kalendarz, panel iCal, przypomnienia — frontend (Etap 5c)

- Nowy widok `/calendar`: siatka miesiąca z chipami per rodzaj (posiłki, zadania, płatności, ważności dokumentów), nawigacja między miesiącami i panel rozwinięcia dnia. Na telefonie Kalendarz w menu awatara (powierzchnia przeglądowa, nie codzienna akcja), na desktopie sekcja w pasku.
- Panel **„Kalendarz zewnętrzny (iCal)"** w Ustawieniach gospodarstwa (tylko admin): stan linku, „Wygeneruj link" z jednorazowym URL do skopiowania, „Cofnij dostęp" z potwierdzeniem.
- **„Przypomnienia"** na Koncie: przełącznik i godzina przeglądu dnia (0–23) oraz subskrypcja powiadomień push na urządzeniu (Web Push, klucz VAPID z serwera; stany: odmowa, brak wsparcia, brak VAPID; na iPhonie wymagane „Dodaj do ekranu początkowego").
- Service worker `sw.js`: powiadomienia push (obronny parser payloadu) i klik → powrót do aplikacji; celowo nic nie cachuje — aplikacja czyta świeże dane.

### Sprzęty (inwentarz domu) — frontend

- Nowy moduł **Sprzęty** (`/assets`): inwentarz z chipami gwarancji liczonymi serwerowo — „gwarancja do 20.12.2029", „kończy się …" (≤30 dni), „po gwarancji". Szukajka, kategorie, przełącznik „Kończące się gwarancje", cena w złotych (parsowanie przecinka/kropki jak w Płatnościach), numer seryjny, pokój.
- Dialog sprzętu: gwarancja w trzech wzajemnie wykluczających trybach (bez / na czas w miesiącach lub latach / do daty) oraz **paragon z Sejfu** (select z listy dokumentów; wrażliwy paragon może podpiąć tylko administrator — błąd pokazywany w dialogu, nic się nie zapisuje).
- Integracje: piąty blok pulpitu „Gwarancje sprzętów" (okno 30 dni) i piąty rodzaj zdarzeń w kalendarzu. Na telefonie Sprzęty w menu awatara, na desktopie w pasku po Płatnościach.

### Poprawki po audycie kodu

- **Pliki sejfu zapisywane atomowo** (zapis tymczasowy + rename): kopia zapasowa tarująca katalog plików przy działającym serwerze widzi cały nowy plik albo stary, nigdy w połowie zapisu — odtworzenie nie może wydać uszkodzonego dokumentu.
- **Przegląd dnia przycinany do 3500 bajtów**: Web Push ogranicza payload do ~4 KiB; jeden bardzo długi dzień kończył się milczącą porażką całego powiadomienia, teraz treść jest przycinana bez rocinania znaków UTF-8 (z wielokropkiem).
- **Cykliczne płatności liczą następny termin jak zadania** — od `max(termin, dziś)`: zapłacona późno pozycja nie tworzy kaskady zaległych rat do odklikiwania (wcześniej następna rata wychodziła z zaległej daty, czyli od razu po terminie).
- **Kontakt VAPID** powiadomień push to teraz prawdziwy adres (`marcin.chowaniec@outlook.com`) zamiast `mailto:homie@localhost`.
- **Jedna para helperów zamiast czterech kopii**: `domain.AddMonthsClamped` (przycinanie końca miesiąca — wcześniej osobne kopie w Płatnościach i Sprzętach) oraz `domain.FormatPLN` (kanał iCal i poranny przegląd miały identyczne funkcje).
- **`domain.Opt[T]`**: jedna definicja „pominięte/null/wartość" dla PATCH w całym API — wcześniej `Opt` w finance, `optField` w obsłudze płatności i `optString`/`optInt` w zadaniach; semantyka JSON bez zmian, testy nietknięte.
- **`DocumentFilter` mieszka w domenie** (alias zostaje w store): pakiet Dokumentów nie importuje już typu z warstwy persystencji.
- **`validityChip` w `documents.ts`**: chipy ważności („do 12 gru" / „po terminie…") w jednej wersji — lista, widok szczegółów i pulpit trzymały trzy kopie tego samego formatowania.

### Fundamenty bezpieczeństwa (Etap 1)

- **Sejf danych (`internal/vault`)**: szyfrowanie w spoczynku jest zawsze włączone. Klucz serwera (KEK, 32 bajty) przychodzi z `HOMIE_MASTER_KEY` (base64) albo `HOMIE_MASTER_KEY_FILE`; gdy obu brak, pierwsze uruchomienie generuje plik `homie.key` (0600) obok pliku bazy z ostrzeżeniem w logu. Sekrety gospodarstwa szyfruje losowy klucz per gospodarstwo (DEK), w bazie leżący wyłącznie zawinięty KEK-iem (nowa tabela `household_key`, tworzona leniwie).
- **Klucz OpenRouter gospodarstwa jest teraz szyfrowany (`enc:v2:`)** zamiast jawnego tekstu. Stare zapisy (jawny tekst i `enc:v1:` z `HOMIE_SECRET_KEY`) są czytane przejrzyście i podnoszone do `enc:v2:` przy pierwszym odczycie; `HOMIE_SECRET_KEY` służy odtąd wyłącznie do odczytu starych blobów i po podniesieniu można go usunąć. Zmiana klucza zapisuje zdarzenie audytu `secret_changed` (bez treści klucza).
- **Rotacja klucza**: `homie keys rotate --new-key base64 | --new-key-file plik` przepakowuje wszystkie DEK-i w jednej transakcji (zdarzenie `key_rotated`); zaszyfrowane dane się nie zmieniają, a stary KEK przestaje działać. Zatrzymaj serwer na czas rotacji i uruchom go z nowym kluczem; stary klucz zachowaj chwilę dla starszych kopii.
- **Kopie zapasowe**: `homie backup --out plik.homiebak` tworzy szyfrowane archiwum (AES-256-GCM chunkami po 8 MiB): spójna kopia bazy SQLite (`VACUUM INTO`, także przy działającej aplikacji) plus katalog plików. Klucz archiwum jest wyprowadzany z KEK-a przez HKDF (`homie-backup-v1`) — inny niż KEK. `homie restore plik.homiebak --out katalog` weryfikuje integralność (nagłówek: wersja, liczba chunków, SHA-256; nagłówek uwierzytelniony w każdym chunku) i rozpakowuje do wskazanego katalogu, nigdy nie nadpisując `/data` sam. Postgres nie jest (jeszcze) wspierany (`not supported yet`); dla Postgresa pozostaje `pg_dump`. Zdarzenia `backup_created`/`backup_failed` idą do audytu.
- **Nowy dokument [Model zagrożeń](docs/threat-model.md)**: scenariusze atakujących (dump bazy, kradzież kopii, exploit aplikacji, domownik bez uprawnień, przyszły operator hostingu) z warstwami obrony, inwentarz mechanizmów i świadome ograniczenia (m.in. klucz serwera ≠ zero-knowledge — ze ścieżką przejścia przez KEK/DEK; limiter w pamięci procesu; CSP stylów).
- Dokumentacja: [Tryby i konfiguracja](docs/modes.md) (klucze środowiskowe), [Bezpieczeństwo](docs/security.md) (sekcja „Sekrety i sejf" i „Kopie zapasowe"), [Szybki start](docs/quickstart.md) (procedura kopii i odtwarzania krok po kroku).

### Homie — nowa nazwa platformy

- Mealplan zostaje **Homie**, platformą HomeOps (zarządzanie domem jak projektem). Jedzenie to teraz moduł „Jedzenie" — funkcjonalnie bez zmian.
- Zmienne środowiskowe mają prefix `HOMIE_` (`HOMIE_MODE`, `HOMIE_ADDR`, `HOMIE_DB_DRIVER`, `HOMIE_DB_DSN`, `HOMIE_COOKIE_SECURE`, `HOMIE_SESSION_IDLE`, `HOMIE_SESSION_MAX`, a także `HOMIE_TRUSTED_PROXIES` i `HOMIE_SECRET_KEY`) — bez warstwy kompatybilności, stare nazwy `MEALPLAN_*` przestały działać.
- Binarka to `homie` (`cmd/homie`, `bin/homie`, `make run` uruchamia `./bin/homie`), obraz Dockera i kontener w przykładach to `homie`, wolumen `homie-data`.
- Ciastka: `homie_session` i `homie_csrf` (dawniej `mealplan_session` / `mealplan_csrf` — istniejące sesje wygasają po aktualizacji). Klucze przeglądarki: `homie.locale`, `homie.theme` (dawniej `mealplan.*` — wybór języka i motywu ustaw się ponownie).
- Nazwa pliku bazy (`mealplan.db`) i moduł Go (`mealplan/...`) zostają bez zmian: dane istniejących instalacji przechodzą bezstratnie, a decyzja o zmianie nazwy repozytorium jest odroczona.
- Przebranding interfejsu i dokumentacji: tytuł strony, manifest PWA, logo (nowy znak słowny „homie"), ikony, README i dokumentacja.

### Nowa nawigacja

- Shell ma cztery sekcje: **Dziś** (strona główna), **Jedzenie** (Przepisy, Plan, Zakupy, Spiżarnia, Meal prep, Produkty — razem w jednym menu), **Domownicy** i **Konto**.
- Na telefonie dolna nawigacja pokazuje te cztery sekcje, a „Jedzenie" otwiera menu modułów nad zakładkami; na komputerze te same sekcje są w górnym pasku.
- Produkty wyszły z menu konta do sekcji Jedzenie; w menu konta zostały kolory, motyw, Ustawienia gospodarstwa i wylogowanie. Miejsce na kolejne moduły (Dokumenty, Zadania, Płatności, Kalendarz) pojawi się z nimi samymi.

### Aplikacja na telefonie (PWA)

- Stronę można dodać do ekranu początkowego na iPhonie i Androidzie: manifest, ikony (także `apple-touch-icon` dla iOS i ikona maskable) i tryb bez paska adresu.
- Dolna nawigacja i treść omijają pasek home iPhone'a, a w poziomie wycięcie ekranu.
- Serwer wysyła manifest jako `application/manifest+json` także w obrazie Docker bez tablicy typów MIME.

### Bezpieczeństwo

- Porcje meal prepu, zamrażalki i planu są sprawdzane wewnątrz transakcji zapisu (blokada wiersza, na Postgresie `FOR UPDATE`), więc dwa równoczesne zapisy nie zarezerwują tych samych porcji ani nie zejdą poniżej zera. Sprawdzenie „w użyciu" przed usunięciem jest w tej samej transakcji co `DELETE`.
- Asystent produktów nie przyjmuje od modelu powodu „exact", który w edytorze oznacza automatyczne przypisanie produktu; dodatkowo sprawdza to przeglądarka.
- Pierwsze zakładanie konta (`POST /auth/setup`) i kopiowanie tygodnia planu nie mogą się nałożyć przy dwóch równoczesnych żądaniach na Postgresie (zwracają `409`). Migracje `0010_setup_state` i `0011_plan_week_state` dodają do tego dwie tabele pomocnicze i nie zmieniają istniejących danych.

### Zależności

- `golang.org/x/crypto` v0.59.0; w CI `actions/setup-go` v7.
- `.gitattributes` z `eol=lf`: repozytorium ma końce linii LF także na Windowsie z `core.autocrlf=true` (wcześniej padały tam `TestRoutesMatchOpenAPI` i `TestSkillExamplesImport`).

### Nowy wygląd

- Czcionki Red Hat dołączone do aplikacji (bez zewnętrznych serwerów); prostokątne przyciski, karty bez ramek, liniowane wiersze.
- Na komputerze górny pasek z linkami (w tym Meal prep) zamiast bocznego; nazwa gospodarstwa w menu konta na węższych ekranach.
- Ekran Dziś z kartą „co teraz gotujemy” i listą pór; przepis ze składnikami w karcie z licznikiem porcji i krokami obok; plan z wierszem na dzień (na telefonie blok na dzień).
- 5 palet i tryb ciemny zostają, nowy kolor nagłówka karty w każdej palecie.

### Widok przepisu

- Kliknięcie przepisu otwiera widok do czytania: składniki w jednej linii, ponumerowane kroki, kalorie na porcję i link do źródła.
- Liczbę porcji zmieniają przyciski − i +: ilości składników przeliczają się z kuchennym zaokrąglaniem, a sam przepis się nie zmienia.
- „Przepis” na ekranie Dziś otwiera widok od razu na liczbie porcji z planu.
- Edycja jest pod `/recipes/{id}/edit` (przycisk „Edytuj”), a zapis wraca do widoku przepisu.

### Ustawienia gospodarstwa

- Nowa strona „Ustawienia gospodarstwa” w menu konta: nazwa gospodarstwa (zmienia tylko administrator), porcje na posiłek i asystent produktów (klucz OpenRouter). Strona Domownicy zostaje tylko dla osób, ról i zaproszeń.
- Menu konta zamyka się po przejściu na inną stronę (wcześniej zostawało otwarte i zasłaniało Konto, Produkty i Domowników).
- `PUT /household/settings` zmienia tylko przesłane pola i przyjmuje `name` (1–100 znaków, `403` dla nie-administratora); `GET` zwraca też nazwę.

### Wersja angielska

- Interfejs po angielsku: przełącznik „Język / Language” na stronie logowania i na stronie Konto, zapamiętywany w przeglądarce (domyślnie polski). Tłumaczone są wszystkie teksty, komunikaty błędów, daty i liczby (`en-GB`), odmiana porcji i jednostek kuchennych (łyżka → tbsp); także wbudowane teksty Vuetify. Przepisy, nazwy produktów i dokumentacja zostają po polsku.
- Teksty są w `web/src/locales/pl.ts` i `en.ts`; TypeScript pilnuje, żeby angielski miał każdy klucz polskiego, a test, żeby nie zawierał polskich liter.

### Drobne poprawki

- „Dodaj posiłek” podpowiada zwykłą liczbę porcji gospodarstwa zamiast liczby porcji z przepisu.
- Produkt startowy „ziemniaki” nazywa się teraz „ziemniak” (liczba pojedyncza, „ziemniaki” zostaje aliasem); migracja poprawia istniejące gospodarstwa.

### Asystent produktów

- Opcjonalny klucz OpenRouter gospodarstwa (ekran Domownicy; ustawia i usuwa tylko administrator). Klucz leży jawnie w bazie, API zwraca tylko ostatnie 4 znaki, a kopie zapasowe go zawierają. Domyślny model `google/gemini-3.1-flash-lite` można zmienić.
- Import: składniki bez produktu dostają propozycję (istniejący albo nowy produkt) do zatwierdzenia; zatwierdzenie dopisuje nazwę składnika jako alias (do 100 na produkt), więc kolejne importy dopasowują się bez modelu. Gdy model jest niedostępny, edytor to pokazuje i zapis działa jak dotąd.
- „Sprawdź przepisy": propozycje produktów dla składników istniejących przepisów, grupowane po nazwie, z „Zatwierdź wszystkie".
- „Sprawdź produkty" i „Scal z…": scalanie duplikatów przenosi przepisy, spiżarnię (sumowanie, najwcześniejsza data, stały zapas wygrywa), ruchy spiżarni, dziennik i zakupy; nazwy pochłoniętych produktów stają się aliasami, pominięte aliasy są zgłaszane.
- Do OpenRoutera trafiają tylko nazwy składników z ilością i jednostką, nazwy produktów i aliasy, a przy szukaniu duplikatów także wartości na 100 g; zapytania dzielą limit importu (10 na minutę na użytkownika).
- Czerwona cebula jest osobnym produktem.

### Wygląd i dostępność

- Zapisanie przepisu zamyka formularz z komunikatem „Zapisano przepis „…”” (dokąd wraca, opisuje „Widok przepisu” wyżej); usunięcie pokazuje „Usunięto przepis „…””. Komunikaty pokazuje wspólny pasek aplikacji (`stores/notice.ts`), na telefonie pod górnym paskiem.
- Edytor przepisu: „Dodaj produkt” przy składniku tworzy brakujący produkt w bazie (nazwa składnika jest już wpisana) i od razu go przypina, tak jak w spiżarni i dzienniku jedzenia.
- Poprawna odmiana: „1 porcja", „2 porcje", „12 porcji", „5 łyżek", „2 ząbki" (`web/src/polish.ts`); daty w spiżarni po polsku („do 12 lis", „Po terminie: 8 lis"), a data ważna najwyżej 2 dni jest wyróżniona.
- Kontrast: tekst drugorzędny i etykiety pól spełniają WCAG AA (4,5:1) we wszystkich paletach, pilnowane testem; gramy w podsumowaniach bez zbędnych ułamków („139 g", „4,5 g").
- Plan: dzisiejszy dzień wyróżniony, puste dni bez „0 / 2200 kcal", „Ten tydzień" tylko poza bieżącym tygodniem, „Dodaj posiłek" zamiast „Dodaj".
- Przepisy: wyszukiwanie po tytule i tagu (bez polskich znaków), tagi pod tytułem zamiast ucinać go na telefonie.
- Spiżarnia: zwarte karty; stały zapas, data ważności i usuwanie pod ołówkiem przy pozycji.
- Zakupy: nagłówek „Zakupy" z tygodniem pod spodem, sekcja „Masz w domu", „Przenieś kupione do spiżarni" widoczne tylko, gdy jest co przenieść.
- Przyciski bez wersalików także w oknach dialogowych, większe przyciski na ekranach dotykowych, widoczny tor przełączników, pasek aplikacji z tłem (treść nie wchodzi pod logo), jednolite obramowane pola.
- Czytniki ekranu: nazwy okien dialogowych, pasków postępu i przycisków „zrobione"/„dodaj", jedna nawigacja z etykietą, nagłówek na ekranie logowania.

### Umiejętność Claude

- Nazwy składników w liczbie pojedynczej (`jajko`, `pomidor`, `ziemniak`), poza słowami bez liczby pojedynczej; test pilnuje przykładów.
- `mealplan-recipe-format` zawsze podaje wartości na porcję: ze źródła albo wyliczone ze składników (wagi łyżek, szklanek i sztuk, wartości referencyjne na 100 g, kontrola kcal z makroskładnikami), z krótkim wyliczeniem pod przepisem. Nowy przykład z wyliczonymi wartościami; przykłady sprawdza test importu.

### Poprawki

- „Nowy przepis" otwiera się znowu: pusty formularz nie miał pól wartości odżywczych i ekran wywracał się przy pierwszym renderze. Całkiem puste wiersze składników i puste kroki są przy zapisie pomijane zamiast blokować go błędem walidacji.

### Wydajność

- Serwer wysyła pliki aplikacji skompresowane (gzip, jeśli przeglądarka go przyjmuje) i z `ETag`, więc `index.html` i pliki bez skrótu w nazwie są tylko sprawdzane, a nie pobierane od nowa.
- Ikony są rysowane jako SVG tylko z 39 używanych (`web/src/icons.ts`, pilnowane testem) zamiast całej czcionki Material Design Icons: znikają czcionka (~400 KB woff2, ~3 MB innych formatów w binarce) i ~300 KB CSS.
- Widoki poza „Dziś” i logowaniem ładują się przy pierwszym wejściu. Karta otwarta przed wdrożeniem przeładowuje się raz, gdy nie znajdzie starego pliku widoku.

### Meal prep

- Zakładka „Meal prep": sesje gotowania z daniami (przepis i liczba porcji), przydział porcji do wpisów planu („z meal prepu"), wspólna zamrażalka gospodarstwa („z zamrażalki", „❄ Zamroź", ręczne dodawanie) i odpis porcji zjedzonych lub wyrzuconych (`/prep/*`, `/freezer*`). Sesja należy do tygodnia, na który się gotuje: weekendowa do następnego, inne dni do bieżącego (do zmiany przy sesji).
- „Ugotowane" na sesji zdejmuje ze spiżarni składniki wszystkich porcji dań naraz; późniejsze dodanie, usunięcie lub zmiana porcji dania przelicza spiżarnię, a usunięcie ugotowanej sesji oddaje zapasy. „Zrobione" na wpisach z meal prepu nigdy nie rusza spiżarni. Usunięcie sesji, dania lub pozycji zamrażalki z przydziałami jest odrzucane (`in_use`); kopiowanie tygodnia pomija wpisy z meal prepu. Lista zakupów liczy składniki na wszystkie porcje dań sesji.
- Wpisy planu mają `kind` (`meal`, `prep`, `out`), `prepDishId`, `freezerItemId` i `outValues`; nowy rodzaj „Na mieście" z opcjonalnym opisem i wartościami na osobę, bez kucharza i bez zakupów.
- Ustawienie gospodarstwa „Porcji na posiłek" (`/household/settings`, 1-20, domyślnie 2) na ekranie Domownicy; ekran „Dziś" przypomina o nieprzydzielonych porcjach sesji starszej niż 4 dni. Opis: `docs/mealprep.md`.

### Spiżarnia

- Spiżarnia gospodarstwa (`/pantry`, `/pantry/review`): pozycje wskazują produkty (nazwa może rozwiązać się przez alias, nieznana tworzy produkt), ilości w jednostkach bazowych (kg jako g, l jako ml), ilość 0, stały zapas bez ilości, data ważności, przyciski +/- z opóźnionym, szeregowanym zapisem i miesięczny przegląd z przypomnieniem na ekranie „Dziś" po ponad 30 dniach.
- „Zrobione" na posiłku z przepisu zdejmuje składniki przeskalowane do porcji, w tej samej jednostce bazowej lub przeliczalnej (łyżka 15 ml, łyżeczka 5 ml, szklanka 250 ml; na gramy tylko z gęstością produktu, sztuki tylko z wagą sztuki) i nie poniżej 0; zapisuje, ile zdjęto, a cofnięcie zwraca dokładnie to. Ponowny zapis nie odejmuje drugi raz, a usunięcie zrobionego wpisu nie zwraca zapasu. Błąd `pantry_failed` oznacza zapisany posiłek bez aktualizacji spiżarni (ponowny zapis naprawia).
- Lista zakupów pomija zrobione posiłki i odejmuje zapas per produkt i jednostka bazowa: pozycje `haveQuantity` („masz w domu", „kup X (masz Y)"), stałe zapasy są pomijane. „Przenieś kupione do spiżarni" (`POST /shopping/move-to-pantry`, pole `moved`) dodaje odhaczone pozycje raz. Opis: `docs/pantry.md`.
- Ograniczenia: bez gęstości lub wagi sztuki produktu objętość i sztuki nie pomniejszają zapasu w gramach, brak rezerwacji zapasu między tygodniami, dwie nazwy jednego produktu to dwa wiersze listy, dowolne jednostki nigdy nie są dopasowywane.
- Import: linia `Wartości na porcję` z „(w tym nasycone …)", „z czego" lub „of which" przy tłuszczu nie gubi już wartości tłuszczu (segment jest ucinany zamiast pomijany).

### Wygląd

- Nowa domyślna paleta „Mealplan" (zieleń szałwiowa i ciemna zieleń, jasny i ciemny motyw) oraz logo: napis w nagłówku i na ekranach logowania, konfiguracji i zaproszenia (wariant dobierany do tła), ikona na telefonie i favicon zależny od motywu systemu. Przyciski mają ciemniejszą zieleń (#4F6B3F) niż zieleń marki (#7B9A68), żeby biały tekst spełniał kontrast WCAG AA; zieleń marki jest kolorem akcentu (paski postępu, ikony). Zapisany wybór palety użytkownika nie zmienia się.

### Wartości odżywcze

- Przepis ma wartości na porcję (kcal, białko, węglowodany, tłuszcz) z osobnym źródłem każdej wartości: wpisane w przepisie, wyliczone ze składników przez bazę produktów gospodarstwa albo brak. Wyliczenie oznacza „przybliżone", gdy składnik nie ma produktu lub jego ilości nie da się przeliczyć na gramy.
- Produkty gospodarstwa (`/products`, wartości na 100 g, gęstość, waga sztuki, aliasy). Dane startowe: ok. 197 produktów z USDA FoodData Central SR Legacy (kwiecień 2018, CC0 1.0), generator w `internal/nutrition/seed/gen`; kopiowane do gospodarstwa przy pierwszym użyciu. Znane ograniczenie: brak suszonych przypraw i wody, więc przepisy z nimi są „przybliżone", dopóki ich nie dodasz.
- Konto: włączenie śledzenia, dzienny cel (każda wartość opcjonalna), dziennik jedzenia (produkt i ilość w g lub szt) i podsumowanie dnia z ostrzeżeniami o brakujących danych (`/me/nutrition`, `/me/nutrition/days`, `/me/food-log`).
- Import: opcjonalna linia `Wartości na porcję: …` w tekście i pole `nutrition` w JSON-LD; umiejętność Claude `mealplan-recipe-format` zna nową linię. Opis: `docs/nutrition.md`, `docs/import.md`.

### Notatki do składników

- Składnik przepisu ma opcjonalną notatkę (`note`, do 200 znaków), np. „można zastąpić jogurtem greckim". Jest zapisywana razem z przepisem (migracja `0004`), a import zapisuje ją zamiast odrzucać; żądania bez `note` nadal działają. Długie linie zaczynające się od ilości (11-30 słów) są teraz składnikami, a notatki dłuższe niż 200 znaków są ucinane z ostrzeżeniem.
- Edytor przepisu ma przy każdym składniku pole „Notatka” (do 200 znaków); wartość z importu lub z zapisanego przepisu jest w nim widoczna i zapisuje się razem z przepisem.
- Ekran importu ma kartę „Używasz Claude?” z przyciskiem pobierania umiejętności `mealplan-recipe-format` (`/claude-skill/SKILL.md`, plik kanoniczny `web/public/claude-skill/SKILL.md`).

### Import przepisów

- Import przepisu z linku (`POST /recipes/import/url`) lub wklejonego tekstu (`POST /recipes/import/text`, do 100 KB). Źródła strony: JSON-LD, microdata, a w ostateczności tekst strony (min. 2 składniki i 1 krok, z ostrzeżeniem). Parser linii składnika (ilość, jednostka, nazwa, notatka; `ok`/`guess`/`unparsed`). Import niczego nie zapisuje.
- Podgląd w edytorze przepisu: niepewne wiersze (`guess`, `unparsed`) są podświetlone, linia `unparsed` zachowuje oryginalny tekst jako nazwę, notatka składnika jest zapisywana razem ze składnikiem. Wykrywanie duplikatów (ten sam adres źródła lub tytuł) z wyborem „Zaktualizuj istniejący" albo „Dodaj jako nowy".
- Ochrona SSRF: blokada zakresów prywatnych, loopback, link-local i `100.64.0.0/10`, kontrola w dialerze po rozwiązaniu DNS (także przekierowania i rebinding), porty 80/443, bez proxy z otoczenia, limity 2 MB, 10 s i 5 przekierowań. Limit 10 importów z linku na minutę na użytkownika (`429 rate_limited`). Nowe kody błędów `import_blocked`, `import_unparsable`, `import_failed`, `import_timeout`.
- Nowa zależność: `golang.org/x/net` (parser HTML i dekodowanie kodowań stron). Opis: `docs/import.md`.
- Rozszerzona blokada adresów (NAT64, 6to4, Teredo, `::/96`, `fec0::/10`, `198.18.0.0/15`, `240.0.0.0/4`, `192.0.0.0/24`), limity pracy parsera (linie, składniki, kroki), usuwanie znaków sterujących ze szkicu, ilość po nazwie składnika („czosnek 2 ząbki") i przymiotniki przed jednostką.
- Uwaga: jednostki zapisane w istniejących przepisach przed tą zmianą (np. „łyżki") nie są przepisywane i na liście zakupów nie scalą się z nowymi formami kanonicznymi („łyżka"), dopóki przepis nie zostanie zapisany ponownie.

### Nowy wygląd

- Ekran „Dziś" jako strona startowa: najbliższy niegotowy posiłek dnia, pasek dni tygodnia, lista posiłków z kucharzem i przycisk „Zrobione" (`plan_entry.done`, migracja 0003, pole `done` w API; kopiowanie tygodnia zeruje stan). Siatka tygodnia przeniesiona na `/plan`.
- Szybkie dodawanie posiłku z podpowiedziami przepisów, dniem, posiłkiem i kucharzem.
- Nawigacja: ciemny pasek boczny na komputerze, dolny pasek na telefonie; ustawienia (kolory, motyw, domownicy, wylogowanie) w menu awatara.
- Material 3: duże zaokrąglenia, płaskie powierzchnie z cienką ramką, dolny arkusz zamiast okna dialogowego na telefonie, puste stany z ilustracją, płynne przejścia.
- Palety kolorów (Klasyczny, Śliwka, Ziemia, Granat), domyślnie Ziemia.

### Etap 2: rdzeń

- Przepisy (składniki, kroki, tagi, `sourceUrl` tylko http/https), tygodniowy plan (wpis: przepis albo tekst wolny, slot, porcje, kucharz), kopiowanie tygodnia, lista zakupów generowana z planu z ręcznymi pozycjami, jednostki i normalizacja nazw.
- Zarządzanie członkami: lista, zmiana roli, usuwanie (kasuje sesje członka w gospodarstwie i czyści go jako kucharza); ostatni administrator chroniony (`409 last_admin`). Włączone klucze obce w SQLite.
- UI: widoki przepisów, planu tygodnia, listy zakupów i członków.
- Rozstrzygnięcia: przepis użyty w planie nie da się usunąć (`409 in_use`); kopiowanie tygodnia tylko na pusty tydzień (`409 conflict`); pozycje wygenerowane są tylko do odhaczania, edytować i usuwać można ręczne; regeneracja zachowuje pozycje ręczne oraz `id` i `checked` niezmienionych pozycji (zmiana ilości zeruje odhaczenie); generowanie z zakresem dni zastępuje wygenerowane pozycje całego tygodnia pozycjami z zakresu; tydzień identyfikuje poniedziałek `YYYY-MM-DD`; odejmowanie zapasów podpięte, ale nieaktywne do Etapu 3.

### Etap 1

- Etap 1: konfiguracja, baza z migracjami (SQLite, pod Postgres), logowanie argon2id, sesje, CSRF, limity prób, zaproszenia, API z OpenAPI, powłoka UI Vue + Vuetify, osadzony frontend, Dockerfile, CI.
- Poprawki po przeglądzie końcowym: sprawdzenie konfiguracji przed haszowaniem, ograniczenie współbieżności argon2, odrzucanie zbyt długich loginów, polskie komunikaty błędów i podpowiedź loginu, poprawki dokumentacji (zapraszanie, blokady, README) i CI. Znana, nieużywana luka GO-2026-5932 (`golang.org/x/crypto/openpgp`, brak poprawki, pakiet nie jest importowany).
- Toolchain Go 1.26 i aktualne zależności (m.in. pgx v5.12.0, modernc.org/sqlite v1.61.1, golang.org/x/crypto v0.58.0, golang.org/x/text v0.43.0); `govulncheck` nie zgłasza podatności w używanym kodzie.
