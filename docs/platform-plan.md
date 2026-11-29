# Homie — platforma HomeOps

Homie (dawniej Mealplan) to platforma do zarządzania domem jak projektem: domownik to członek zespołu, obowiązek to zadanie z wykonawcą i terminem, dokument to artefakt projektu, płatność to pozycja budżetu. Wszystko w jednym miejscu, per gospodarstwo. Bezpieczeństwo projektujemy **przed** pierwszą funkcją, bo obok przepisów w tej aplikacji wylądują dokumenty, których nikt obcy nie powinien zobaczyć.

> Dokument zastępuje `mealplan/docs/roadmap.md`. Funkcje jedzeniowe stamtąd (zdjęcia przepisów, dodatki zakupowe, PWA) przechodzą do nowej kolejki jako osobne pozycje — patrz „Stara kolejka jedzeniowa”. Przed budową każdego etapu powstaje krótki projekt szczegółowy do akceptacji, jak asystent produktów w Mealplanie.

## Decyzje (podjęte)

| Temat | Decyzja |
|---|---|
| Nazwa | **Homie — HomeOps platform**. Prefix `homie` wszędzie: binarka (`cmd/homie`), obraz Dockera, zmienne `HOMIE_*`, ciastka, klucze localStorage. |
| Tryb pracy | Najpierw `selfhost` (Tailscale, SQLite/Postgres), ale wygląd i mechanika jak aplikacja hostowana: shell z modułami, pulpit, spójny design. Tryb `hosted` to zaplanowany etap 6. |
| Szyfrowanie | Klucz serwera + AES-256-GCM (envelope: KEK na starcie serwera, DEK per gospodarstwo). Zero-knowledge nie dziś, ale warstwa kryptograficzna zaprojektowana tak, by dało się do niego przejść. |
| Pierwszy moduł | **Dokumenty (Sejf)** — najbardziej wrażliwe dane, więc od razu weryfikują fundamenty z etapu 1. |
| Android | Strona web/PWA najpierw; natywna aplikacja powstanie po ustabilizowaniu platformy. `mealplan-android` zostaje przy funkcjach jedzeniowych, rebranding na końcu. |
| Istniejące dane | Wszystkie dane Mealplana zostają bezstratnie: te same tabele, migracje tylko dodają nowe. |

## Status realizacji (aktualizacja: 2026-11-29)

| Etap | Stan |
|---|---|
| 0 — Rebrand Homie + shell nawigacji | ✅ `e21d286` |
| 1 — Fundamenty bezpieczeństwa (vault KEK/DEK, sekrety enc:v2, backup/restore, threat model, rotacja) | ✅ `5b4efe1` |
| 2 — Dokumenty (Sejf) | ✅ backend `912eeb4` + frontend `0636292` |
| 3 — Zadania | ✅ backend `ca27564` + frontend (w `c015602`) |
| 4 — Płatności | ✅ backend `436a079` + frontend (w `c015602`); JSON ujednolicony do camelCase `d3fb7bf` |
| 5 — Pulpit + kalendarz + przypomnienia | ✅ pulpit `81a3008`; kanał iCal `f8b9bfc`; przypomnienia backend `ec4ad81`; frontend kalendarza/iCal/przypomnień + service worker `4e8f157` |
| Sprzęty (moduł dodany 29.11.2026, decyzja użytkownika) | ✅ backend `33e2a1a`/merge `65b49a0` + frontend `844fb2e`; smoke test na żywo: telewizor kupiony 2026-12-20 + gwarancja 36 mies. → `warrantyUntil 2029-12-20` status `active`; gwarancja w oknie trafia do kanału iCal i filtra pulpitu |
| Wdrożenie produkcyjne (serwer silly, 29.11.2026) | ✅ **homie.hidden-dev.win** przez Caddy (stary `mealplan.hidden-dev.win` → 301); kontener `homie:latest`, dane w `mealplan-data`, klucz master w `~/homie/homie.env` (0600, poza wolumenem). **Backupy**: codziennie 03:17 przez cron (kontener jednorazowy, wolumen montowany `:ro`) + rotacja 30 dni + chmod do ściągania; **procedura odtwarzania zweryfikowana na żywo** (backup produkcyjny → restore z kontrolą integralności). Rollback po testach użytkownika: kontener `mealplan-old` i stary obraz usunięte; ostatecznym rollbackiem danych pozostaje `~/homie/mealplan-data-pre-homie.tgz` i dzienne archiwa. |
| 6 — Tryb hosted | 🎯 decyzja użytkownika (29.11.2026): **hosted publiczny dla każdego**, ekspozycja najpierw przez Tailscale Funnel na silly, docelowo migracja na VPS (poza mieszkanie). Projekt warstwowy 6.0–6.2 poniżej. |

## Tryb hosted — projekt warstwowy (29.11.2026, decyzja: publiczny)

Fundamenty gotowe od budowy: izolacja `household_id` z testami między-gospodarstwami w każdym module, migracje przenośne SQLite/Postgres (PG w CI), vault KEK/DEK ze szwem pod zero-knowledge, `HOMIE_TRUSTED_PROXIES` spięte, audyt i limity. Realne gapy i kolejność:

- **6.0 Fundamenty (bez publicznej ekspozycji)** — rejestracja gospodarstw (`POST /auth/register`: nowe gospodarstwo + admin; open albo za linkiem instancji — zależnie od SMTP), samodzielna zmiana hasła, **reset przez e-mail (SMTP w env; fallback CLI operatora)**, quota per gospodarstwo (dysk na pliki Sejfu), `homie ops`/`homie users` CLI operatora, audyt parsowania XFF, nonce w CSP, samodzielne usuwanie konta (podstawa GDPR).
- **6.1 Funnel na silly** — publiczny URL przez Tailscale Funnel (TLS od TS), monitoring, ToS/polityka prywatności w repo, decyzja open-vs-zaproszenia po pierwszych użytkownikach.
- **6.2 VPS** — `docker compose` hosted w repo (homie + postgres + caddy), migracja danych przez `homie backup`/`restore` (archiwum już end-to-end szyfrowane — przenośne każdym kanałem; klucz master osobno przez menedżer haseł), flip DNS w Cloudflare, funnel off, sprzątnięcie rollbacków na silly.

**Decyzje otwarte na 6.0:** szyfrowanie operator-readable (serwerowy KEK, uczciwie opisane w polityce — jak większość SaaS) vs zero-knowledge opt-in (szew gotowy, ale support/utrata hasła = utrata danych) — rekomendacja: operator-readable na start, zero-knowledge jako opcja osobno; SMTP: zewnętrzna skrzynka vs serwis transakcyjny; switch SQLite→PG: przy 6.2 czy później.

Smoke test całej platformy na żywo (2026-11-29): świeża baza z migracjami 0001–0016, awaryjna generacja `homie.key` z ostrzeżeniem w logu, setup admina, zadanie cykliczne (next instance po `done`), płatność cykliczna (`paid` → następna instancja), upload i pobranie dokumentu (re-enkodowanie PNG, attachment, no-store), rotacja tokenu i kanał iCal (escapowanie RFC 5545, zły token → 404), SPA z osadzonego frontendu + pełne nagłówki CSP, `homie backup` przy działającym serwerze i `homie restore` z weryfikacją integralności.

## Moduły

```mermaid
flowchart TD
    PULPIT[Pulpit „Dziś”] --> J[Jedzenie — dotychczasowy Mealplan]
    PULPIT --> D[Dokumenty — Sejf]
    PULPIT --> Z[Zadania i obowiązki]
    PULPIT --> F[Płatności]
    KAL[Kalendarz i przypomnienia] --> J
    KAL --> D
    KAL --> Z
    KAL --> F
    J & D & Z & F --> DB[(Baza + szyfrowane pliki w /data)]
    LUD[Domownicy i ustawienia] --> DB
    ADM[Administracja: audyt, backup, sekrety] --> DB
```

### Pulpit („Dziś”)

Strona główna: posiłki dnia, zadania na dziś i ten tydzień per osoba, płatności do uregulowania, kończące się terminy (gwarancje, ubezpieczenia, przeglądy, ważność dokumentów). Jedno miejsce, które rano mówi, co dziś trzeba ogarnąć. Powstaje w etapie 5, gdy będzie już co agregować.

### Jedzenie

Cały dzisiejszy Mealplan bez zmian funkcjonalnych: przepisy (import, asystent), plan tygodnia, lista zakupów, spiżarnia, meal prep, wartości odżywcze. Tylko rebranding i nowy shell nawigacji.

### Dokumenty (Sejf)

Centralne repozytorium dokumentów domowych — powód zmiany kursu, dlatego budowane pierwsze.

- **Plik + metadane**: tytuł, kategoria (tożsamość/urzędy, nieruchomość, pojazdy, ubezpieczenia, gwarancje + paragony, zdrowie, umowy, inne), tagi, wystawca, numer, data wystawienia, okres ważności, notatka.
- **Uprawnienia**: dokument/kategoria może być widoczna tylko dla administratora (domyślnie wszystko dla domowników, wrażliwe oznaczane).
- **Audyt dostępu**: kto, kiedy, co otworzył i pobrał — oprócz istniejącego audytu zdarzeń konta.
- **Ważności**: przypomnienie X dni przed końcem; z przypomnienia jeden klik tworzy zadanie w module Zadania.
- **Wgranie**: drag & drop i aparat na telefonie; typy PDF/JPEG/PNG, limit rozmiaru (np. 25 MB), weryfikacja typu po zawartości (MIME sniff), usuwanie metadanych (EXIF, w tym GPS).
- **Szukanie**: po tytule, metadanych i tagach; treść plików (OCR) świadomie później.

### Płatności

Domowy przepływ pieniędzy, ręcznie wpisywany — bez integracji z bankiem na start.

- **Cykliczne**: czynsz, media, abonamenty — harmonogram (np. „co miesiąc 10.”), automatyczne pojawianie się następnej pozycji.
- **Jednorazowe**: wydatki i wpływy („to przyszło”) z kategorią.
- **Status**: zapłacone / do zapłacenia, kiedy i kto zapłacił.
- **Podsumowanie miesiąca**: bilans (wpływy minus wydatki) i rozbicie po kategoriach — „obliczanie rzeczy”, o które chodzi.
- **Ekran „Nadchodzące”**: co trzeba zapłacić w tym tygodniu/miesiącu, zasila pulpit.

### Sprzęty (inwentarz domu)

Ewidencja sprzętów z automatycznym pilnowaniem gwarancji — decyzja z 29.11.2026 (pełne integracje od startu, link do paragonu z Sejfu, nazwa „Sprzęty”).

- **Rekord**: nazwa („Telewizor Samsung 55”), kategoria (elektronika, AGD, meble, ogród, pojazd, hobby, inne), data zakupu, cena (grosze, opcjonalna), numer seryjny, pokój, notatki, **paragon/gwarancja z modułu Dokumenty**.
- **Gwarancja**: podawana „na 3 lata” (miesiące) albo do konkretnej daty — serwer liczy koniec z przycinaniem końca miesiąca i wystawia status: `na gwarancji` / `kończy się` (≤30 dni) / `po gwarancji`.
- **Integracje**: karta na pulpicie „Dziś” (kończące się gwarancje), pozycje w kalendarzu w aplikacji, zdarzenia w kanale iCal („Gwarancja wygasa: …”), wiersz w porannym przeglądzie PWA.
- **Na później**: przeglądy/serwisy cykliczne (auto, bojler) — przez zadania cykliczne, przycisk „utwórz zadanie przeglądu” przy sprzęcie.

### Zadania i obowiązki

Projektowe zarządzanie pracą domową.

- **Zadanie**: tytuł, opis, wyznaczony wykonawca, termin, priorytet, kategoria (porządki, papierologia, konserwacja, zakupy, inne), status.
- **Cykliczność**: proste wzorce (co X dni/tygodni/miesięcy) dla obowiązków stałych — śmieci w poniedziałek, odkurzanie co tydzień.
- **Widok „kto ma na głowie”**: zadania per osoba; historia wykonania (kto, kiedy skończył).
- **Integracje**: zadania mogą powstawać z innych modułów — koniec ważności dokumentu, niski stan w spiżarni, przegląd sprzętu.

### Kalendarz i przypomnienia

Jeden wspólny widok wszystkiego, co ma datę: posiłki (kto gotuje), terminy płatności, deadline'y zadań, ważności dokumentów. Eksport iCal do subskrypcji w Google/Apple Calendar; przypomienia PWA (ikona na ekranie telefonu, powiadomienia).

### Domownicy i ustawienia

Istniejące fundamenty: konta, zaproszenia (72 h), role admin/member, izolacja gospodarstw, ustawienia, języki PL/EN. Do decyzji: rola z ograniczonym dostępem (dziecko bez wstępu do dokumentów wrażliwych) i książka użytecznych kontaktów (hydraulik, lekarz).

### Administracja

Dla administratora: dziennik audytu (rozszerzony o dostęp do dokumentów), szyfrowane kopie zapasowe z procedurą odtwarzania, sekrety (klucz OpenRouter przestaje być jawnym tekstem), ustawienia gospodarstwa.

## Secure by Design

### Model zagrożeń (skrót; pełny w `docs/threat-model.md`, etap 1)

| Atakujący | Co próbuje | Obrona |
|---|---|---|
| Ktoś z dumpem bazy | odczytać pliki i sekrety | treść szyfrowana DEK-iem, którego w bazie nie ma; KEK poza bazą |
| Złodziej kopii zapasowej | to samo + historia | kopie szyfrowane, klucz trzymany **osobno** od kopii |
| Exploit aplikacji (XSS, wstrzyknięcie) | przejąć sesję i dane | CSP, CSRF, zapytania parametryzowane, izolacja gospodarstw, audyt |
| Domownik bez uprawnień | otworzyć dokument wrażliwy | uprawnienia per dokument/kategoria + audyt dostępu |
| Operator hostingu (tryb `hosted`) | odczytać dane w spoczynku | szyfrowanie w spoczynku już teraz; zero-knowledge jako możliwy przyszły tryb dzięki wstawce KEK |

### Co przenosimy (działa dziś)

argon2id; sesje (token 256 bit, hash w bazie, wygasanie); CSRF double-submit; ciastka HttpOnly/Secure/SameSite; CSP i nagłówki; limiter logowania; jednorazowe zaproszenia hashowane w bazie; izolacja gospodarstw z testami międzydomowymi; guard SSRF przy imporcie; tabela `audit_event`; walidacja wejścia; blokada ostatniego administratora.

### Co dobudowujemy

1. **Warstwa kryptograficzna** (`internal/vault`): AES-256-GCM, KEK + DEK per gospodarstwo, rotacja kluczy.
2. **Sejf plików**: szyfrowane pliki w `/data` obok bazy, w bazie tylko metadane; MIME sniff, limity, stripping EXIF.
3. **Sekrety w bazie**: klucz OpenRouter szyfrowany DEK-iem, migracja z jawnego tekstu.
4. **Uprawnienia dokumentów** per rola/kategoria + audyt `document_opened` / `document_downloaded`.
5. **Kopie zapasowe**: `homie backup` → szyfrowane archiwum (baza + pliki) + testowana procedura odtwarzania.
6. **Porządki z „znanych ograniczeń”** (`security.md`): nonce dla stylów zamiast `unsafe-inline` w CSP.
7. **Wzorce hosted od początku** (dziś odłożone do etapu 5 starej roadmapy): limiter w bazie, zaufane proxy i `X-Forwarded-For` — potrzebne dopiero przy wielu instancjach, ale projektowane świadomie.

### Sejf: projekt kryptografii (etap 1)

- **KEK** (klucz szyfrujący klucze): zmienna `HOMIE_MASTER_KEY` (base64, 32 bajty) albo `HOMIE_MASTER_KEY_FILE`; trzymany poza bazą i poza kopiami zapasowymi. Gdy brak: pierwsze uruchomienie generuje `/data/homie.key` (uprawnienia 0600) z wyraźnym ostrzeżeniem w dokumentacji i w aplikacji, że wzmocnienie = przenieść klucz poza wolumen danych.
- **DEK**: losowy klucz per gospodarstwo, zawinięty (zaszyfrowany) KEK-iem, trzymany w bazie. Szyfruje pliki dokumentów i sekrety.
- **Rotacja**: nowy DEK = rewrap; nowy KEK = rewrap wszystkich DEK — bez dotykania terabajtów plików.
- **Ścieżka do zero-knowledge**: KEK wyliczany z hasła admina zamiast ze zmiennej środowiskowej; dzięki wstawce KEK/DEK to zmiana jednego punktu, nie przeprojektowanie.
- Pliki: zaszyfrowana treść + IV + tag AES-GCM; nazwa oryginalna tylko w metadanych, na dysku identyfikator.

## Architektura

Bez rewolucji — dobudowujemy na sprawdzonych fundamentach:

- jeden binarny Go z osadzonym frontendem Vue 3 (Vuetify, Pinia), SQLite (selfhost) albo Postgres, migracje przenośne na oba;
- pakiety domenowe nieznają HTTP (`httpapi` nie zna SQL) — nowe domeny `documents`, `finance`, `tasks` idą tym samym wzorcem co `recipe`, `plan`, `pantry`;
- pliki w wolumenie `/data` obok bazy, więc jedna kopia zapasowa obejmuje wszystko;
- shell aplikacji: boczna nawigacja modułów, pulpit jako strona główna, spójny design system — to daje „look” aplikacji hostowanej;
- i18n PL/EN dalej, wszystkie nowe teksty przez `t` w słownikach.

## Etapy

Wielkości jak w starej roadmapie: **S** wieczór, **M** kilka dni, **L** tydzień lub więcej.

| # | Etap | Wielkość |
|---|---|---|
| 0 | Rebrand Homie + shell aplikacji | M |
| 1 | Fundamenty bezpieczeństwa (threat model, `vault`, sekrety, backup, audyt) | M |
| 2 | Dokumenty (Sejf) | L |
| 3 | Zadania i obowiązki | M |
| 4 | Płatności | M |
| 5 | Pulpit + kalendarz + przypomnienia (PWA, iCal) | M–L |
| 6 | Tryb `hosted` | L |

### Etap 0 — Rebrand i shell (M)

**Co budujemy:**

- nazwa i szata: logo/kolory Homie, binarka `cmd/homie`, obraz `homie`, zmienne `HOMIE_*` (czysta zamiana, bez warstwy kompatybilności — nasze wdrożenia liczymy na palcach jednej ręki), ciastko `homie_csrf`, klucz `homie.locale`;
- shell nawigacji: boczny pasek z modułami (Dziś, Jedzenie, Dokumenty, Zadania, Płatności, Kalendarz, Ludzie, Ustawienia); nieistniejące jeszcze moduły ukryte albo oznaczone „wkrótce” — do decyzji;
- pulpit jako strona główna z tego, co już jest (na razie jedzenie), z miejscem na karty nowych modułów;
- README i wierzchnie strony dokumentacji przebrandingowane; porządki w głębokich dokumentach przy okazji każdego etapu.

**Do decyzji przy tym etapie:** czy zmieniamy ścieżkę modułu Go i importy (mechaniczne, ale dotyka wszystkich plików) i nazwę katalogu repo — teraz czy gdy platforma osiądzie.

### Etap 1 — Fundamenty bezpieczeństwa (M)

**Co budujemy:** `docs/threat-model.md` (pełna wersja tabeli wyżej); pakiet `internal/vault` (KEK/DEK, AES-256-GCM, rotacja) z testami pełnej rundy, złego klucza i rotacji; konfiguracja `HOMIE_MASTER_KEY` z generowaniem awaryjnym; migracja klucza OpenRouter do szyfrowania; komenda `homie backup` (szyfrowane archiwum baza + pliki) i `homie restore` z procedurą opisaną krok po kroku; typy audytu: `secret_changed`, `backup_created`, `document_opened`, `document_downloaded`; nonce dla stylów w CSP.

**Poza zakresem:** zero-knowledge (projektujemy pod niego, robimy później).

### Etap 2 — Dokumenty (L)

**Co budujemy:** upload z drag & drop i aparatu (PDF/JPEG/PNG, limit ~25 MB, MIME sniff, stripping EXIF); kategorie, tagi, metadane z okresem ważności; wyszukiwarka po metadanych; uprawnienia per dokument/kategoria (wrażliwe = tylko admin); audyt dostępu; przypomnienia o końcu ważności na pulpicie z przyciskiem „Utwórz zadanie”; listwa miniatur dla obrazków (PDF pokazuje ikonę).

**Poza zakresem:** OCR treści, kopie zapasowe per dokument, podpisywanie.

### Etap 3 — Zadania (M)

**Co budujemy:** CRUD zadań (tytuł, opis, wykonawca, termin, priorytet, kategoria, status); wzorce cykliczne (co X dni/tygodni/miesięcy) i generowanie następnej instancji po skończeniu; widok per osoba i historia wykonania; „Utwórz zadanie” z terminu dokumentu; opcjonalnie niski stan spiżarni jako źródło zadania.

### Etap 4 — Płatności (M)

**Co budujemy:** cykliczne (harmonogram co miesiąc/rok z dniem terminu, następna pozycja po odhaczeniu) i jednorazowe (wydatek/wpływ, kategoria); statusy i „kto zapłacił”; ekran „Nadchodzące”; podsumowanie miesiąca (bilans + kategorie).

**Poza zakresem:** integracja z bankiem, rozliczenia między domownikami.

### Etap 5 — Pulpit, kalendarz, przypomnienia (M–L)

**Co budujemy:** pulpit agregujący wszystkie moduły; wspólny kalendarz (posiłki, płatności, deadline'y zadań, ważności dokumentów); prywatny kanał iCal per gospodarstwo; PWA (ikona na ekranie, offline dla listy zakupów, powiadomienia).

### Etap 6 — Tryb `hosted` (L)

**Co budujemy:** samodzielna rejestracja gospodarstw; zaufane proxy i `X-Forwarded-For`; limiter w bazie; przegląd hardeningu pod wielu nieznajomych użytkowników; decyzja o wysyłce maili (dziś zaproszenia kopiują link, co może zostać).

## Stara kolejka jedzeniowa

- **Zdjęcia przepisów** (dawny punkt 3): po etapie 2 — korzystają z tej samej infrastruktury plików co Dokumenty (upload, MIME sniff, EXIF, miniatury).
- **Dodatki zakupowe** (dawny punkt 7): bez zmian, dowolny moment — małe i niezależne.
- **PWA i przypomnienia** (dawny punkt 8): etap 5, ale zyskują wartość, bo przypominają już nie tylko o jedzeniu.
- **Vuetify 4 i porządki techniczne** (dawny punkt 9): w tle, przy okazji etapów.

## Otwarte decyzje

- ~~Ewidencja sprzętów z terminami serwisów: metadane dokumentu + zadania wystarczą, czy osobny moduł?~~ **Rozstrzygnięte 29.11.2026**: osobny moduł **Sprzęty** (pełne integracje, link do paragonu, gwarancje liczonymi automatycznie) — sekcja „Sprzęty” wyżej; serwisy cykliczne później przez zadania.

- Rola z ograniczonym dostępem (dziecko): co widzi z dokumentów, płatności i zadań? Decyzja najpóźniej przy etapie 2 (uprawnienia dokumentów).
- Książka użytecznych kontaktów: osobny mały moduł czy notatki w dokumentach?
- Ewidencja sprzętów z terminami serwisów (auto, bojler, kominy): metadane dokumentu + zadania cykliczne wystarczą, czy osobny moduł „Zasoby”?
- Kolejność wewnątrz etapu 0: branding wizualny czy najpierw shell nawigacji?
