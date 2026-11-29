# Model zagrożeń

Jak myślimy o bezpieczeństwie Homie: kto mógłby zaatakować, po co, i która warstwa go zatrzymuje — razem ze świadomymi ograniczeniami. Dokument pisany dla Etapu 1 (fundamenty bezpieczeństwa), aktualizowany przy kolejnych etapach. Szczegóły mechanizmów: [Bezpieczeństwo](security.md); konfiguracja: [Tryby i konfiguracja](modes.md).

## Kto atakuje i co go zatrzymuje

Każdy scenariusz to kroki, które atakujący musi wykonać, i warstwa, która mu to blokuje (albo wyraźne zastrzeżenie, że nie blokuje).

### 1. Ktoś z dostępem do pliku bazy (dump bazy)

Scenariusz krok po kroku:

1. Atakujący kradnie plik `mealplan.db` (np. z kopii na laptopie, z wolumenu Dockera, przez błąd uprawnień).
2. Otwiera bazę i czyta tabele.
3. Próbuje odszyfrować sekrety i pliki.

Co go zatrzymuje:

- **Sekret OpenRouter** leży jako `enc:v2:` — zaszyfrowany DEK-iem gospodarstwa, a DEK w bazie jest wyłącznie zawinięty KEK-iem (`household_key`). W bazie nie ma klucza, który odszyfrowuje jej własne dane.
- **KEK** (`homie.key` albo `HOMIE_MASTER_KEY`) leży poza bazą — dump bazy sam nic nie daje. Dlatego plik klucza trzymaj na innym wolumenie/kopii niż baza: jeżeli obie rzeczy ukradnie ten sam człowiek, ta warstwa znika.
- **Hasła** są w argon2id — odczyt hashy nie daje haseł, tylko wolne kandydatury do sprawdzania.
- **Sesje** są w bazie zhashowane (SHA-256) — kradzież bazy nie daje gotowych ciastek.
- **Pliki dokumentów** (Etap 2, zrealizowane) są zaszyfrowane DEK-iem gospodarstwa (AES-256-GCM) i leżą pod katalogiem plików (`files/documents/`, uprawnienia 0600); w bazie tylko metadane, a oryginalna nazwa pliku nigdy nie ląduje na dysku.
Co go NIE zatrzymuje: metadane (nazwy przepisów, produktów, plan) są jawnym tekstem — liczymy z tym świadomie; pełne zaszyfrowanie każdego pola uniemożliwiłoby wyszukiwanie.

### 2. Złodziej kopii zapasowej

Scenariusz:

1. Atakujący kradnie plik `kopia.homiebak` (z dysku, z chmury, z nośnika).
2. Próbuje rozpakować i odczytać dane.

Co go zatrzymuje:

- **Archiwum jest szyfrowane AES-256-GCM** kluczem z HKDF wywiedzionym z KEK-a (`homie-backup-v1`), nie samym KEK-iem — wyciek klucza kopii nie ujawnia KEK-a (separacja domen).
- **Klucz kopii trzymaj osobno od kopii**: kopia na dysk zewnętrzny, klucz w menedżerze haseł. Kradzież samego pliku `.homiebak` nic nie daje; kradzież pliku i klucza — daje wszystko.
- Integralność: zmiana choć bajtu archiwum przerywa odtwarzanie (tag GCM i SHA-256 nagłówka), więc nie da się podmienić treści w kopii.

### 3. Exploit aplikacji (XSS, wstrzyknięcie, błąd logiki)

Scenariusz:

1. Atakujący wpuszcza złośliwy skrypt albo żądanie przez formularz/import/API.
2. Próbuje odczytać dane obcego gospodarstwa albo przejąć sesję.

Co go zatrzymuje (warstwy po kolei):

- **CSP**: `script-src 'self'` — skrypty obcego pochodzenia nie ładują się; `frame-ancestors 'none'`, `base-uri 'self'`, `form-action 'self'`.
- **CSRF double-submit**: ciastko `homie_csrf` + nagłówek `X-CSRF-Token` zgodne z sesją; trasy publiczne przyjmują wyłącznie JSON.
- **Walidacja wejścia**: limity długości, wzorce (np. model asystenta), kontrola typów; import z linku ma guard SSRF (blokada adresów prywatnych w dialerze, po DNS i przekierowaniach) — serwer nie zostanie użyty do skanowania sieci.
- **Izolacja gospodarstw**: każde zapytanie niesie `household_id` z sesji; obcy zasób to `404`, testowane między dwoma gospodarstwami.
- **Zapytania parametryzowane** (Rebind dla Postgresa) — bez składania SQL z danych wejściowych.
- **Audyt**: zdarzenia logowania, zmian ról, sekretów (`secret_changed`) i operacji serwerowych (`key_rotated`, `backup_created`) — ślad dla administracji.

Co ogranicza: styl `style-src` dopuszcza `'unsafe-inline'` (Vuetify wstrzykuje arkusz motywu w czasie działania) — patrz „Świadome ograniczenia".

### 4. Domownik bez uprawnień

Scenariusz:

1. Zalogowany członek gospodarstwa z rolą `member` próbuje dostać się do funkcji administratora albo danych wrażliwych.
2. Ewentualnie: próbuje eskalować rolę.

Co go zatrzymuje:

- **Role admin/member** na endpointach (zmiana ustawień, sekretów, ról: tylko admin, `403`).
- **Blokada ostatniego administratora** w transakcji — degradacja ostatniego admina się nie powiedzie.
- **Audyt zmian ról i usunięć** (`role_changed`, `member_removed`).
- **Dokumenty (Sejf, Etap 2)**: dokument oznaczony `sensitive` widzi i może go usunąć wyłącznie administrator — dla członka zachowuje się jak nieistniejący (`404`, nie `403`, żeby nie potwierdzać jego istnienia; tak samo na liście i przy pobieraniu pliku). Oznaczenie dokumentu jako wrażliwego (`sensitive`) jest zmianą zarezerwowaną dla administratora: członek dostaje `403`. Zdarzenia `document_opened` i `document_downloaded` zapisują, kto i kiedy otworzył szczegóły albo pobrał plik — ślad dostępu do wrażliwych danych jest w dzienniku audytu, także dla dostępów administratora.

### 5. Operator hostingu (przyszły tryb `hosted`)

Scenariusz (tryb `hosted`, Etap 6 — dziś nie występuje):

1. Operator platformy ma dostęp do serwera, bazy i procesu.
2. Próbuje odczytać dane użytkowników w spoczynku.

Co go zatrzymuje już teraz:

- **Szyfrowanie w spoczynku** (KEK + DEK): baza i pliki bez klucza są nieczytelne. Operator z dostępem do zmiennych środowiskowych procesu i tak widzi KEK — dlatego projektowana jest ścieżka do zero-knowledge (niżej).
- **Limiter i zaufane proxy** są projektowane pod wiele instancji (dziś: limiter w pamięci procesu, `HOMIE_TRUSTED_PROXIES` pod `X-Forwarded-For`).
- **Quota plików Sejfu (`HOMIE_FILES_QUOTA_BYTES`)** ogranicza nadużycie przestrzeni dyskowej na publicznej instancji: kontrola sumy rozmiarów dokumentów gospodarstwa zachodzi przed zapisem szyfrogramu na dysk (`413 quota_exceeded` + zdarzenie audytu `quota_exceeded`), a usunięcie dokumentu zwalnia miejsce.
- **Samodzielne usuwanie konta (`DELETE /api/v1/auth/account`)** zamyka podstawę RODO/GDPR: po weryfikacji hasła (i z zachowaniem blokady ostatniego administratora) trwale usuwa `app_user`, sesje oraz powiązania osobowe, zapisując zdarzenie `account_deleted`.

Co go NIE zatrzymuje: operator widzi pamięć procesu (sekrety używane na żądanie, np. klucz OpenRouter wysyłany do API) i KEK, jeśli sam dostarcza środowisko uruchomieniowe. Pełne zero-knowledge to odrębny tryb, nie konfiguracja.

### 6. Posiadacz tokenu kanału iCal

Scenariusz:

1. Adres URL kanału (`/api/v1/calendar/<token>.ics`) wycieka z historii przeglądarki, logów zewnętrznego kalendarza albo udostępnionego linku.
2. Osoba postronna próbuje odczytać dane gospodarstwa albo odgadnąć token innego gospodarstwa.

Co go zatrzymuje:

- **256-bitowa entropia i SHA-256 w bazie**: token ma 32 bajty losowe (`base64url`), w bazie leży wyłącznie hash SHA-256 — odgadnięcie jest nieopłacalne, a dump bazy nie ujawnia działających linków.
- **Brak danych wrażliwych**: kanał zawiera wyłącznie plan posiłków, otwarte zadania, oczekujące płatności, **niewrażliwe** terminy ważności dokumentów (`sensitive = 0`) oraz terminy gwarancji sprzętów (sprzęty nie mają flagi wrażliwej) w oknie od −14 do +120 dni. Dokumenty wrażliwe i treść plików nigdy nie trafiają do kanału.
- **Odpowiedź `404` zamiast `401`**: błędny, cofnięty lub zrotowany token zwraca `404` (nie zdradza, czy trasa lub gospodarstwo istnieje).
- **Natychmiastowe cofnięcie i rotacja**: administrator może w każdej chwili zrotować (`POST /api/v1/household/calendar-token`, nadpisuje stary hash) lub cofnąć token (`DELETE /api/v1/household/calendar-token`), co natychmiast odcina dostęp; operacje trafiają do audytu (`calendar_token_rotated`, `calendar_token_revoked`).

Co go NIE zatrzymuje: każdy posiadacz aktywnego linku widzi nie-wrażliwe pozycje kalendarza gospodarstwa (bez logowania — tego wymagają zewnętrzne klienty iCal). Link należy traktować jak hasło.

### 7. Serwis Web Push (dostawca powiadomień przeglądarki) i wyciek bazy kluczy VAPID

Scenariusz:

1. Zewnętrzny serwis push (Google FCM, Apple APNs, Mozilla autopush) pośredniczy w dostarczeniu powiadomienia na urządzenie użytkownika.
2. Ewentualnie: atakujący uzyskuje dostęp do tabeli `push_keys` w bazie danych.

Co go zatrzymuje:

- **Szyfrowanie end-to-end treści (RFC 8291)**: payload powiadomienia jest szyfrowany przez Homie algorytmem `aes128gcm` kluczem publicznym urządzenia (`p256dh`) i sekretem `auth` wynegocjowanymi przez przeglądarkę. Serwis push widzi wyłącznie zaszyfrowany szyfrogram oraz adres endpointu — nie ma dostępu do treści przeglądu dnia.
- **Brak dokumentów wrażliwych**: do przeglądu dnia trafiają wyłącznie niewrażliwe dokumenty (`sensitive = 0`), analogicznie do kanału iCal. Sprzęty to dane gospodarstwa bez flagi wrażliwej; opcjonalny link `receiptDocumentId` do paragonu nie omija uprawnień modułu Dokumenty (członek nie podepnie dokumentu `sensitive` — `403`, a samo pobranie paragonu dalej przechodzi przez kontrolę dostępu Dokumentów).
- **Charakter klucza VAPID (RFC 8292)**: klucz prywatny VAPID w tabeli `push_keys` leży w bazie jawnie, ponieważ jest to wyłącznie klucz tożsamości i uwierzytelniania nadawcy (podpis JWT ES256), a nie klucz szyfrujący dane. Jego wyciek pozwala podszyć się pod serwer przy wysyłce powiadomień na znane subskrypcje, ale **nie pozwala odszyfrować** żadnych danych użytkowników ani historycznych powiadomień. Rotacja pary kluczy VAPID unieważnia dotychczasowe subskrypcje (urządzenia muszą odnowić subskrypcję).

### 8. Rejestrator z otwartego internetu (tryb `hosted`, rejestracja `open`)

Scenariusz:

1. Bot lub atakujący z otwartego internetu masowo wysyła żądania `POST /api/v1/auth/register` lub `POST /api/v1/auth/forgot`, próbując zaśmiecić bazę oczekującymi rejestracjami, wykryć istniejące konta albo wysyłać spam przez serwer SMTP.

Co go zatrzymuje:

- **SMTP jako warunek trybu `open`**: bez skonfigurowanego `HOMIE_SMTP_HOST` i `HOMIE_SMTP_FROM` rejestracja `open` i reset hasła zwracają `409 email_unavailable`.
- **Rate limity per IP** (zaufane proxy przez `HOMIE_TRUSTED_PROXIES`, parsowanie `X-Forwarded-For` od prawej): `register` 10/min, `forgot` 5/min, `verify`/`reset` 20/min.
- **Anty-enumeracja**: `register` i `forgot` zawsze zwracają `202`; przy duplikacie w `pending_registration` drugi e-mail jest po cichu tłumiony, a przy istniejącym koncie w `app_user` wysyłany jest wyłącznie alert do właściciela konta.
- **Izolacja tabeli i automatyczny purge**: niezweryfikowane rejestracje trafiają do `pending_registration` (nie tworzą wierszy w `app_user` ani `household`), a pętla `PurgeExpired` co godzinę usuwa przeterminowane wiersze `pending_registration` (TTL 24 h) oraz zużyte/wygasłe tokeny `password_reset` (TTL 1 h).

## Inwentarz mechanizmów (stan na Etap 1)

| Mechanizm | Gdzie | Nota |
|---|---|---|
| argon2id (m=64 MiB, t=3, p=2) | hasła | limity długości przed hashowaniem, semafor współbieżności |
| Sesje | token 256 bit, hash w bazie | wygasanie bezczynności + limit bezwzględny, purge co godzinę |
| CSRF | double-submit (`homie_csrf` + `X-CSRF-Token`) | porównania w stałym czasie |
| Ciastka | `HttpOnly`, `Secure`, `SameSite=Lax` | `Secure` konfigurowalne do testów lokalnych |
| CSP i nagłówki | `middleware.go` | `script-src 'self'`, nosniff, no-referrer, DENY, HSTS |
| Izolacja gospodarstw | wszystkie zapytania z `household_id` | testy międzydomowe, obcy zasób `404` |
| Guard SSRF | import z linku | kontrola w dialerze (po DNS, przekierowania), lista zakresów |
| Limiter | logowanie i import/model | w pamięci procesu; `429 rate_limited` |
| Zaufane proxy | `HOMIE_TRUSTED_PROXIES` | parsowane do prefiksów; dojdzie pełne `X-Forwarded-For` (Etap 5) |
| Zaproszenia | jednorazowe, 72 h | token hashowany, zużycie atomowe |
| Blokada ostatniego admina | transakcja | `409 last_admin` |
| **Sejf (enc:v2/KEK/DEK)** | `internal/vault`, tabela `household_key` | AES-256-GCM; KEK poza bazą; rotacja rewrapem |
| **Pliki dokumentów (Etap 2)** | `internal/documents`, `FilesDir/documents/` | szyfrogram DEK-iem gospodarstwa (0600), MIME sniff po treści, EXIF/GPS strip dla obrazów, pobieranie jako załącznik, metadane PDF zostają (niżej) |
| **Kopie zapasowe** | `homie backup` / `homie restore` | szyfrowane archiwum baza+pliki, klucz z HKDF |
| Audyt | tabela `audit_event` | zdarzenia konta + `secret_changed`, `key_rotated`, `backup_created`, `backup_failed`, `document_opened`, `document_downloaded` (Etapy 1–2) |

## Świadome ograniczenia

- **Klucz serwera to nie zero-knowledge.** Serwer musi odszyfrowywać dane (wysyła klucz OpenRouter dalej, będzie odszyfrowywał dokumenty), więc posiadacz KEK-a czyta sekrety. Ścieżka przejścia jest zaprojektowana: KEK może pochodzić z hasła administratora zamiast ze zmiennej środowiskowej — dzięki rozdzieleniu KEK/DEK to zmiana jednego punktu (skąd przychodzi KEK), nie przeprojektowanie. Pełne zero-knowledge (serwer nigdy nie widzi treści) pozostaje przyszłym trybem, nie celem Etapu 1.
- **Wygenerowany awaryjnie `homie.key` leży obok bazy** (secure by default, ale ten sam wolumen). Wzmocnienie: `HOMIE_MASTER_KEY`/`HOMIE_MASTER_KEY_FILE` z kluczem trzymanym poza wolumenem danych i osobno w kopii. Pierwszy start ostrzega o tym w logu; szczegóły: [Bezpieczeństwo](security.md#sekrety-i-sejf).
- **CSP dla stylów dopuszcza `'unsafe-inline'`** — Vuetify 3 wstrzykuje arkusz motywu w czasie działania (`style` tworzony przez JS). Wsparcie nonce istnieje (`cspNonce` w konfiguracji Vuetify), ale wymaga, żeby serwer wstrzykiwał losowy nonce do `index.html` przy każdym żądaniu i rezygnował z `ETag`/kompresji cache dla tego pliku, a frontend czytał nonce z `<meta>` przed `createVuetify`. Plan naprawy: (1) serwer generuje nonce per żądanie i dodaje do CSP `style-src 'self' 'nonce-…'`, (2) `index.html` bez ETag (mały plik, koszt akceptowalny), (3) Vuetify `cspNonce` z meta-tagu, (4) test nagłówków. Przełożone po Etapie 2, gdy osiada tam reszta listwy uploadu.
- **Limiter jest w pamięci procesu.** Wystarcza dla selfhost (jedna instancja); restart zeruje liczniki. Tryb `hosted` przeniesie go do bazy.
- **Adres IP klienta to `RemoteAddr`** — za reverse proxy wszystkie wpisy mają ten sam klucz IP; pełna obsługa `X-Forwarded-For` od zaufanych proxy wchodzi z Etapem 5 (parsowanie `HOMIE_TRUSTED_PROXIES` jest już gotowe).
- **Backup Postgresa nie jest wspierany** (`homie backup` zwraca `not supported yet`) — świadome ograniczenie selfhost: SQLite kopiuje się `VACUUM INTO` w jednej binarce, dla Postgresa pozostaje `pg_dump` (świat czeka na świadomą decyzję o wsparciu).
- **Rotacja KEK-a wymaga zatrzymania serwera** (`homie keys rotate` działa na tej samej bazie; działający proces trzyma stary KEK w pamięci i po rotacji nie odszyfruje DEK-ów). Procedura: zatrzymaj → rotacja → start z nowym kluczem.
- **Sekrety w pamięci procesu** (klucz OpenRouter) są używane w postaci jawnej przy wywołaniach API — to koszt architektury „klucz serwera"; dotyczy też przyszłego trybu hosted do czasu zero-knowledge.
- **Metadane PDF nie są usuwane** (Etap 2). Obrazy (JPEG/PNG) są dekodowane i zapisywane od nowa, więc EXIF/GPS znikają, ale PDF zapisujemy bez zmian — pola dokumentu (autor, oprogramowanie, ewentualne znaczniki) zostają. Pełne czyszczenie wymagałoby przepakowania PDF poza standardową biblioteką; punkty łagodzące: pobieranie zawsze jako załącznik (plik nie otwiera się w przeglądarce w kontekście aplikacji) i audyt dostępu. Szczegóły: [Bezpieczeństwo](security.md#dokumenty-sejf).
- **Treść plików dokumentów pojawia się w pamięci procesu** przy wgraniu i pobraniu (serwer musi ją szyfrować i odszyfrowywać) — to ten sam koszt architektury „klucz serwera" co dla sekretów; pełne zero-knowledge pozostaje przyszłym trybem.
- **Stan wysłanych przypomnień PWA trzymany jest w pamięci procesu.** Restart serwera w ciągu tej samej godziny, na którą użytkownik ma ustawione przypomnienie, może spowodować ponowne wysłanie przeglądu dnia.
